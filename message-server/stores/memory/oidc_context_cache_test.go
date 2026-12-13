package memory_test

import (
	"context"
	"testing"
	"time"

	"github.com/kaleb-white/letthemknow/message-server/models"
	"github.com/kaleb-white/letthemknow/message-server/stores/memory"
)

func TestSessionCacheDoesntRetainAfterTimeout(t *testing.T) {
	getenv := func(k string) string {
		if k == "SESSION_CACHE_ID_TIMEOUT_MS" {
			return "1"
		}
		return ""
	}
	store := memory.OIDCSessionCache{}
	err := store.Init(context.Background(), getenv)
	if err != nil {
		t.Errorf("Failed to initialize OIDC cache, err %s", err.Error())
		return
	}

	key := "a"
	session := models.OIDCSession{
		Nonce: "a",
		Verifier: "bc",
	}
	err = store.Set(context.Background(), key, session) 
	if err != nil {
		t.Errorf("Failed to set in OIDC cache, err %s", err.Error())
		return
	}

	time.Sleep(time.Second)
	
	_, found, err := store.Get(context.Background(), key)	
	if err != nil {
		t.Errorf("OIDC get failed when it should have returned not found, err %s", err.Error())
		return
	}

	if found {
		t.Errorf("OIDC session was not deleted")
	}
}
