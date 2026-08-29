package db

import (
	"fmt"
	"strings"
	"sync"
)

type memoryStorage struct {
	mu      sync.RWMutex
	buckets map[string]*[]Record
	maxsize int
}

func newMemory(maxSize int) *memoryStorage {
	return &memoryStorage{
		buckets: make(map[string]*[]Record),
		maxsize: maxSize,
	}
}

func (s *memoryStorage) initBucket(bname string) *[]Record {
	buck := make([]Record, 0)
	s.buckets[bname] = &buck
	return &buck
}

func (s *memoryStorage) getBucket(bname string) *[]Record {
	buck, exists := s.buckets[bname]
	if !exists {
		return s.initBucket(bname)
	}
	return buck
}

func (s *memoryStorage) AddRecord(bname string, rec Record) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	b := s.getBucket(bname)
	*b = append(*b, rec)
	if len(*b) > s.maxsize {
		*b = (*b)[1:]
	}
	return len(*b), nil
}

func (s *memoryStorage) GetRecord(bname string, ts int64, dir Direction) (*Record, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	recs, exists := s.buckets[bname]
	if !exists || len(*recs) == 0 {
		return nil, nil
	}
	if dir == Forward {
		for i := range *recs {
			if (*recs)[i].Ts.Unix() > ts {
				return &(*recs)[i], nil
			}
		}
		return nil, nil
	}
	return &(*recs)[len(*recs)-1], nil
}

func (s *memoryStorage) GetLastRecord(bname string, before int64) (*Record, error) {
	return s.GetRecord(bname, before, Backward)
}

func (s *memoryStorage) GetBuckets() ([]string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	keys := make([]string, 0, len(s.buckets))
	for k := range s.buckets {
		keys = append(keys, k)
	}
	return keys, nil
}

func (s *memoryStorage) GetBucketSize(bname string) (int, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	recs, exists := s.buckets[bname]
	if !exists {
		return 0, nil
	}
	return len(*recs), nil
}

func (s *memoryStorage) GetBucketsLists() ([]ListingInfo, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	bucks := make([]ListingInfo, 0, len(s.buckets))
	for bname, recs := range s.buckets {
		binfo := ListingInfo{
			Name: bname,
			Size: len(*recs),
		}
		if len(*recs) > 0 {
			first := (*recs)[0]
			binfo.First = &RecordRef{ID: first.ID, Ts: first.Ts}
			last := (*recs)[len(*recs)-1]
			binfo.Last = &last
		}
		bucks = append(bucks, binfo)
	}
	return bucks, nil
}

func (s *memoryStorage) Close() error {
	return nil
}

func (s *memoryStorage) String() string {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var sb strings.Builder
	for k, v := range s.buckets {
		fmt.Fprintf(&sb, "%v: %v\n", k, *v)
	}
	return sb.String()
}
