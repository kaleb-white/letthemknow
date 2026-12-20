package handlers_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"reflect"
	"strings"
	"testing"

	gateways "github.com/kaleb-white/letthemknow/message-server/gateways/oauth2"
	"github.com/kaleb-white/letthemknow/message-server/handlers"
	"github.com/kaleb-white/letthemknow/message-server/interfaces"
	"github.com/kaleb-white/letthemknow/message-server/mocks"
	"github.com/kaleb-white/letthemknow/message-server/models"
	services "github.com/kaleb-white/letthemknow/message-server/services/oauth2"
	"github.com/kaleb-white/letthemknow/message-server/stores/memory"
	"github.com/kaleb-white/letthemknow/message-server/utils"
	oauthhttp "github.com/kaleb-white/letthemknow/message-server/utils/oauth_http"
)

var oauthHandlerTestMux http.ServeMux = *http.NewServeMux()
var getenv func(string) string = mocks.OauthEnvBuilder(map[string]string{}, []string{})
var sessionStore interfaces.KeyValueStore[models.OIDCSession] = &memory.OIDCSessionCache{} 
var initializedGateway gateways.Oauth2 = &mocks.Oauth2GatewayAlwaysAdmin{}
var initializedService services.Oauth2 = &mocks.Oauth2ServiceMock{}

func TestMain(m *testing.M) {
	err := sessionStore.Init(context.Background(), getenv)
	if err != nil {
		println(err.Error())
		println("Failed to initialize session store")	
		os.Exit(1)
	}

	err = initializedGateway.Init(context.Background(), sessionStore, getenv)
	if err != nil {
		println(err.Error())
		println("Failed to initialize gateway")	
		os.Exit(1)
	}	

	err = initializedService.Init(context.Background(), sessionStore, initializedGateway, getenv)
	if err != nil {
		println(err.Error())
		println("Failed to initialize service")	
		os.Exit(1)
	}

	os.Exit(m.Run())
}

func TestHandleCallbackRespectsErrorInUrl(t *testing.T) {
	path := "/TestHandleCallbackRespectsErrorInUrl/"
	h := handlers.HandleCallback(initializedService, getenv)

	oauthHandlerTestMux.Handle(path, h)

	u, err := url.Parse(path)
	if err != nil {
		t.Errorf("Failed to build query, err %s", err.Error())
		return
	}
	p := u.Query()
	p.Add("error", "temporarily_unavailable")
	u.RawQuery = p.Encode()

	r := utils.GenerateRequest(t, "GET", u.RequestURI(), nil)
	rr := httptest.NewRecorder()

	oauthHandlerTestMux.ServeHTTP(rr, r)	

	if rr.Code != http.StatusBadGateway {
		t.Errorf("Got unexpected code, expected bad gateway (%d), got %d", http.StatusBadGateway, rr.Code)
		return
	}
}

func TestHandleCallbackRedirectsToSpecifiedUrl(t *testing.T) {
	path := "/TestHandleCallbackRedirectsToSpecificUrl/"
	h := handlers.HandleCallback(initializedService, getenv)

	oauthHandlerTestMux.Handle(path, h)

	u, err := url.Parse(path)
	if err != nil {
		t.Errorf("Failed to build query, err %s", err.Error())
		return
	}
	p := u.Query()
	p.Add("code", "abcd")
	state := "ffff"
	redirectUrl := "https://myurl.com"
	p.Add("state", oauthhttp.AttachRedirectToState(state, redirectUrl))
	u.RawQuery = p.Encode()

	r := utils.GenerateRequest(t, "GET", u.RequestURI(), nil)
	rr := httptest.NewRecorder()

	oauthHandlerTestMux.ServeHTTP(rr, r)	

	if rr.Code != http.StatusFound {
		t.Errorf("Got unexpected code, expected temporary redirect (%d), got %d", http.StatusTemporaryRedirect, rr.Code)
		return
	}	

	// See https://cs.opensource.google/go/go/+/refs/tags/go1.27.5:src/net/http/server.go;l=2443
	bytes, err := io.ReadAll(rr.Body)
	if err != nil {
		t.Errorf("Failed to read body, err %s", err.Error())
	}
	raw := string(bytes)
	if !strings.Contains(raw, redirectUrl) {
		t.Errorf("Redirect did not contain redirected url, expected %s, got %s", redirectUrl, raw)
	}

}

func TestHandleLogoutRequiresToken(t *testing.T) {
	path := "/TestHandleLogoutRequiresToken/"
	h := handlers.HandleLogout(getenv, initializedGateway)

	oauthHandlerTestMux.Handle(path, h)

	r := utils.GenerateRequest(t, "GET", path, nil)
	rr := httptest.NewRecorder()
	
	oauthHandlerTestMux.ServeHTTP(rr, r)
	
	if rr.Code != http.StatusUnauthorized {
		t.Errorf("Unexpected code received, expected %d, got %d", http.StatusUnauthorized, rr.Code)
	}
}

func TestHandleLoginIsntFucked(t *testing.T) {
	path := "/TestHandleLoginIsntFucked/"
	h := handlers.HandleLogin(initializedGateway)

	oauthHandlerTestMux.Handle(path, h)

	r := utils.GenerateRequest(t, "GET", path, nil)
	rr := httptest.NewRecorder()

	oauthHandlerTestMux.ServeHTTP(rr, r)
	
	if rr.Code != http.StatusFound {
		t.Errorf("Unexpected code received, expected %d, got %d", http.StatusFound, rr.Code)
	}
}

func TestHandleRefreshWritesToken(t *testing.T) {
	path := "/TestHandleRefreshWritesToken/"	
	h := handlers.HandleRefresh(initializedGateway, getenv)

	oauthHandlerTestMux.Handle(path, h)

	r := utils.GenerateRequest(t, "GET", path, nil)
	rr := httptest.NewRecorder()

	at := "abcd"
	oauthhttp.WriteTokenOnRequest(r, &models.Token{
		AccessToken: at,
	}, "TestHandleRefreshWritesToken")

	oauthHandlerTestMux.ServeHTTP(rr, r)	

	if rr.Code != http.StatusOK {
		t.Errorf("Unexpected code received, expected %d, got %d", http.StatusOK, rr.Code)
		return
	}
	
	token := oauthhttp.ReadTokenFromResponse(rr, "TestHandleRefreshWritesToken")	

	if token == nil || reflect.ValueOf(token).IsZero() {
		t.Errorf("Failed to decode cookie in response")
		return
	}

	if token.AccessToken == at {
		t.Errorf("Access token was not changed, before and after refresh was %s", at)
	}
}
