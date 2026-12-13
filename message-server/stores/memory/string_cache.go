package memory

import (
	"context"
	"errors"
	"maps"
	"strconv"
	"sync"
	"time"

	"github.com/kaleb-white/letthemknow/message-server/log"
)

const SOURCE_STRING_CACHE string = "string_cache"

type StringCache struct {
	ready bool
	m           map[string]string
	lock        sync.Mutex
}

func (s *StringCache) Init(ctx context.Context, getenv func(string) string) error {
	s.m = make(map[string]string)
	s.lock = sync.Mutex{}

	go s.scheduleRebuildCacheMap(getenv)
	s.ready = true
	return nil
}

func (s *StringCache) Ready() bool {
	return s.ready
}

func (s *StringCache) rebuildCacheMap() {
	log.Log(SOURCE_STRING_CACHE, "Rebuilding string cache...", log.DEBUG)
	s.lock.Lock()
	defer s.lock.Unlock()

	new := make(map[string]string)

	maps.Copy(new, s.m)

	s.m = nil
	s.m = new
	log.Log(SOURCE_STRING_CACHE, "String cache rebuilt", log.DEBUG)
}

func (s *StringCache) scheduleRebuildCacheMap(getenv func(string) string) {
	recreateTimeoutMs, ok := strconv.ParseInt(getenv("CACHE_MAP_RECREATE_TIMEOUT"), 10, 0)
	if ok != nil {
		// 1 hr
		recreateTimeoutMs = 3_600_000
	}

	t := time.NewTicker(time.Duration(recreateTimeoutMs) * time.Millisecond)
	defer t.Stop()
	for {
		<-t.C
		s.rebuildCacheMap()
	}
}

func (s *StringCache) Set(ctx context.Context, key string, value string) error {
	if !s.ready {
		return errors.New("Set called on unintialized string cache")
	}
	s.lock.Lock()
	defer s.lock.Unlock()

	s.m[key] = value
	return nil
}

func (s *StringCache) Get(ctx context.Context, key string) (string, bool, error) {
	if !s.ready {
		return "", false, errors.New("Get called on unintialized string cache")
	}
	val, ok := s.m[key]
	return val, ok, nil
}

func (s *StringCache) Delete(ctx context.Context, key string) error {
	if !s.ready {
		return errors.New("Delete called on unintialized string cache")
	}
	delete(s.m, key)
	return nil
}
