package oauth2_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/kaleb-white/letthemknow/message-server/gateways/oauth2/keycloak"
	"github.com/kaleb-white/letthemknow/message-server/mocks"
	"github.com/kaleb-white/letthemknow/message-server/models"
	"github.com/kaleb-white/letthemknow/message-server/services/oauth2/oauth2"
	"github.com/kaleb-white/letthemknow/message-server/stores/memory"
)

const DEFAULT_PAYLOAD string = `{
  "sub": "1234567890",
  "name": "John Doe",
  "admin": true,
  "iat": 1516239022
}`

// Expects unix int date now, unix int date expiration, string issuer
const PAYLOAD_ADJUSTABLE_DATE string = `{
  "sub": "1234567890",
  "name": "John Doe",
  "admin": true,
  "iat": %d,
	"exp": %d,
	"iss": "%s"
}`

const DEFAULT_HEADER string = `{
  "alg": "RS256",
  "typ": "JWT"
}`

const HEADER_ADJUSTABLE_KID string = `{
	"kid": "%s",
  "alg": "RS256",
  "typ": "JWT"
}`

// Missing first bracket
const BAD_HEADER string = `
  "alg": "HS256",
  "typ": "JWT"
}`

const CRIT_HEADER string = `{
  "alg": "HS256",
  "typ": "JWT"
	"crit": ["a", "b"]
}`

const INVALID_ALG_HEADER string = `{
  "alg": "ABC",
  "typ": "JWT"
}`

var getenv func(string) string
var globalStore memory.OIDCSessionCache = memory.OIDCSessionCache{}
var initializedGateway keycloak.KeycloakGateway = keycloak.KeycloakGateway{}
var initializedService oauth2.Oauth2Service = oauth2.Oauth2Service{}
var testKeys *rsa.PrivateKey
var alwaysAdminGateway mocks.Oauth2GatewayAlwaysAdmin = mocks.Oauth2GatewayAlwaysAdmin{}
var alwaysAdminService oauth2.Oauth2Service = oauth2.Oauth2Service{}

func TestMain(m *testing.M) {
	// Real service
	getenv = mocks.OauthEnvBuilder(map[string]string{}, []string{})
	err := globalStore.Init(context.Background(), getenv)
	if err != nil {
		println(err.Error())
		println("Init oidc session store failed")
		os.Exit(1)
	}
	err = initializedGateway.Init(context.Background(), &globalStore, getenv)
	if err != nil {
		println(err.Error())
		println("Init gateway failed")
		os.Exit(1)
	}
	err = initializedService.Init(context.Background(), &globalStore, &initializedGateway, getenv)
	if err != nil {
		println(err.Error())
		println("Init service failed")
	}

	// Keys
	key, err := rsa.GenerateKey(rand.Reader, 4096)
	if err != nil {
		println(err.Error())
		println("Create test key failed")
	}
	testKeys = key

	// Service with always admin gateway
	err = alwaysAdminGateway.Init(context.Background(), &globalStore, getenv)
	if err != nil {
		println(err.Error())
		println("Failed to initialize always admin gateway")
		return
	}
	alwaysAdminGateway.SetKeys(testKeys)
	err = alwaysAdminService.Init(context.Background(), &globalStore, &alwaysAdminGateway, getenv)
	if err != nil {
		println(err.Error())
		println("Failed to initialize always admin service") 
		return
	}

	os.Exit(m.Run())
}

func TestCheckAdmin(t *testing.T) {
	store := memory.OIDCSessionCache{}
	err := store.Init(context.Background(), getenv)
	if err != nil {
		t.Errorf("Failed to initialize store, error %s", err.Error())
		return
	}
	
	_, err = alwaysAdminGateway.AuthRedirectURL("5678")
	if err != nil {
		t.Errorf("Error setting up admin check, error %s", err.Error())
	}
	token, err := alwaysAdminGateway.CodeForToken(context.Background(), getenv, "1234", "5678")
	if err != nil {
		t.Errorf("Error setting up admin check, error %s", err.Error())
	}	

	authResult := alwaysAdminService.CheckAdmin(context.Background(), token, getenv)
	if !authResult.OK {
		t.Errorf("Auth result not ok, error %s", authResult.Error.Error())
	}
}

func TestInit(t *testing.T) {
	s := oauth2.Oauth2Service{}

	str1 := "string1"
	str2 := "string2"

	getenv := mocks.OauthEnvBuilder(map[string]string{"CLIENT_POOL_ID": str1, "ISSUER": str2}, []string{})
	s.Init(context.Background(), nil, nil, getenv)

	builtConfig := s.GetConfig()
	
	if builtConfig.AuthorizedParty != str1 {
		t.Errorf("azp was not saved correctly, wanted %s got %s", str1, builtConfig.AuthorizedParty)
	}

	if builtConfig.Issuer != str2 {
		t.Errorf("iss was not saved correctly, wanted %s got %s", str2, builtConfig.Issuer)
	}
}

/*{
	"sub": "1234567890",
	"name": "John Doe",
	"admin": true,
	"iat": 1797016767,
	"preferred_username": "abc"
}*/
var jwt string = "eyJhbGciOiJSUzI1NiIsInR5cCI6IkpXVCJ9.eyJzdWIiOiIxMjM0NTY3ODkwIiwibmFtZSI6IkpvaG4gRG9lIiwiYWRtaW4iOnRydWUsImlhdCI6MTc5NzAxNjc2NywicHJlZmVycmVkX3VzZXJuYW1lIjoiYWJjIn0.TT2vQWzNcAIjicZvNHCKjE2b6gN-eTHLpSJulH2LodEmEdIVdmgVw9Fuc0_uUH0Asaa4wybvYZrIBJqCkRF8aoAQdL51iBQjblO349DPZ4qHEgDu6I7O2WNlKxkpkoyj652-GIXYW9Vco5OL1pRE_ZBBmhIe0OmB-QbddcJgGIJhoEEKnTUMQaCBjSgq3nttNXHciCOwc4HO7cY4xj66oIn_CP0Oe1l0GhI5eLGhzAkYJFjcLqGdU85iOMrwhXpcxlTJspGn6fQ2OyVPcrBo_RZSj3D_XLQLnpQy9w3HtiKIEtlEaAIW9-_gfBbDzVJuJqZ-LzJLiKNaahzT2O0drA"

func TestGetClaimsFromGateway(t *testing.T) {
	s := oauth2.Oauth2Service{}

	err := s.Init(context.Background(), nil, &initializedGateway, getenv)
	if err != nil {
		t.Errorf("Intialization failed, error %s", err.Error())
	}


	claims, err := s.GetClaimsFromGateway(jwt)
	if err != nil {
		t.Errorf("Get claims failed, err %s", err.Error())
		return
	}
	
	iat := 1797016767
	if claims.IssuedAtUnixSeconds != iat {
		t.Errorf("Token decoded incorrectly, expected iat of %d, got %d", iat, claims.IssuedAtUnixSeconds)
	}

	username := "abc"
	if claims.Username != username {
		t.Errorf("Token decoded incorrectly, expected username of %s, got %s", username, claims.Username)
	} 
}

func TestVerificationBadHeader(t *testing.T) {
	token, err := mocks.MakeAccessToken(BAD_HEADER, DEFAULT_PAYLOAD, testKeys)		
	if err != nil {
		t.Errorf("Token-making util not working, err %s", err.Error())
	}

	_, err, _, _ = alwaysAdminService.VerifyAccessToken(context.Background(), token)
	if err == nil {
		t.Errorf("Bad header token verified, no err returned")
	}
}

func TestVerificationCritHeaderPresent(t *testing.T) {
	token, err := mocks.MakeAccessToken(CRIT_HEADER, DEFAULT_PAYLOAD, testKeys)		
	if err != nil {
		t.Errorf("Token-making util not working, err %s", err.Error())
	}

	_, err, _, _ = alwaysAdminService.VerifyAccessToken(context.Background(), token)
	if err == nil {
		t.Errorf("Crit header token verified, no err returned")
	}
}

func TestVerificationUnsupportedAlg(t *testing.T) {
	token, err := mocks.MakeAccessToken(INVALID_ALG_HEADER, DEFAULT_PAYLOAD, testKeys)		
	if err != nil {
		t.Errorf("Token-making util not working, err %s", err.Error())
	}

	_, err, _, _ = alwaysAdminService.VerifyAccessToken(context.Background(), token)
	if err == nil {
		t.Errorf("Crit header token verified, no err returned")
	}	
}

func TestVerificationNonsense(t *testing.T) {
	token, err := mocks.MakeAccessToken("non", "sense", testKeys)	
	if err != nil {
		t.Errorf("Token-making util not working, err %s", err.Error())
	}

	_, err, _, _ = alwaysAdminService.VerifyAccessToken(context.Background(), token)
	if err == nil {
		t.Errorf("Nonsense token verified, no err returned")
	}	
}

func TestVerificationJWKIdPresent(t *testing.T) {
	header := fmt.Sprintf(HEADER_ADJUSTABLE_KID, mocks.OAUTH2_MOCKS_DEFAULT_KEY_ID)
	payload := fmt.Sprintf(
		PAYLOAD_ADJUSTABLE_DATE, 
		time.Now().Unix(), 
		time.Now().Unix() + 300,
		alwaysAdminService.GetConfig().Issuer,
	)
	token, err := mocks.MakeAccessToken(header, payload, testKeys)	
	if err != nil {
		t.Errorf("Token-making util not working, err %s", err.Error())
	}
	
	claims, err, expired, timedOut := alwaysAdminService.VerifyAccessToken(context.Background(), token)
	if err != nil {
		t.Errorf("Validation failed on valid token, err %s", err.Error())
		return
	}

	if timedOut {
		t.Errorf("Time out while checking valid token")
		return
	}

	if claims == nil {
		t.Errorf("Claims missing on valid token")
	}

	if expired {
		t.Errorf("Unexpired token marked expired")
	}
}

func TestVerificationBadIssuer(t *testing.T) {
	header := fmt.Sprintf(HEADER_ADJUSTABLE_KID, mocks.OAUTH2_MOCKS_DEFAULT_KEY_ID)
	payload := fmt.Sprintf(
		PAYLOAD_ADJUSTABLE_DATE, 
		time.Now().Unix(), 
		time.Now().Unix() + 300,
		"some guy",
	)
	token, err := mocks.MakeAccessToken(header, payload, testKeys)	
	if err != nil {
		t.Errorf("Token-making util not working, err %s", err.Error())
	}

	_, err, _, _ = alwaysAdminService.VerifyAccessToken(context.Background(), token)
	if err == nil {
		t.Error("No err on token with bad issuer")
		return
	}
}

func TestVerificationReportedExpired(t *testing.T) {
	header := fmt.Sprintf(HEADER_ADJUSTABLE_KID, mocks.OAUTH2_MOCKS_DEFAULT_KEY_ID)
	payload := fmt.Sprintf(
		PAYLOAD_ADJUSTABLE_DATE, 
		time.Now().Unix(), 
		time.Now().Unix() - 300,
		getenv("KEYCLOAK_ISSUER"),
	)
	token, err := mocks.MakeAccessToken(header, payload, testKeys)	
	if err != nil {
		t.Errorf("Token-making util not working, err %s", err.Error())
	}

	_, err, expired, _ := alwaysAdminService.VerifyAccessToken(context.Background(), token)
	if err != nil {
		t.Errorf("Expected no error on expired token, err %s", err.Error())
		return
	}

	if !expired {
		t.Error("Expected token to be marked expired")
		return
	}
}

func TestVerficationTimesOut(t *testing.T) {
	payload := fmt.Sprintf(
		PAYLOAD_ADJUSTABLE_DATE, 
		time.Now().Unix(), 
		time.Now().Unix() + 300,
		alwaysAdminService.GetConfig().Issuer,
	)
	token, err := mocks.MakeAccessToken(DEFAULT_HEADER, payload, testKeys)	
	if err != nil {
		t.Errorf("Token-making util not working, err %s", err.Error())
	}

	expiredContext, cancel := context.WithTimeout(context.Background(), 0 * time.Second)
	defer func() {
		cancel()
	}()

	_, err, _, timedOut := alwaysAdminService.VerifyAccessToken(expiredContext, token)
	if !timedOut {
		t.Errorf("Expected verification to time out, instead got separate err %s", err.Error())	
	}
}

func TestGetTokenRemovesSession(t *testing.T) {
	key := "alsdfjaslkfj"
	err := globalStore.Set(context.Background(), key, models.OIDCSession{})	
	if err != nil {
		t.Errorf("Error while setting test key, err %s", err.Error())
	}
	
	alwaysAdminService.GetToken(context.Background(), "my key", key, getenv)

	_, found, err := globalStore.Get(context.Background(), key)
	if err != nil {
		t.Errorf("Error returned while getting deleted key, err %s", err.Error())
	}
	if found {
		t.Errorf("Admin service failed to delete key")
	}
}
