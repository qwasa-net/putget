// Package db stores records in SQLite or memory.
package db

import "time"

// Config holds database settings.
type Config struct {
	Path       string   `default:"./putget.sqlite" usage:"database path"`
	MaxSize    int      `default:"15000" usage:"max database size"`
	SeedCtypes []string `usage:"seed content-types for sqlite ctypes table (comma-separated)"`
}

// Record holds one stored file record.
type Record struct {
	ID       int64     `json:"id,omitempty"`
	Filename string    `json:"filename"`
	Size     int64     `json:"size"`
	Ts       time.Time `json:"ts"`
	Version  int64     `json:"version"`
	Clength  int64     `json:"-"`
	Ctype    string    `json:"content_type"`
}

// RecordRef holds only id and timestamp of a record.
type RecordRef struct {
	ID int64     `json:"id"`
	Ts time.Time `json:"ts"`
}

// ListingInfo holds bucket name, size, first and last record.
type ListingInfo struct {
	Name  string     `json:"name"`
	Size  int        `json:"size"`
	First *RecordRef `json:"first,omitempty"`
	Last  *Record    `json:"last,omitempty"`
}

// Maintainer provides maintenance operations.
type Maintainer interface {
	GetRecordsInRange(bname string, fromTs, toTs int64) ([]Record, error)
	DeleteRecords(ids []int64) error
	Vacuum() error
}

// Direction selects which side of ts a record is searched on.
type Direction int

// Search directions for GetRecord.
const (
	Backward Direction = iota
	Forward
)

// DB provides record storage.
type DB interface {
	AddRecord(bname string, rec Record) (int, error)
	GetRecord(bname string, ts int64, dir Direction) (*Record, error)
	GetLastRecord(bname string, before int64) (*Record, error)
	GetBuckets() ([]string, error)
	GetBucketSize(bname string) (int, error)
	GetBucketsLists() ([]ListingInfo, error)
	Close() error
}

// New creates a SQLite DB, or an in-memory DB if Path is empty.
func New(cfg Config) (DB, error) {
	if len(cfg.Path) > 0 {
		return newSQLite(cfg.Path, cfg.SeedCtypes)
	}
	return newMemory(cfg.MaxSize), nil
}

func currentTimestamp() int64 {
	return time.Now().Unix()
}

func parseTimestamp(ts int64) time.Time {
	return time.Unix(ts, 0).UTC()
}
