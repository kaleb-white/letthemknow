package keycloak

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"math/rand"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/kaleb-white/letthemknow/message-server/constants"
	"github.com/kaleb-white/letthemknow/message-server/interfaces"
	"github.com/kaleb-white/letthemknow/message-server/log"
	"github.com/kaleb-white/letthemknow/message-server/models"
	"github.com/kaleb-white/letthemknow/message-server/utils"
	oauthhttp "github.com/kaleb-white/letthemknow/message-server/utils/oauth_http"
	"github.com/kaleb-white/letthemknow/message-server/utils/requests"
)

const SOURCE_KEYCLOAK_GATEWAY string = "keycloak"

type Ouath2Context struct {
	wellKnown        WellKnown
	clientId         string
	tokenCallbackURL string
	logoutURL        string
	iss              string
}

type KeycloakGateway struct {
	sessionStore interfaces.KeyValueStore[models.OIDCSession]
	context      Ouath2Context
	getenv       func(string) string
	ready bool
}

// Only necessary env variables need to be checked by Init. Optional variables like timeout are not required.
func (k *KeycloakGateway) Init(ctx context.Context, sessionStore interfaces.KeyValueStore[models.OIDCSession], getenv func(string) string) error {
	log.Log(SOURCE_KEYCLOAK_GATEWAY, "Initializing keycloak gateway...", log.INFO)
	// Initialize store, add getenv
	err := sessionStore.Init(ctx, getenv)
	if err != nil {
		s := fmt.Sprintf("Failed to initialize session store, error: %s", err.Error())
		log.Log(SOURCE_KEYCLOAK_GATEWAY, s, log.DEBUG)
		return errors.New(s)
	}
	k.sessionStore = sessionStore
	k.getenv = getenv

	// Make sure client id and client secret present in env
	clientId := getenv("KC_CLIENT_POOL_ID")
	if clientId == "" {
		s := "Failed to find KC_CLIENT_POOL_ID in env"
		log.Log(SOURCE_KEYCLOAK_GATEWAY, s, log.DEBUG)
		return errors.New(s)
	}

	// Check client secret exists, but allow to remain in env
	clientSecret := getenv("KC_CLIENT_POOL_SECRET")
	if clientSecret == "" {
		s := "Failed to find KC_CLIENT_POOL_SECRET in env"
		log.Log(SOURCE_KEYCLOAK_GATEWAY, s, log.DEBUG)
		return errors.New(s)
	}

	k.context.clientId = clientId

	// Get direct url from env 
	baseUrl := getenv("KEYCLOAK_DIRECT_URL")
	if baseUrl == "" {
		s := "Failed to find KEYCLOAK_DIRECT_URL in env"
		return log.LogAndError(SOURCE_KEYCLOAK_GATEWAY, s)
	}

	// Build iss
	realm := getenv("KC_REALM")
	if realm == "" {
		s := "Failed to find KC_REALM (realm to get well known from during keycloak init must be specified in env"
		log.Log(SOURCE_KEYCLOAK_GATEWAY, s, log.DEBUG)
	}
	k.context.iss = fmt.Sprintf("http://%s/realms/%s", baseUrl, realm)

	// Build wellknown url
	KEYCLOAK_WELLKNOWN_ENDPOINT := fmt.Sprintf("%s/.well-known/uma2-configuration", k.context.iss)
	wellknownEndpointUrl, err := url.Parse(KEYCLOAK_WELLKNOWN_ENDPOINT)
	if err != nil {
		s := fmt.Sprintf("Failed to parse keycloak endpoint url, error: %s", err.Error())
		log.Log(SOURCE_KEYCLOAK_GATEWAY, s, log.DEBUG)
		return errors.New(s)
}

	// Build request
	request := http.Request{
		Method: "GET",
		URL:    wellknownEndpointUrl,
		Header: requests.DefaultHeaders(),
	}
	client := requests.DefaultClient(getenv)

	log.Log(SOURCE_KEYCLOAK_GATEWAY, "Requesting well known...", log.INFO)
	resp, err := requests.MakeRequestWithBackoffRetry(client, &request, 3, 1000, requests.Retry429)

	if err != nil {
		s := fmt.Sprintf("Request to keycloak for well known failed, error: %s", err.Error())
		log.Log(SOURCE_KEYCLOAK_GATEWAY, s, log.DEBUG)
		return errors.New(s)
	}

	// Decode well known
	wellKnownRaw, err := requests.Decode[WellKnown](resp)
	if err != nil {
		s := fmt.Sprintf("Decoding well known response failed, error: %s", err.Error())
		log.Log(SOURCE_KEYCLOAK_GATEWAY, s, log.DEBUG)
		return errors.New(s)
	}

	// Rewrite well known: 
	wellKnown, err := k.useProxyOrDirectUrls(&wellKnownRaw)
	if err != nil {
		return log.LogAndError(SOURCE_KEYCLOAK_GATEWAY, fmt.Sprintf("Rewriting well known failed, err %s", err.Error()))
	}

	// Check necessary configurations are set
	scopes, err := utils.ParseCommaSeparatedList(getenv, "KEYCLOAK_SCOPES")
	if err != nil {
		s := err.Error()
		log.Log(SOURCE_KEYCLOAK_GATEWAY, s, log.DEBUG)
		return err
	}
	authGrantType := getenv("KEYCLOAK_AUTH_GRANT_TYPE")
	keycloakResponseType := getenv("KEYCLOAK_RESPONSE_TYPE")
	keycloakChallengeType := getenv("KEYCLOAK_CHALLENGE_TYPE")
	if (
		authGrantType == "" ||
		keycloakResponseType == "" ||
		keycloakChallengeType == "") {
		s := fmt.Sprintf("Missing necessary configuration. KEYCLOAK_AUTH_GRANT_TYPE: %s, KEYCLOAK_RESPONSE_TYPE: %s, KEYCLOAK_CHALLENGE_TYPE: %s", authGrantType, keycloakResponseType, keycloakChallengeType)
		log.Log(SOURCE_KEYCLOAK_GATEWAY, s, log.DEBUG)
		return errors.New(s)
	}

	// Don't need to check token callback and logout, attach them now
	tokenCallbackURL, err := k.rewriteForAPIRedirect(constants.ROUTE_OAUTH_CALLBACK_RAW)
	if err != nil {
		return log.LogAndError(SOURCE_KEYCLOAK_GATEWAY, fmt.Sprintf("Failed to rewrite callback url, err %s", err.Error()))
	}

	logoutURL, err := k.rewriteForAPIRedirect(constants.ROUTE_OAUTH_LOGOUT_RAW)
	if err != nil {
		return log.LogAndError(SOURCE_KEYCLOAK_GATEWAY, fmt.Sprintf("Failed to rewrite logout url, err %s", err.Error()))
	}

	k.context.tokenCallbackURL = tokenCallbackURL
	k.context.logoutURL = logoutURL

	// Check that configurations are allowed by well known
	var missingScopes []string
	scopeMissing := false
	for _, scope := range scopes {
		if !slices.Contains(wellKnown.AvailableScopes, scope) {
			scopeMissing = true
			missingScopes = append(missingScopes, scope)
		}
	}
	if scopeMissing {
		s := fmt.Sprintf("Configured scopes are missing from well known. Requested: %s available: %s", strings.Join(missingScopes, ", "), strings.Join(wellKnown.AvailableScopes, ", "))
		log.Log(SOURCE_KEYCLOAK_GATEWAY, s, log.DEBUG)
		return errors.New(s)
	}

	if !slices.Contains(wellKnown.AvailableGrantTypes, authGrantType) {
		s := fmt.Sprintf("Auth grant type is missing from well known. Requested: %s available: %s", authGrantType, strings.Join(wellKnown.AvailableGrantTypes, ", "))
		log.Log(SOURCE_KEYCLOAK_GATEWAY, s, log.DEBUG)
		return errors.New(s)
	}

	if !slices.Contains(wellKnown.AvailableResponseTypes, keycloakResponseType) {
		s := fmt.Sprintf("Response type is missing from well known. requested: %s available: %s", keycloakResponseType, strings.Join(wellKnown.AvailableResponseTypes, ", "))
		log.Log(SOURCE_KEYCLOAK_GATEWAY, s, log.DEBUG)
		return errors.New(s)
	}

	if !slices.Contains(wellKnown.AvailableChallengeTypes, keycloakChallengeType) {
		s := fmt.Sprintf("Refresh grant type is missing from well known. requested: %s available: %s", keycloakChallengeType, strings.Join(wellKnown.AvailableChallengeTypes, ", "))
		log.Log(SOURCE_KEYCLOAK_GATEWAY, s, log.DEBUG)
		return errors.New(s)
	}

	// Set verified values in well known
	wellKnown.Scopes = strings.Join(scopes, " ") // Space separated list in redirects
	wellKnown.AuthGrantType = authGrantType
	wellKnown.ResponseType = keycloakResponseType
	wellKnown.ChallengeType = keycloakChallengeType

	// Log endpoints
	log.Log(SOURCE_KEYCLOAK_GATEWAY, 
		fmt.Sprintf(`
Wellknown established: 
- Auth endpoint: %s
- JWKS endpoint: %s
- Token endpoint: %s
- Logout endpoint: %s
	`, wellKnown.AuthorizationEndpoint, wellKnown.JwksEndpoint, wellKnown.TokenEndpoint, wellKnown.LogoutEndpoint), log.INFO)

	k.context.wellKnown = *wellKnown

	// Ensure building redirect URI doesn't fail, set ready to avoid returning not ready err
	k.ready = true
	_, err = k.AuthRedirectURL("")
	if err != nil {
		k.ready = false
		s := fmt.Sprintf("Building redirect URI failed after initilization completed, error: %s", err.Error())
		log.Log(SOURCE_KEYCLOAK_GATEWAY, s, log.DEBUG)
		return errors.New(s)
	}

	k.ready = true

	return nil
}

func (k *KeycloakGateway) GetWellKnown() *WellKnown {
	return &k.context.wellKnown
}


func (k *KeycloakGateway) ErrNotReady() error {
	if !k.Ready() {
		return errors.New("Keycloak gateway not ready")
	}
	return nil
}

func (k *KeycloakGateway) Ready() bool {
	return k.ready && k.sessionStore.Ready()
}

var jwksLock sync.RWMutex
var jwks *models.JWKS
var jwksFetchErr error

func setJwksFetchResult(newJwks *models.JWKS, newJwksFetchErr error) {
	jwksLock.Lock()	
	defer jwksLock.Unlock()
	jwks = newJwks
	jwksFetchErr = newJwksFetchErr
}

func (k *KeycloakGateway) jwksRequest(ctx context.Context) {
	client := requests.DefaultClient(k.getenv)

	// Build request
	req, err := http.NewRequestWithContext(ctx, "GET", k.context.wellKnown.JwksEndpoint, nil)
	if err != nil {
		s := fmt.Sprintf("Building request for JWKS endpoint failed, error: %s", err.Error())
		log.Log(SOURCE_KEYCLOAK_GATEWAY, s, log.DEBUG)
		setJwksFetchResult(nil, errors.New(s))
		return
	}

	// Make request
	resp, err := requests.MakeRequestWithBackoffRetry(client, req, 1, 500, requests.Retry429)
	if err != nil {
		s := fmt.Sprintf("Fetching JWKS endpoint failed, error: %s", err.Error())
		log.Log(SOURCE_KEYCLOAK_GATEWAY, s, log.DEBUG)
		setJwksFetchResult(nil, errors.New(s))
		return
	}

	// Decode
	jwksNotPtr, err := requests.Decode[models.JWKS](resp)
	if err != nil {
		s := fmt.Sprintf("Decoding jwks response failed, error: %s", err.Error())
		log.Log(SOURCE_KEYCLOAK_GATEWAY, s, log.DEBUG)
		setJwksFetchResult(nil, errors.New(s))
		return
	}

	setJwksFetchResult(&jwksNotPtr, nil)
}

func (k *KeycloakGateway) GetJWKS(ctx context.Context, forceRefresh bool) (*models.JWKS, error) {
	if e := k.ErrNotReady(); e != nil {
		return nil, e
	}

	select {
	case <-ctx.Done():
		err := ""
		if ctx.Err() == nil {
			err = "Failed to get JWKS"
		} else if ctx.Err() == context.DeadlineExceeded {
			err = "JWKS fetch operation timed out"
		} else {
			err = fmt.Sprintf("JWKS fetch operation failed: %s", ctx.Err().Error())
		}
		log.Log(SOURCE_KEYCLOAK_GATEWAY, err, log.DEBUG)
		return nil, errors.New(err)

	default:
		jwksLock.RLock()
		if jwks == nil || forceRefresh {
			jwksLock.RUnlock()
			k.jwksRequest(ctx)
		}

		jwksLock.RLock()
		jwksLock.RUnlock()
		return jwks, jwksFetchErr
	}
}

const lettersNumbers = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ1234567890"

var offset int64 = 0
var prevTime int64 = 0

func generateRandomBytes() []byte {
	var src rand.Source

	t := time.Now().UnixNano()
	if prevTime == t {
		src = rand.NewSource(t + offset)
		offset++
	} else {
		src = rand.NewSource(t)
	}
	prevTime = t

	const letterIdxBits = 7 // 62 indices < 2^7 > 2^6
	const letterIdxMask = 1<<letterIdxBits - 1
	const letterIdxMax = 63 / letterIdxBits // Equivalent to floor: producing fp value requires fp operand

	n := 128
	b := make([]byte, n)
	for i, cache, remain := n-1, src.Int63(), letterIdxMax; i >= 0; {
		if remain == 0 {
			cache, remain = src.Int63(), letterIdxMax
		}
		if idx := int(cache & letterIdxMask); idx < len(lettersNumbers) {
			b[i] = lettersNumbers[idx]
			i--
		}
		cache >>= letterIdxBits
		remain--
	}

	return b
}

func generateChallenge(verifier []byte) string {
	hash := sha256.New()
	hash.Write(verifier)
	h := hash.Sum(nil)

	return base64.RawURLEncoding.EncodeToString(h)
}

// Returns session (becomes state), nonce, challenge, err. Pass a state string to append it after a '.' to the sesionId. To be used for correct redirects?
func (k *KeycloakGateway) GenerateAndStoreSecurityParams(flowFinishedRedirectUrl string) (string, string, string, error) {
	sessionId := string(generateRandomBytes())
	state := oauthhttp.AttachRedirectToState(sessionId, flowFinishedRedirectUrl)

	verifierBytes := generateRandomBytes()
	verifier := string(verifierBytes)
	challenge := generateChallenge(verifierBytes)

	nonce := string(generateRandomBytes())

	authSession := models.OIDCSession{
		Nonce:    nonce,
		Verifier: verifier,
	}

	ctx := context.Background()
	err := k.sessionStore.Set(ctx, state, authSession)
	if ctx.Err() != nil {
		return "", "", "", ctx.Err()
	} else if err != nil {
		return "", "", "", err
	}

	return state, nonce, challenge, nil
}

func (k *KeycloakGateway) AuthRedirectURL(flowFinishedRedirectUrl string) (*url.URL, error) {
	if e := k.ErrNotReady(); e != nil {
		return nil, e
	}

	params := url.Values{}
	params.Add("response_type", k.context.wellKnown.ResponseType)
	params.Add("client_id", k.context.clientId)
	params.Add("scope", k.context.wellKnown.Scopes)
	params.Add("redirect_uri", k.context.tokenCallbackURL)
	params.Add("response_mode", "query")
	params.Add("code_challenge_method", "S256")

	state, nonce, challenge, err := k.GenerateAndStoreSecurityParams(flowFinishedRedirectUrl)
	if err != nil {
		return nil, err
	}

	params.Add("code_challenge", challenge)
	params.Add("nonce", nonce)
	params.Add("state", state)

	redirectUrl, err := url.Parse(k.context.wellKnown.AuthorizationEndpoint + "/?" + params.Encode())

	if err != nil {
		return nil, err
	}

	return redirectUrl, nil
}

func (k *KeycloakGateway) LogoutRedirectURL(token *models.Token) (*url.URL, error) {
	if e := k.ErrNotReady(); e != nil {
		return nil, e
	}

	params := url.Values{}
	params.Add("id_token_hint", token.IdToken)
	params.Add("client_id", k.context.clientId)
	params.Add("post_logout_redirect_uri", k.context.logoutURL)

	redirectUrl, err := url.Parse(k.context.wellKnown.LogoutEndpoint + "/?" + params.Encode())

	if err != nil {
		return nil, err
	}

	return redirectUrl, nil
}

func (k *KeycloakGateway) buildTokenRequest(ctx context.Context, getenv func(string) string, state string, code string) (*http.Request, error) {
	// State check (should be checked in service too)
	session, found, err := k.sessionStore.Get(ctx, state)
	if err != nil {
		return nil, err
	} else if !found {
		return nil, errors.New("Session not found")
	} else if session.Verifier == "" {
		return nil, errors.New("Missing verifier for given challenge")
	}
	
	data := url.Values{}
	data.Set("grant_type", "authorization_code")
	data.Set("client_id", k.context.clientId)
	data.Set("client_secret", getenv("KC_CLIENT_POOL_SECRET"))
	data.Set("redirect_uri", k.context.tokenCallbackURL)
	data.Set("iss", k.context.iss)
	data.Set("state", state)
	data.Set("code_verifier", session.Verifier)
	data.Set("code", code)

	// Create base request
	url := k.context.wellKnown.TokenEndpoint
	req, err := http.NewRequestWithContext(ctx, "POST", url, strings.NewReader(data.Encode()))
	if err != nil {
		return nil, err
	}

	// Set headers
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return req, nil
}

func (k *KeycloakGateway) CodeForToken(ctx context.Context, getenv func(string) string, authCode string, sessionId string) (*models.Token, error) {
	if e := k.ErrNotReady(); e != nil {
		return nil, e
	}

	select {
	case <-ctx.Done():
		err := ""
		if ctx.Err() == nil {
			err = "Failed to generate token"
		} else if ctx.Err() == context.DeadlineExceeded {
			err = "Token fetch operation timed out"
		} else {
			err = fmt.Sprintf("Token fetch operation failed: %s", ctx.Err().Error())
		}
		log.Log(SOURCE_KEYCLOAK_GATEWAY, err, log.DEBUG)
		return nil, errors.New(err)

	default:
		client := requests.DefaultClient(getenv)

		request, err := k.buildTokenRequest(ctx, getenv, sessionId, authCode)

		if err != nil {
			s := fmt.Sprintf("Failed to build token request: %s", err.Error())
			log.Log(SOURCE_KEYCLOAK_GATEWAY, s, log.DEBUG)
			return nil, errors.New(s)
		}

		resp, err := requests.MakeRequestWithBackoffRetry(client, request, 2, 1000, requests.Retry429)
		if err != nil {
			s := fmt.Sprintf("Request for token failed: %s", err.Error())
			log.Log(SOURCE_KEYCLOAK_GATEWAY, s, log.DEBUG)
			return nil, errors.New(s)
		}

		jwt, err := requests.Decode[models.Token](resp)
		if err != nil {
			s := fmt.Sprintf("Decoding token failed: %s", err.Error())
			log.Log(SOURCE_KEYCLOAK_GATEWAY, s, log.DEBUG)
			return nil, errors.New(s)
		}

		return &jwt, nil
	}
}

type refreshRequestBody struct {
	GrantType    string `json:"grant_type"`
	ClientId     string `json:"client_id"`
	ClientSecret string `json:"client_secret"`
	RefreshToken string `json:"refresh_token"`
}

func (k *KeycloakGateway) buildRefreshTokenRequest(ctx context.Context, getenv func(string) string, refreshToken string) (*http.Request, error) {
	// Create base request
	url := k.context.wellKnown.TokenEndpoint
	req, err := http.NewRequestWithContext(ctx, "POST", url, nil)
	if err != nil {
		return nil, err
	}

	// Set headers
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	// Encode body
	body := refreshRequestBody{
		GrantType:    "refresh_token",
		ClientId:     k.context.clientId,
		ClientSecret: getenv("KC_CLIENT_POOL_SECRET"),
		RefreshToken: refreshToken,
	}

	err = requests.Encode(req, body)
	if err != nil {
		return nil, err
	}

	// Parse as form
	err = req.ParseForm()
	if err != nil {
		return nil, err
	}

	return req, nil
}

func (k *KeycloakGateway) RefreshTokenForToken(ctx context.Context, getenv func(string) string, token *models.Token) (*models.Token, error) {
	if e := k.ErrNotReady(); e != nil {
		return nil, e
	}

	select {
	case <-ctx.Done():
		err := ""
		if ctx.Err() == nil {
			err = "Failed to generate token"
		} else if ctx.Err() == context.DeadlineExceeded {
			err = "Refresh token fetch operation timed out"
		} else {
			err = fmt.Sprintf("Refresh token fetch operation failed: %s", ctx.Err().Error())
		}
		log.Log(SOURCE_KEYCLOAK_GATEWAY, err, log.DEBUG)
		return nil, errors.New(err)

	default:
		client := requests.DefaultClient(getenv)

		request, err := k.buildRefreshTokenRequest(ctx, getenv, token.RefreshToken)

		if err != nil {
			s := fmt.Sprintf("Failed to build refresh token request: %s", err.Error())
			log.Log(SOURCE_KEYCLOAK_GATEWAY, s, log.DEBUG)
			return nil, errors.New(s)
		}

		resp, err := requests.MakeRequestWithBackoffRetry(client, request, 2, 1000, requests.Retry429)
		if err != nil {
			s := fmt.Sprintf("Request for refresh token failed: %s", err.Error())
			log.Log(SOURCE_KEYCLOAK_GATEWAY, s, log.DEBUG)
			return nil, errors.New(s)
		}

		jwt, err := requests.Decode[models.Token](resp)
		if err != nil {
			s := fmt.Sprintf("Decoding token failed: %s", err.Error())
			log.Log(SOURCE_KEYCLOAK_GATEWAY, s, log.DEBUG)
			return nil, errors.New(s)
		}

		return &jwt, nil
	}
}

var intOrFloatValuedClaims [2]string = [2]string{"exp", "iat"}
var stringValuedClaims [9]string = [9]string{"email", "preferred_username", "given_name", "family_name", "jti", "iss", "aud", "sub", "azp"}
var sliceValuedClaims [1]string = [1]string{"groups"}

// Json package returns float64 for ints
func extractInt(claim any) (int, bool) {
	if claim == nil {
		return 0, true
	}

	typ := reflect.TypeOf(claim)
	switch typ.Kind() {
	case reflect.Float32:
		asFloat32, ok := claim.(float32)
		if !ok {
			return 0, false
		}
		return int(asFloat32), true
	case reflect.Float64:
		asFloat64, ok := claim.(float64)
		if !ok {
			return 0, false
		}
		return int(asFloat64), true
	case reflect.Int:
		asInt, ok := claim.(int)
		return asInt, ok
	default:
		return 0, false
	}
}

// Keycloak specific claims
// Really there shouldn't be an error here so returning first error shouldn't be an issue
func (k *KeycloakGateway) ExtractClaims(claims map[string]any) (*models.Claims, error) {
	if e := k.ErrNotReady(); e != nil {
		return nil, e
	}

	// Check types
	for _, claim := range intOrFloatValuedClaims {
		claimValueType := reflect.TypeOf(claims[claim])
		if claimValueType == nil {
			continue
		}

		if claimValueType.Kind() != reflect.Int && claimValueType.Kind() != reflect.Float64 && claimValueType.Kind() != reflect.Float32 {
			s := fmt.Sprintf("Expected int, float32, or float64 claim for claim %s, got %s", claim, claimValueType.Name())
			log.Log(SOURCE_KEYCLOAK_GATEWAY, s, log.ERROR) // Error justified here
			return nil, errors.New(s)
		}
	}

	for _, claim := range stringValuedClaims {
		claimValueType := reflect.TypeOf(claims[claim])
		if claimValueType == nil {
			continue
		}

		if claimValueType.Kind() != reflect.String {
			s := fmt.Sprintf("Expected string claim for claim %s, got %s", claim, claimValueType.Name())
			log.Log(SOURCE_KEYCLOAK_GATEWAY, s, log.ERROR) // Error justified here
			return nil, errors.New(s)
		}
	}

	for _, claim := range sliceValuedClaims {
		claimValueType := reflect.TypeOf(claims[claim])
		if claimValueType == nil {
			continue
		}		

		if claimValueType.Kind() != reflect.Slice {
			s := fmt.Sprintf("Expected string claim for claim %s, got %s", claim, claimValueType.Name())
			log.Log(SOURCE_KEYCLOAK_GATEWAY, s, log.ERROR) // Error justified here
			return nil, errors.New(s)
		}
	}

	claimMap := &models.Claims{}

	// Apply unerrored casts
	expirationUnixSeconds, expirationUnixSecondsOk := extractInt(claims["exp"])
	if expirationUnixSecondsOk {
		claimMap.ExpirationUnixSeconds = expirationUnixSeconds
	}

	issuedAtUnixSeconds, issuedAtUnixSecondsOk := extractInt(claims["iat"])
	if issuedAtUnixSecondsOk {
		claimMap.IssuedAtUnixSeconds = issuedAtUnixSeconds
	}	

	username, usernameOk := claims["preferred_username"].(string)
	if usernameOk {
		claimMap.Username = username
	}

	email, emailOk := claims["email"].(string)
	if emailOk {
		claimMap.Email = email
	}

	givenName, givenNameOk := claims["given_name"].(string)
	if givenNameOk {
		claimMap.FirstName = givenName	
	}

	familyName, familyNameOk := claims["family_name"].(string)
	if familyNameOk {
		claimMap.LastName = familyName	
	}

	JWTID, JWTIDOk := claims["jti"].(string)
	if JWTIDOk {
		claimMap.JWTID = JWTID	
	}

	issuer, issuerOk := claims["iss"].(string)
	if issuerOk {
		claimMap.Issuer = issuer	
	}

	audience, audienceOk := claims["aud"].(string)
	if audienceOk {
		claimMap.Audience = audience
	}

	subject, subjectOk := claims["sub"].(string)
	if subjectOk {
		claimMap.Subject = subject	
	}

	authorizedParty, authorizedPartyOk := claims["azp"].(string)
	if authorizedPartyOk {
		claimMap.AuthorizedParty = authorizedParty
			
	}
	
	sessionId, sessionIdOk := claims["sid"].(string)
	if sessionIdOk {
		claimMap.SessionId = sessionId	
	}

	groups, groupsOk := claims["groups"].([]string)
	if groupsOk {
		claimMap.Groups = groups
	}

	return claimMap, nil
}

func (k *KeycloakGateway) IsUserInGroup(claims *models.Claims, group string) bool {
	for _, registeredGroup := range claims.Groups {
		if strings.Contains(registeredGroup, group) {
			return true
		}
	}
	return false
}
