// Package main purges old records and files.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"slices"
	"time"

	"putget/internal/config"
	"putget/internal/db"
	"putget/internal/filestore"
	"putget/internal/utils/loqq"
)

func isBucketAllowed(bucket string, selectBuckets, skipBuckets []string) bool {
	if len(selectBuckets) > 0 {
		return slices.Contains(selectBuckets, bucket)
	}
	if len(skipBuckets) > 0 {
		return !slices.Contains(skipBuckets, bucket)
	}
	return true
}

func matchesDaytime(t time.Time, daytime []string) bool {
	if len(daytime) < 2 {
		return true
	}
	start, end := daytime[0], daytime[1]
	current := t.Format("150405")
	if start <= end {
		return current >= start && current <= end
	}
	return current >= start || current <= end
}

type runner struct {
	maint        db.Maintainer
	files        *filestore.Store
	buckets      []string
	targetBucket string
	now          int64
	deletedIDs   map[int64]struct{}
	dryRun       bool
}

func (r *runner) purge(purgeCfg config.PurgeConfig) {
	purgeBefore := r.now - purgeCfg.Age

	for _, bname := range r.buckets {
		if r.targetBucket != "" && bname != r.targetBucket {
			continue
		}
		if !isBucketAllowed(bname, purgeCfg.SelectBuckets, purgeCfg.SkipBuckets) {
			continue
		}

		records, err := r.maint.GetRecordsInRange(bname, 0, purgeBefore)
		if err != nil {
			loqq.Error("failed to query records for purge", "bucket", bname, "err", err)
			continue
		}

		var toDeleteIDs []int64
		for _, rec := range records {
			if _, already := r.deletedIDs[rec.ID]; already {
				continue
			}
			r.deletedIDs[rec.ID] = struct{}{}
			toDeleteIDs = append(toDeleteIDs, rec.ID)

			if !r.dryRun {
				if err := r.files.Delete(rec.Filename); err != nil {
					loqq.Error("failed to delete file", "file", rec.Filename, "err", err)
				}
			}
		}

		if len(toDeleteIDs) > 0 {
			loqq.Info("purging bucket", "bucket", bname, "count", len(toDeleteIDs), "dry_run", r.dryRun)
			if !r.dryRun {
				if err := r.maint.DeleteRecords(toDeleteIDs); err != nil {
					loqq.Error("failed to purge records", "bucket", bname, "err", err)
				}
			}
		}
	}
}

func (r *runner) thinning(rules []config.ThinningRule) {
	for ruleIdx, rule := range rules {

		toTs := r.now - rule.Age[0]
		fromTs := max(r.now-rule.Age[1], 0)

		for _, bname := range r.buckets {
			if r.targetBucket != "" && bname != r.targetBucket {
				continue
			}
			if !isBucketAllowed(bname, rule.SelectBuckets, rule.SkipBuckets) {
				continue
			}
			records, err := r.maint.GetRecordsInRange(bname, fromTs, toTs)
			if err != nil {
				loqq.Error("failed to query records for thinning", "bucket", bname, "err", err)
				continue
			}

			var matched []db.Record
			for _, rec := range records {
				if _, already := r.deletedIDs[rec.ID]; already {
					continue
				}
				if matchesDaytime(rec.Ts, rule.Daytime) {
					matched = append(matched, rec)
				}
			}

			var toDeleteIDs []int64
			for i, rec := range matched {
				if rule.Factor <= 1 || (i+1)%rule.Factor == 0 {
					r.deletedIDs[rec.ID] = struct{}{}
					toDeleteIDs = append(toDeleteIDs, rec.ID)
					if !r.dryRun {
						if err := r.files.Delete(rec.Filename); err != nil {
							loqq.Error("failed to delete file", "file", rec.Filename, "err", err)
						}
					}
				}
			}

			if len(toDeleteIDs) > 0 {
				loqq.Info("thinning bucket",
					"rule", ruleIdx,
					"age", rule.Age,
					"bucket", bname,
					"matched", len(matched),
					"to_delete", len(toDeleteIDs),
					"factor", rule.Factor,
					"dry_run", r.dryRun,
				)

				if !r.dryRun {
					if err := r.maint.DeleteRecords(toDeleteIDs); err != nil {
						loqq.Error("failed to delete records in thinning", "bucket", bname, "err", err)
					}
				}
			}
		}
	}
}

var (
	dryRun       bool
	vacuumOnly   bool
	targetBucket string
)

func registerFlags(fs *flag.FlagSet) {
	fs.BoolVar(&dryRun, "dry-run", false, "Simulate maintenance without deleting records or files")
	fs.BoolVar(&vacuumOnly, "vacuum-only", false, "Only run VACUUM compaction")
	fs.StringVar(&targetBucket, "bucket", "", "Process only specified bucket")
}

func main() {
	if err := run(); err != nil {
		loqq.Error("%v", err)
		os.Exit(1)
	}
}

func run() error {
	cfg := config.Load(registerFlags)
	loqq.Configure(&cfg.Log)

	database, err := db.New(cfg.DB)
	if err != nil {
		return fmt.Errorf("failed to open database: %w", err)
	}
	defer database.Close()

	maint, ok := database.(db.Maintainer)
	if !ok {
		return errors.New("storage engine does not support maintenance operations")
	}

	files := filestore.New(cfg.FileStore)

	if !vacuumOnly {
		buckets, err := database.GetBuckets()
		if err != nil {
			return fmt.Errorf("failed to get buckets: %w", err)
		}

		r := &runner{
			maint:        maint,
			files:        files,
			buckets:      buckets,
			targetBucket: targetBucket,
			now:          time.Now().Unix(),
			deletedIDs:   make(map[int64]struct{}),
			dryRun:       dryRun,
		}

		if cfg.Maintenance.Purge.Age > 0 {
			r.purge(cfg.Maintenance.Purge)
		}

		r.thinning(cfg.Maintenance.Thinning.Rules)

		loqq.Info("cleanup done", "total_deleted", len(r.deletedIDs), "dry_run", dryRun)
	}

	if !dryRun {
		loqq.Info("vacuum started")
		if err := maint.Vacuum(); err != nil {
			return fmt.Errorf("database compaction failed: %w", err)
		}
		loqq.Info("vacuum done")
	} else {
		loqq.Info("dry-run: skip vacuum")
	}

	fmt.Println("maintenance done")
	return nil
}
