package db

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"sync"

	_ "modernc.org/sqlite" // revive shut up
)

type sqliteStorage struct {
	db             *sql.DB
	bucketIDsCache map[string]int
	ctypeToID      map[string]int
	idToCtype      map[int]string
	mu             sync.RWMutex
}

var defaultSeedCtypes = []string{
	"",
	"text/plain",
	"text/html",
	"image/jpeg",
	"image/png",
	"image/svg+xml",
	"application/xml",
	"application/octet-stream",
}

func newSQLite(dbPath string, seedCtypes []string) (*sqliteStorage, error) {
	if dir := filepath.Dir(dbPath); dir != "" && dir != "." && dir != "/" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return nil, err
		}
	}

	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, err
	}

	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	s := &sqliteStorage{
		db:             db,
		bucketIDsCache: make(map[string]int),
		ctypeToID:      make(map[string]int),
		idToCtype:      make(map[int]string),
	}

	if err := s.createTables(); err != nil {
		db.Close()
		return nil, err
	}

	if err := s.seedAndLoadCtypes(seedCtypes); err != nil {
		db.Close()
		return nil, err
	}

	return s, nil
}

func (s *sqliteStorage) createTables() error {
	sqlCreate := `
    CREATE TABLE IF NOT EXISTS buckets (
        id INTEGER NOT NULL PRIMARY KEY,
        name TEXT
    );

    CREATE TABLE IF NOT EXISTS ctypes (
        id INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
        name TEXT NOT NULL UNIQUE
    );

    CREATE TABLE IF NOT EXISTS records (
        id INTEGER NOT NULL PRIMARY KEY,
        bucket_id INTEGER NOT NULL,
        ts INTEGER,
        filename TEXT,
        size INTEGER,
        ctype_id INTEGER
    );

    CREATE UNIQUE INDEX IF NOT EXISTS idx_buckets_name ON buckets(name);
    CREATE UNIQUE INDEX IF NOT EXISTS idx_records_bucket_ts ON records(bucket_id, ts);
    `
	_, err := s.db.Exec(sqlCreate)
	return err
}

func (s *sqliteStorage) seedAndLoadCtypes(seedCtypes []string) error {
	ctypes := seedCtypes
	if len(ctypes) == 0 {
		ctypes = defaultSeedCtypes
	}

	for _, ct := range ctypes {
		ct = strings.TrimSpace(ct)
		if _, err := s.db.Exec(`INSERT OR IGNORE INTO ctypes (name) VALUES (?)`, ct); err != nil {
			return err
		}
	}

	rows, err := s.db.Query(`SELECT id, name FROM ctypes`)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var id int
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			return err
		}
		s.ctypeToID[name] = id
		s.idToCtype[id] = name
	}

	return rows.Err()
}

func (s *sqliteStorage) getBucketID(bname string, create bool) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if bid, ok := s.bucketIDsCache[bname]; ok {
		return bid, nil
	}

	if create {
		if _, err := s.db.Exec(`INSERT OR IGNORE INTO buckets(name) VALUES (?)`, bname); err != nil {
			return 0, err
		}
	}

	var bid int
	err := s.db.QueryRow(`SELECT id FROM buckets WHERE name = ?`, bname).Scan(&bid)
	if err == sql.ErrNoRows {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}

	s.bucketIDsCache[bname] = bid
	return bid, nil
}

func (s *sqliteStorage) AddRecord(bname string, rec Record) (int, error) {
	bid, err := s.getBucketID(bname, true)
	if err != nil {
		return 0, err
	}

	var ctypeID sql.NullInt64
	if id, exists := s.ctypeToID[rec.Ctype]; exists {
		ctypeID = sql.NullInt64{Int64: int64(id), Valid: true}
	}

	query := `
    INSERT INTO records (bucket_id, ts, filename, size, ctype_id)
    VALUES (?, ?, ?, ?, ?)
    ON CONFLICT(bucket_id, ts) DO UPDATE SET
        filename = excluded.filename,
        size = excluded.size,
        ctype_id = excluded.ctype_id
    `
	ts := currentTimestamp()
	_, err = s.db.Exec(query, bid, ts, rec.Filename, rec.Size, ctypeID)
	if err != nil {
		return 0, err
	}

	return s.GetBucketSize(bname)
}

func (s *sqliteStorage) GetBucketSize(bname string) (int, error) {
	bid, err := s.getBucketID(bname, false)
	if err != nil || bid == 0 {
		return 0, err
	}

	var count int
	err = s.db.QueryRow(`SELECT COUNT(*) FROM records WHERE bucket_id=?`, bid).Scan(&count)
	return count, err
}

func (s *sqliteStorage) GetRecord(bname string, ts int64, dir Direction) (*Record, error) {
	bid, err := s.getBucketID(bname, false)
	if err != nil || bid == 0 {
		return nil, err
	}

	var q string
	if dir == Forward {
		q = `
		SELECT id, ts, filename, size, ctype_id
		FROM records
		WHERE bucket_id=? AND ts>?
		ORDER BY ts ASC LIMIT 1
		`
	} else {
		if ts <= 0 {
			ts = 5000000000
		}
		q = `
		SELECT id, ts, filename, size, ctype_id
		FROM records
		WHERE bucket_id=? AND ts<?
		ORDER BY id DESC LIMIT 1
		`
	}

	var rec Record
	var recTs int64
	var recID int
	var ctypeID sql.NullInt64

	err = s.db.QueryRow(q, bid, ts).Scan(&recID, &recTs, &rec.Filename, &rec.Size, &ctypeID)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}

	if ctypeID.Valid {
		rec.Ctype = s.idToCtype[int(ctypeID.Int64)]
	}

	rec.ID = int64(recID)
	rec.Ts = parseTimestamp(recTs)
	rec.Version = recTs
	rec.Clength = rec.Size
	return &rec, nil
}

func (s *sqliteStorage) GetLastRecord(bname string, before int64) (*Record, error) {
	return s.GetRecord(bname, before, Backward)
}

func (s *sqliteStorage) GetRecordsInRange(bname string, fromTs, toTs int64) ([]Record, error) {
	bid, err := s.getBucketID(bname, false)
	if err != nil || bid == 0 {
		return nil, err
	}

	query := `SELECT id, ts, filename, size FROM records WHERE bucket_id = ? AND ts <= ?`
	args := []any{bid, toTs}
	if fromTs > 0 {
		query += ` AND ts >= ?`
		args = append(args, fromTs)
	}
	query += ` ORDER BY ts ASC, id ASC`

	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var recs []Record
	for rows.Next() {
		var rec Record
		var recTs int64
		if err := rows.Scan(&rec.ID, &recTs, &rec.Filename, &rec.Size); err != nil {
			return nil, err
		}
		rec.Ts = parseTimestamp(recTs)
		rec.Version = recTs
		rec.Clength = rec.Size
		recs = append(recs, rec)
	}
	return recs, rows.Err()
}

func (s *sqliteStorage) DeleteRecords(ids []int64) error {
	if len(ids) == 0 {
		return nil
	}

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	stmt, err := tx.Prepare(`DELETE FROM records WHERE id = ?`)
	if err != nil {
		return err
	}
	defer stmt.Close()

	for _, id := range ids {
		if _, err := stmt.Exec(id); err != nil {
			return err
		}
	}

	return tx.Commit()
}

func (s *sqliteStorage) Vacuum() error {
	_, err := s.db.Exec(`VACUUM`)
	return err
}

func (s *sqliteStorage) GetBuckets() ([]string, error) {
	rows, err := s.db.Query(`SELECT name FROM buckets`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var keys []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		keys = append(keys, name)
	}
	return keys, rows.Err()
}

func (s *sqliteStorage) getFirstRecordRef(bname string) (*RecordRef, error) {
	bid, err := s.getBucketID(bname, false)
	if err != nil || bid == 0 {
		return nil, err
	}

	var ref RecordRef
	var recTs int64
	q := `SELECT id, ts FROM records
    WHERE bucket_id=?
    ORDER BY ts ASC LIMIT 1`

	err = s.db.QueryRow(q, bid).Scan(&ref.ID, &recTs)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}

	ref.Ts = parseTimestamp(recTs)
	return &ref, nil
}

func (s *sqliteStorage) GetBucketsLists() ([]ListingInfo, error) {
	names, err := s.GetBuckets()
	if err != nil {
		return nil, err
	}

	bucks := make([]ListingInfo, 0, len(names))
	for _, bname := range names {
		size, _ := s.GetBucketSize(bname)
		first, _ := s.getFirstRecordRef(bname)
		last, _ := s.GetLastRecord(bname, 0)
		bucks = append(bucks, ListingInfo{
			Name:  bname,
			Size:  size,
			First: first,
			Last:  last,
		})
	}
	return bucks, nil
}

func (s *sqliteStorage) Close() error {
	return s.db.Close()
}
