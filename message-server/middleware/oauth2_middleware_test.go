package middleware_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	gateways "github.com/kaleb-white/letthemknow/message-server/gateways/oauth2"
	"github.com/kaleb-white/letthemknow/message-server/gateways/oauth2/keycloak"
	"github.com/kaleb-white/letthemknow/message-server/interfaces"
	"github.com/kaleb-white/letthemknow/message-server/middleware"
	"github.com/kaleb-white/letthemknow/message-server/mocks"
	"github.com/kaleb-white/letthemknow/message-server/models"
	services "github.com/kaleb-white/letthemknow/message-server/services/oauth2"
	"github.com/kaleb-white/letthemknow/message-server/services/oauth2/oauth2"
	"github.com/kaleb-white/letthemknow/message-server/stores/memory"
	"github.com/kaleb-white/letthemknow/message-server/utils"
)

var oauthMiddlewareTestMux http.ServeMux = *http.NewServeMux()
var getenv func(string) string = mocks.OauthEnvBuilder(map[string]string{}, []string{})
var sessionStore interfaces.KeyValueStore[models.OIDCSession] = &memory.OIDCSessionCache{} 
var initializedGateway gateways.Oauth2 = &keycloak.KeycloakGateway{}
var initializedService services.Oauth2 = &oauth2.Oauth2Service{}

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

func TestRequiresTokenRedirectsWithoutToken(t *testing.T) {
	h := middleware.RequiresToken(doesNothingHandler, initializedGateway)
	path := "/TestRequiresTokenRedirectsWithoutToken/" 

	r := utils.GenerateRequest(t, "GET", path, nil)
	rr := httptest.NewRecorder()

	oauthMiddlewareTestMux.Handle(path, h)
	oauthMiddlewareTestMux.ServeHTTP(rr, r)

	if rr.Code != http.StatusFound {
		t.Errorf("RequiresToken did not redirect without token, got status %d", rr.Code)
	}
}

func TestRequiresTokenWritesCookieOnResponse(t *testing.T) {
	h := middleware.RequiresToken(doesNothingHandler, initializedGateway)
	path := "/TestRequiresTokenWritesCookieOnResponse/" 

	r := utils.GenerateRequest(t, "GET", path, nil)
	r.Header.Add("Authorization", "Bearer " + "abcd")
	rr := httptest.NewRecorder()

	oauthMiddlewareTestMux.Handle(path, h)
	oauthMiddlewareTestMux.ServeHTTP(rr, r)

	if rr.Code != http.StatusOK {
		t.Errorf("RequiresToken did not redirect without token, got status %d", rr.Code)
		return
	}

	cookies := rr.Result().Cookies()	
	if len(cookies) != 1 {
		t.Errorf("Non-one amount of cookies on response, got %d", len(cookies))
		return
	}

	cookie := cookies[0]
	tokenString, err := base64.RawURLEncoding.DecodeString(cookie.Value)
	if err != nil {
		t.Errorf("Error while decoding cookie value, err %s", err.Error())
		return
	}
	
	token := &models.Token{}
	err = json.Unmarshal(tokenString, token)
	if err != nil {
		t.Errorf("Error while unmarshaling token on cookie, err %s", err.Error())
		return 
	}

	if token.AccessToken != "abcd" {
		t.Errorf("Unexpected access token set on cookie, expected abcd, got %s", token.AccessToken)
		return
	}
}

func TestIsSluggedUserMatchesTokenToUser(t *testing.T) {
	path := "/TestIsSluggedUserMatchesTokenToUser/{user}" 	
	s := &mocks.Oauth2ServiceMock{}
	testUsername := "test"

	s.SetSpecificUser(testUsername)
	s.SetIsExpired(false)
	s.SetIsOkay(true)
	
	h := middleware.IsSluggedUser(doesNothingHandler, "user", s, initializedGateway, getenv)

	oauthMiddlewareTestMux.Handle(path, h)

	r := utils.GenerateRequest(t, "GET", fmt.Sprintf("/TestIsSluggedUserMatchesTokenToUser/%s", testUsername), nil)
	r.Header.Add("Authorization", "Bearer abcd")
	rr := httptest.NewRecorder()
	oauthMiddlewareTestMux.ServeHTTP(rr, r)

	if rr.Code != http.StatusOK {
		t.Errorf("Valid user was rejected, error code %d", rr.Code)
		return
	}
}

func TestIsSluggedUserRedirectsExpiredToken(t *testing.T) {
	path := "/TestIsSluggedUserRedirectsExpiredToken/{user}" 	
	s := &mocks.Oauth2ServiceMock{}

	testUsername := "test"
	s.SetSpecificUser(testUsername)
	s.SetTokenExpirationTime(int(time.Now().Unix()) - 1)
	s.SetIsExpired(true)
	s.SetIsOkay(false)

	h := middleware.IsSluggedUser(doesNothingHandler, "user", s, initializedGateway, getenv)

	oauthMiddlewareTestMux.Handle(path, h)

	r := utils.GenerateRequest(t, "GET", fmt.Sprintf("/TestIsSluggedUserRedirectsExpiredToken/%s", testUsername), nil)

	r.Header.Add("Authorization", "Bearer abcd")

	rr := httptest.NewRecorder()
	oauthMiddlewareTestMux.ServeHTTP(rr, r)

	if rr.Code != http.StatusFound {
		t.Errorf("User should've been redirected, got code %d", rr.Code)
		return
	}
		
}

func TestIsSluggedUserDeniesUnauthorizedUsers(t *testing.T) {
	path := "/TestIsSluggedUserDeniesUnauthorizedUsers/{user}" 	

	s := &mocks.Oauth2ServiceMock{}
	testUsername := "test"
	s.SetSpecificUser(testUsername)
	s.SetIsExpired(false)
	s.SetIsOkay(true)
	
	h := middleware.IsSluggedUser(doesNothingHandler, "user", s, initializedGateway, getenv)

	oauthMiddlewareTestMux.Handle(path, h)

	r := utils.GenerateRequest(t, "GET", fmt.Sprintf("/TestIsSluggedUserMatchesTokenToUser/%s", "otherUsername"), nil)
	r.Header.Add("Authorization", "Bearer abcd")
	rr := httptest.NewRecorder()
	oauthMiddlewareTestMux.ServeHTTP(rr, r)

	if rr.Code != http.StatusUnauthorized {
		t.Errorf("Invalid user was not rejected, code %d", rr.Code)
		return
	}
}

func TestIsSluggedUserRefreshesTokenIfNeeded(t *testing.T) {
	path := "/TestIsSluggedUserRefreshesTokenIfNeeded/{user}" 	

	s := &mocks.Oauth2ServiceMock{}
	testUsername := "test"
	s.SetSpecificUser(testUsername)
	s.SetIsExpired(true)
	s.SetIsOkay(true)
	// Set expiration time to way past now, this makes it look like refresh is needed (exp time + refresh time must be > time.now()), refresh time is 0 on token so exp time must be > time.now and expired must be set 
	s.SetTokenExpirationTime(int(time.Now().Unix()) + 500)
	
	h := middleware.IsSluggedUser(doesNothingHandler, "user", s, &mocks.Oauth2GatewayAlwaysAdmin{}, getenv)

	oauthMiddlewareTestMux.Handle(path, h)

	r := utils.GenerateRequest(t, "GET", fmt.Sprintf("/TestIsSluggedUserRefreshesTokenIfNeeded/%s", "otherUsername"), nil)
	r.Header.Add("Authorization", "Bearer abcd")
	rr := httptest.NewRecorder()
	oauthMiddlewareTestMux.ServeHTTP(rr, r)

	if rr.Code != http.StatusOK {
		t.Errorf("Status was not okay, code %d", rr.Code)
		return
	}

	cookies := rr.Result().Cookies()
	if len(cookies) != 1 {
		t.Errorf("Non-one number of cookeis set on request, set %d", len(cookies))
		return
	}

	cookie := cookies[0]
	tokenString, err := base64.RawURLEncoding.DecodeString(cookie.Value)
	if err != nil {
		t.Errorf("Error while decoding cookie value, err %s", err.Error())
		return
	}
	
	token := &models.Token{}
	err = json.Unmarshal(tokenString, token)
	if err != nil {
		t.Errorf("Error while unmarshaling token on cookie, err %s", err.Error())
		return 
	}

	if token.AccessToken != "a new token" {
		t.Errorf("Always admin service returns token with access token of literal 'a new token', expect that, got %s", token.AccessToken)
	}
}
