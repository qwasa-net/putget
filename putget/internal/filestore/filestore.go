// Package filestore stores files on disk, optionally encrypted.
package filestore

import (
	"os"
	"path/filepath"
	"putget/internal/crypto"
	"strconv"
	"time"
)

// Config holds file storage settings.
type Config struct {
	Root               string `default:"./putget.files" usage:"files storage root"`
	DateDirFormat      string `default:"2006.01.02" usage:"files storage date directory format"`
	SecretAtRest       []byte `default:"" usage:"secret for encrypting files at rest"`
	IgnoreCryptoErrors bool   `default:"true" usage:"ignore encryption/decryption errors and return empty content"`
}

// Store saves files on disk, optionally encrypted.
type Store struct {
	root               string
	dateDirFormat      string
	secretAtRest       []byte
	ignoreCryptoErrors bool
}

// New creates a Store from config.
func New(cfg Config) *Store {
	return &Store{
		root:               cfg.Root,
		dateDirFormat:      cfg.DateDirFormat,
		secretAtRest:       cfg.SecretAtRest,
		ignoreCryptoErrors: cfg.IgnoreCryptoErrors,
	}
}

// Save writes content to a dated path and returns its relative path.
func (s *Store) Save(bucket string, content []byte, key string) (string, error) {
	var err error
	if bucket == "" {
		bucket = "default"
	}
	fname, fdir := s.buildPath(bucket, time.Now())
	fpath := filepath.Join(fdir, fname)
	fdirabs := filepath.Join(s.root, fdir)
	fpathabs := filepath.Join(fdirabs, fname)

	if err = os.MkdirAll(fdirabs, 0755); err != nil {
		return "", err
	}

	if key := s.resolveAtRestKey(key); key != nil {
		content, err = crypto.Encrypt(content, key)
		if err != nil && !s.ignoreCryptoErrors {
			return "", err
		}
	}

	if err := os.WriteFile(fpathabs, content, 0644); err != nil {
		return "", err
	}

	return fpath, nil
}

// Open opens a stored file for reading.
func (s *Store) Open(fpath string) (*os.File, error) {
	fpathabs := filepath.Join(s.root, fpath)
	return os.Open(fpathabs)
}

// Delete removes a stored file. Missing files are ignored.
func (s *Store) Delete(fpath string) error {
	fpathabs := filepath.Join(s.root, fpath)
	if err := os.Remove(fpathabs); err != nil && !os.IsNotExist(err) {
		return err
	}
	_ = os.Remove(filepath.Dir(fpathabs))
	return nil
}

func (s *Store) Read(fpath string, key string) ([]byte, error) {
	var err error
	var content []byte
	fpathabs := filepath.Join(s.root, fpath)
	content, err = os.ReadFile(fpathabs)
	if err != nil {
		return nil, err
	}
	if key := s.resolveAtRestKey(key); key != nil {
		content, err = crypto.Decrypt(content, key)
		if err != nil && !s.ignoreCryptoErrors {
			return nil, err
		}
	}
	return content, nil
}

func (s *Store) resolveAtRestKey(key string) []byte {
	if len(s.secretAtRest) == 0 && key == "" {
		return nil
	}
	ckey := make([]byte, 0, len(s.secretAtRest)+len(key))
	ckey = append(ckey, key...)
	ckey = append(ckey, s.secretAtRest...)
	return ckey
}

func (s *Store) buildPath(bucket string, now time.Time) (fname, fdir string) {
	fname = strconv.FormatInt(now.Unix(), 10)
	dateSubDir := ""
	if s.dateDirFormat != "" {
		dateSubDir = now.Format(s.dateDirFormat)
	}
	fdir = filepath.Join(bucket, dateSubDir)
	return fname, fdir
}
