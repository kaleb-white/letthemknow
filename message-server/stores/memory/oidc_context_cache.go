package memory

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"strconv"
	"sync"
	"time"

	"github.com/kaleb-white/letthemknow/message-server/log"
	"github.com/kaleb-white/letthemknow/message-server/models"
)

const SOURCE_OIDC_SESSION_CACHE string = "oidc_session_cache"

type OIDCSessionCache struct {
	ready bool
	m           map[string]models.OIDCSession
	lock        *sync.Mutex
	getenv func(string) string
	sessionTimeoutMs int64
}

func (s *OIDCSessionCache) Init(ctx context.Context, getenv func(string) string) error {
	s.m = make(map[string]models.OIDCSession)
	s.lock = &sync.Mutex{}
	s.getenv = getenv

	go s.scheduleRebuildCacheMap()
	s.ready = true
	return nil
}

func (s *OIDCSessionCache) Ready() bool {
	return s.ready
}

func (s *OIDCSessionCache) scheduleDeleteExpiredSession(key string) {
	var sessionTimeoutMs int64
	if s.sessionTimeoutMs == 0 {
		s, ok := strconv.ParseInt(s.getenv("SESSION_CACHE_ID_TIMEOUT_MS"), 10, 0)
		if ok != nil {
			// 2 m
			sessionTimeoutMs = 120_000
		} else {
			sessionTimeoutMs = s
		}

	} else {
		sessionTimeoutMs = s.sessionTimeoutMs
	}
	
	time.Sleep(time.Duration(sessionTimeoutMs) * time.Millisecond)
	log.Log(SOURCE_OIDC_SESSION_CACHE, fmt.Sprintf("Session %s expired, deleting...", key), log.DEBUG)
	s.lock.Lock()
	defer s.lock.Unlock()
	delete(s.m, key)
}

func (s *OIDCSessionCache) rebuildCacheMap() {
	log.Log(SOURCE_OIDC_SESSION_CACHE, "Rebuilding cache...", log.DEBUG)
	s.lock.Lock()
	defer s.lock.Unlock()

	new := make(map[string]models.OIDCSession)

	maps.Copy(new, s.m)

	s.m = nil
	s.m = new
	log.Log(SOURCE_OIDC_SESSION_CACHE, "Cache rebuilt", log.DEBUG)
}

func (s *OIDCSessionCache) scheduleRebuildCacheMap() {
	recreateTimeoutMs, ok := strconv.ParseInt(s.getenv("CACHE_MAP_RECREATE_TIMEOUT_MS"), 10, 0)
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



func (s *OIDCSessionCache) Set(ctx context.Context, key string, value models.OIDCSession) error {
	if !s.ready {
		return errors.New("Set called on unintialized cache")
	}
	s.lock.Lock()
	defer func() {
		s.lock.Unlock()
		go s.scheduleDeleteExpiredSession(key)
	}()
	s.m[key] = value
	return nil
}

func (s *OIDCSessionCache) Get(ctx context.Context, key string) (models.OIDCSession, bool, error) {
	if !s.ready {
		return models.OIDCSession{}, false, errors.New("Get called on unintialized cache")
	}
	val, ok := s.m[key]
	return val, ok, nil
}

func (s *OIDCSessionCache) Delete(ctx context.Context, key string) error {
	if !s.ready {
		return errors.New("Delete called on unintialized cache")
	}
	delete(s.m, key)
	return nil
}
