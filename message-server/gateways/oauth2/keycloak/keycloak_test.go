package keycloak_test

import (
	"context"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/kaleb-white/letthemknow/message-server/gateways/oauth2/keycloak"
	"github.com/kaleb-white/letthemknow/message-server/mocks"
	"github.com/kaleb-white/letthemknow/message-server/stores/memory"
	oauthhttp "github.com/kaleb-white/letthemknow/message-server/utils/oauth_http"
)

var normalGetenv func(string) string = mocks.OauthEnvBuilder(map[string]string{}, []string{})

var globalStore memory.OIDCSessionCache = memory.OIDCSessionCache{}
var initializedGateway keycloak.KeycloakGateway = keycloak.KeycloakGateway{}

func TestMain(m *testing.M) {
	initializedGateway.Init(context.Background(), &globalStore, normalGetenv)
	os.Exit(m.Run())
}

func TestInitFailsMissingGateway(t *testing.T) {
	getenv := mocks.OauthEnvBuilder(map[string]string{}, []string{"KC_CLIENT_POOL_ID"})

	store := memory.OIDCSessionCache{}
	store.Init(context.Background(), getenv)

	k := keycloak.KeycloakGateway{}
	err := k.Init(context.Background(), &store, getenv)

	if err == nil {
		t.Errorf("Expected init to error on missing client id, got: nil")
		return
	}

	match, regexpErr := regexp.Match("CLIENT.?POOL", []byte(err.Error()))
	if regexpErr != nil {
		t.Errorf("Failed to parse regexp matching CLIENT.?POOL in init test with missing client pool")
		return
	}
	if match == false {
		t.Errorf("Did not find mention of client pool in client pool err, wanted CLIENT.?POOL match, got %s", err.Error())
	}
}

func TestInitFailsBadResponseType(t *testing.T) {
	getenv := mocks.OauthEnvBuilder(map[string]string{"KEYCLOAK_RESPONSE_TYPE": "asjdfhasdlfjasdlkf"}, []string{})

	store := memory.OIDCSessionCache{}
	store.Init(context.Background(), getenv)

	k := keycloak.KeycloakGateway{}
	err := k.Init(context.Background(), &store, getenv)

	if err == nil {
		t.Errorf("Expected init to error on bad KEYCLOAK_RESPONSE_TYPE, got: nil")
		return
	}
}

func TestInitRewritesWellknown(t *testing.T) {
	getenv := mocks.OauthEnvBuilder(map[string]string{}, []string{})

	store := memory.OIDCSessionCache{}
	store.Init(context.Background(), getenv)

	k := keycloak.KeycloakGateway{}
	err := k.Init(context.Background(), &store, getenv)
	if err != nil {
		t.Errorf("Init failed during rewrite test, err %s", err.Error())
		return
	}

	wk := k.GetWellKnown()

	if strings.Contains(wk.TokenEndpoint, getenv("KEYCLOAK_PROXY_URL")) {
		t.Errorf("Well known token endpoint had proxy url, should've have direct url")
	}

	if !strings.Contains(wk.JwksEndpoint, getenv("KEYCLOAK_DIRECT_URL")) {
		t.Errorf("JWKS endpoint didn't have proxy url")
	}

	if strings.Contains(wk.AuthorizationEndpoint, getenv("KEYCLOAK_DIRECT_URL")) {
		t.Errorf("Auth endpoint had direct url, should've had proxy url") 
	}

	if !strings.Contains(wk.LogoutEndpoint, getenv("KEYCLOAK_PROXY_URL")) {
		t.Errorf("Logout endpoint didn't have redirect url")
	}
}

func TestInitSucceeds(t *testing.T) {
	store := memory.OIDCSessionCache{}

	k := keycloak.KeycloakGateway{}
	err := k.Init(context.Background(), &store, normalGetenv)

	if err != nil {
		t.Errorf("Expected no error on init, got: %s", err.Error())
		return
	}
}

func TestGenerateAndStoreSecurityParams(t *testing.T) {
	session, nonce, challenge, err := initializedGateway.GenerateAndStoreSecurityParams("")

	if err != nil {
		t.Errorf("Expected no error during generate, got: %s", err.Error())
		return
	}

	if session == "" || nonce == "" || challenge == "" {
		t.Errorf("At least one value was zero value: session was %s, nonce was %s, challenge was %s", session, nonce, challenge)
		return
	}

	if session == nonce {
		t.Errorf("Session was equal to nonce, session: %s, nonce: %s", session, nonce)
	}
	if session == challenge {
		t.Errorf("Session was equal to challenge, session: %s, nonce: %s", session, challenge)
	}
	if nonce == challenge {
		t.Errorf("Nonce was equal to challenge, nonce: %s, challenge: %s", nonce, challenge)
	}
}

func TestGenerateAndStoreSecurityParamsStoresSession(t *testing.T) {
	session, nonce, _, err := initializedGateway.GenerateAndStoreSecurityParams("")

	if err != nil {
		t.Errorf("Expected no error during generate, got: %s", err.Error())
		return
	}

	oidcSession, _, err := globalStore.Get(context.Background(), session)
	if err != nil {
		t.Errorf("Expected no error during fetch, got: %s", err.Error())
		return
	}

	if oidcSession.Nonce != nonce {
		t.Errorf("oidcSession nonce was not what was expected, wanted %s got %s", nonce, oidcSession.Nonce)
	}
}

func TestAuthRedirectUrlBuildDoesntFail(t *testing.T) {
	url, err := initializedGateway.AuthRedirectURL("abcd")
	if err != nil {
		t.Errorf("Expected no error building auth redirect, got %s", err.Error())
		return
	}

	sessionId := url.Query().Get("state")
	if sessionId == "" {
		t.Errorf("Zero value sessionId encoded into url. Url: %s", url.RawQuery)
		return
	}

	_, redirect := oauthhttp.DetachRedirectFromState(sessionId)
	if redirect != "abcd" {
		t.Errorf("State encoded incorrectly into redirect url, got %s, expected abcd", redirect)
		return
	}

	oidcSession, _, err := globalStore.Get(context.Background(), sessionId)
	if err != nil {
		t.Errorf("Expected no error getting sessionId from auth redirect, got %s", err.Error())
		return
	}

	nonce := url.Query().Get("nonce")

	if oidcSession.Nonce != nonce {
		t.Errorf("Url nonce was not equal to stored session nonce, url nonce %s, session nonce %s", nonce, oidcSession.Nonce)
	}
}

func TestExtractClaimsValidMap(t *testing.T) {
	m := map[string]any{
		"email":              "abc",
		"preferred_username": "def",
		"given_name":         "ghi",
		"family_name":        "jkl",
		"groups":             []string{"mno"},
	}

	claims, err := initializedGateway.ExtractClaims(m)
	if err != nil {
		t.Errorf("Valid claims errored, err %s", err.Error())
		return
	}

	if claims.Email != "abc" || claims.Username != "def" || claims.Groups[0] != "mno" {
		t.Errorf("Valid claims returned bad info, wanted email %s, got %s, wanted username %s, got %s, wanted groups[0] %s, got %s", "abc", claims.Email, "def", claims.Username, "mno", claims.Groups[0])
	}
}

func TestGetJWKSGoldenPath(t *testing.T) {
	jwks, err := initializedGateway.GetJWKS(context.Background(), false)
	if err != nil {
		t.Errorf("Failed to get JWKS, err %s", err.Error())
	}

	if jwks == nil {
		t.Errorf("JWKS was nil")
		return
	}

	if len(jwks.Keys) == 0 {
		t.Errorf("jwks keys has no keys")
	}
}
