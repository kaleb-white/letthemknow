package oauth2

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	gateways "github.com/kaleb-white/letthemknow/message-server/gateways/oauth2"
	"github.com/kaleb-white/letthemknow/message-server/interfaces"
	"github.com/kaleb-white/letthemknow/message-server/log"
	"github.com/kaleb-white/letthemknow/message-server/models"
	"github.com/kaleb-white/letthemknow/message-server/utils"
)

const SOURCE_OAUTH2_SERVICE string = "oauth2_service"

var ACCEPTED_JWAS []string = []string{"RS256"}

type config struct {
	Issuer          string
	AuthorizedParty string
	IsDev 					bool
}

type Oauth2Service struct {
	sessionStore      interfaces.KeyValueStore[models.OIDCSession]
	authServerGateway gateways.Oauth2
	config           	config
	ready 						bool
}

func (o *Oauth2Service) Init(ctx context.Context, sessionStore interfaces.KeyValueStore[models.OIDCSession], authServerGateway gateways.Oauth2, getenv func(string) string) error {
	o.authServerGateway = authServerGateway
	o.sessionStore = sessionStore

	authorizedParty, authorizedPartyMissingErr := utils.ParseEnvString(getenv, "CLIENT_POOL_ID", "")
	issuer, issuerMissingErr := utils.ParseEnvString(getenv, "ISSUER", "")

	if authorizedPartyMissingErr != nil || issuerMissingErr != nil {
		s := fmt.Sprintf("Client id CLIENT_POOL_ID or iss ISSUER missing from env, authorized party %s, issuer %s", authorizedParty, issuer)
		return log.LogAndError(SOURCE_OAUTH2_SERVICE, s)
	}

	o.config = config{
		Issuer:          issuer,
		AuthorizedParty: authorizedParty,
	}

	if utils.IsDev(getenv) {
		o.config.IsDev = true
	}
	

	o.ready = true

	return nil
}

func (o *Oauth2Service) GetSessionStore() interfaces.KeyValueStore[models.OIDCSession] {
	return o.sessionStore
}

func (o *Oauth2Service) GetAuthServerGateway() gateways.Oauth2 {
	return o.authServerGateway
}

func (o *Oauth2Service) GetConfig() *config {
	return &o.config
}

func (o *Oauth2Service) ErrNotReady() error {
	if !o.Ready() {
		return errors.New("Oauth2 service not ready")
	}
	return nil
}

func (o *Oauth2Service) Ready() bool {
	if o.authServerGateway == nil || o.sessionStore == nil {
		return false
	}
	return o.authServerGateway.Ready() && 
	o.sessionStore.Ready() &&
	o.ready
}

// JSON object signing and encryption
// KID is an optional field, and there are other optional jose headers that can be used to narrow down the specified key... whatever
type jose struct {
	Alg   string   `json:"alg"`
	KeyID string   `json:"kid"`
	Crit  []string `json:"crit"`
}

func splitAndDecodeJWT(accessToken string) (*[]byte, *[]byte, *[]byte, error) {
	if strings.Count(accessToken, ".") < 1 {
		s := "RFC7519 7.2.1 failed during access token verify"
		return nil, nil, nil, log.LogAndError(SOURCE_OAUTH2_SERVICE, s)
	}

	// Extract pieces
	split := strings.Split(accessToken, ".")
	if len(split) < 3 {
		s := "accessToken had < 2 .'s in it"
		return nil, nil, nil, log.LogAndError(SOURCE_OAUTH2_SERVICE, s)
	}
	if len(split) > 3 {
		s := "Presented JWT is a JWE, JWEs not accepted by this client"
		return nil, nil, nil, log.LogAndError(SOURCE_OAUTH2_SERVICE, s)
	}
	joseString := split[0]
	payloadString := split[1]
	signatureString := split[2]

	// Decode and check for errors
	joseDecoded, joseDecodingErr := base64.RawURLEncoding.DecodeString(joseString)
	payloadDecoded, payloadDecodingErr := base64.RawURLEncoding.DecodeString(payloadString)
	signature, signatureDecodingErr := base64.RawURLEncoding.DecodeString(signatureString)
	if joseDecodingErr != nil || payloadDecodingErr != nil || signatureDecodingErr != nil {
		s := fmt.Sprintf("Failed to base64 raw url decode jws: jose err %s, payload err %s, signature err %s", joseDecodingErr.Error(), payloadDecodingErr.Error(), signatureDecodingErr.Error())
		return nil, nil, nil, log.LogAndError(SOURCE_OAUTH2_SERVICE, s)
	}
	return &joseDecoded, &payloadDecoded, &signature, nil
}

func (o *Oauth2Service) GetClaimsFromGateway(accessToken string) (*models.Claims, error) {
	// Decode
	_, payloadDecodedPtr, _, err := splitAndDecodeJWT(accessToken)
	if err != nil {
		return nil, err
	}
	payload := *payloadDecodedPtr
	var claimMap map[string]any
	err = json.NewDecoder(bytes.NewReader(payload)).Decode(&claimMap)
	if err != nil {
		return nil, err
	}

	// Defer to gateway
	return o.authServerGateway.ExtractClaims(claimMap)
}

func (o *Oauth2Service) FindMatchingJwk(ctx context.Context, header *jose) (*models.JWK, error) {
	var jwk *models.JWK = nil
	var jwks *models.JWKS = nil
	findJwk := func() {
		// Case 1: key id unspecified
		if header.KeyID != "" {
			for _, jwkCandidate := range jwks.Keys {
				if jwkCandidate.Algorithm == header.Alg {
					jwk = &jwkCandidate
					break
				}
			}
		} else {
			// Case 2: key id specified
			for _, jwkCandidate := range jwks.Keys {
				if jwkCandidate.Algorithm == header.Alg && jwkCandidate.KeyID == header.KeyID {
					jwk = &jwkCandidate
				}
			}
		}
	}

	// Fetch without forcing refresh
	jwks, err := o.authServerGateway.GetJWKS(ctx, false)
	if err != nil || jwks == nil {
		s := fmt.Sprintf("Failed to get jwks, err %s", err.Error())
		return nil, log.LogAndError(SOURCE_OAUTH2_SERVICE, s)
	}

	findJwk()	
	if jwk != nil {
		return jwk, nil	
	}

	// Try refetch before failing
	jwks, err = o.authServerGateway.GetJWKS(ctx, true)
	if err != nil || jwks == nil {
		s := fmt.Sprintf("Failed to get jwks, err %s", err.Error())
		return nil, log.LogAndError(SOURCE_OAUTH2_SERVICE, s)
	}
	
	findJwk()
	if jwk != nil {
		return jwk, nil
	}
	s := fmt.Sprintf("No matching key candidate for alg %s and kid %s", header.Alg, header.KeyID)
	return nil, log.LogAndError(SOURCE_OAUTH2_SERVICE, s)

}

// https://www.rfc-editor.org/info/rfc7519/#section-7 and
// https://www.rfc-editor.org/info/rfc7515#section-5.2
// Return claims, error, expired 
func (o *Oauth2Service) RunAccessTokenVerification(ctx context.Context, accessToken string) (*models.Claims, error, bool) {
	joseDecodedPtr, payloadDecodedPtr, signaturePtr, err := splitAndDecodeJWT(accessToken)
	if err != nil {
		return nil, err, false
	}
	joseDecoded, payloadDecoded, signature := *joseDecodedPtr, *payloadDecodedPtr, *signaturePtr

	// Convert and validate jose
	header := jose{}
	err = json.NewDecoder(bytes.NewReader(joseDecoded)).Decode(&header)
	if err != nil {
		s := fmt.Sprintf("Failed to decode jws header, err %s", err.Error())
		return nil, log.LogAndError(SOURCE_OAUTH2_SERVICE, s), false
	}
	if len(header.Crit) > 0 {
		s := "Crit jws header unsupported by this application"
		return nil, log.LogAndError(SOURCE_OAUTH2_SERVICE, s), false
	}
	if header.Alg == "" {
		s := "Alg jws header required by this application"
		return nil, log.LogAndError(SOURCE_OAUTH2_SERVICE, s), false
	}
	if !slices.Contains(ACCEPTED_JWAS, header.Alg) {
		s := fmt.Sprintf("Alg %s not supported, only %s supported", header.Alg, strings.Join(ACCEPTED_JWAS, ", "))
		return nil, log.LogAndError(SOURCE_OAUTH2_SERVICE, s), false
	}

	// Validate payload json
	err = json.NewDecoder(bytes.NewReader(payloadDecoded)).Decode(&map[string]any{})
	if err != nil {
		s := fmt.Sprintf("Failed to decode jws payload, err %s", err.Error())
		return nil, log.LogAndError(SOURCE_OAUTH2_SERVICE, s), false
	}

	// Find JWK
	jwk, err := o.FindMatchingJwk(ctx, &header)
	if err != nil {
		return nil, err, false
	}	

	// Validate
	var validationErr error = nil
	// ASCII(BASE64URL(UTF8(JWS Protected Header)) || '.' || BASE64URL(JWS Payload))
	signingInput := []byte(strings.Join(strings.Split(accessToken, ".")[:2], "."))
	switch header.Alg {
	case "RS256":
		validationErr = RS256{}.Validate(signingInput, signature, jwk)
	default:
		s := fmt.Sprintf("Algorithm %s unsupported", header.Alg)
		return nil, log.LogAndError(SOURCE_OAUTH2_SERVICE, s), false
	}

	if validationErr != nil {
		s := fmt.Sprintf("Validation failed, err %s", validationErr.Error())
		return nil, log.LogAndError(SOURCE_OAUTH2_SERVICE, s), false
	}

	// Get claims
	claims, err := o.GetClaimsFromGateway(accessToken)
	if err != nil {
		s := fmt.Sprintf("Failed to get claims, err %s", err.Error())
		return nil, log.LogAndError(SOURCE_OAUTH2_SERVICE, s), false
	}

	// Validate issuer (iss) and authorized party (azp)
	if claims.Issuer != o.config.Issuer && !o.config.IsDev {
		s := fmt.Sprintf("Invalid issuer %s", claims.Issuer)
		return nil, log.LogAndError(SOURCE_OAUTH2_SERVICE, s), false
	}

	if claims.AuthorizedParty != o.config.AuthorizedParty {
		s := fmt.Sprintf("Invalid authorizing client %s", claims.AuthorizedParty)
		return nil, log.LogAndError(SOURCE_OAUTH2_SERVICE, s), false
	}

	// Validate time
	now := time.Now().Unix()
	if claims.ExpirationUnixSeconds < int(now) {
		return claims, nil, true
	}

	return claims, nil, false
}


// Returns claims, error, expired, timed out
func (o *Oauth2Service) VerifyAccessToken(ctx context.Context, accessToken string) (*models.Claims, error, bool, bool) {
	if e := o.ErrNotReady(); e != nil {
		return nil, e, false, false	
	}

	var claims *models.Claims
	var err error
	var expired bool
	done := make(chan bool)
	go func() {
	  claims, err, expired = o.RunAccessTokenVerification(ctx, accessToken)	
		done <- true
	}()

	select {
	case <-done:
		return claims, err, expired, false
	case <-ctx.Done():
		if ctx.Err() != nil && ctx.Err() != context.DeadlineExceeded {
			return nil, ctx.Err(), false, false
		}
		return nil, ctx.Err(), false, true
	}
}

func (o *Oauth2Service) CheckAdmin(ctx context.Context, token *models.Token, getenv func(string) string) *models.AuthResult {
	if e := o.ErrNotReady(); e != nil {
		return &models.AuthResult{
			OK: false,
			Error: e,
			Status: http.StatusInternalServerError,
		}
	}

	if token == nil {
		return &models.AuthResult{
			OK: false,
			Error: errors.New("Nil token not allowed"),
			Status: http.StatusBadRequest,
		}
	}
	claims, err, needsRefreshed, timedOut := o.VerifyAccessToken(ctx, token.AccessToken)

	if timedOut {
		return &models.AuthResult{
			OK: false,
			Error: errors.New("Timed out"),
			Status: http.StatusRequestTimeout,
		}
	}

	if err != nil {
		return &models.AuthResult{
			OK:          false,
			Error:       err,
			Status:      http.StatusUnauthorized,
		}
	}

	if needsRefreshed {
		return &models.AuthResult{
			OK: true,
			Expired: true,
		}
	}

	if o.authServerGateway.IsUserInGroup(claims, "admin") {
		return &models.AuthResult{
			OK:          true,
			Status:      http.StatusOK,
			JWT:         token,
			Claims: claims,
		}
	}

	return &models.AuthResult{
		OK:          false,
		Error:       errors.New("Not authorized"),
		Status:      http.StatusUnauthorized,
	}
}

func (o *Oauth2Service) CheckUser(ctx context.Context, token *models.Token, getenv func(string) string) *models.AuthResult {
	if e := o.ErrNotReady(); e != nil {
		return &models.AuthResult{
			OK: false,
			Error: e,
			Status: http.StatusInternalServerError,
		}
	}

	claims, err, needsRefreshed, timedOut := o.VerifyAccessToken(ctx, token.AccessToken)

	if timedOut {
		return &models.AuthResult{
			OK: false,
			Error: errors.New("Timed out"),
			Status: http.StatusRequestTimeout,
		}
	}

	if err != nil {
		return &models.AuthResult{
			OK:          false,
			Error:       err,
			Status:      http.StatusUnauthorized,
		}
	}

	if needsRefreshed {
		return &models.AuthResult{
			OK: true,
			Expired: true,
		}
	}

	return &models.AuthResult{
		OK:          true,
		Status:      http.StatusOK,
		JWT:         token,
		Claims: claims,
	}
}

func (o *Oauth2Service) CheckSpecificUser(ctx context.Context, username string, token *models.Token, getenv func(string) string) *models.AuthResult {
	if e := o.ErrNotReady(); e != nil {
		return &models.AuthResult{
			OK: false,
			Error: e,
			Status: http.StatusInternalServerError,
		}
	}

	claims, err, needsRefreshed, timedOut := o.VerifyAccessToken(ctx, token.AccessToken)
	if timedOut {
		return &models.AuthResult{
			OK: false,
			Error: errors.New("Timed out"),
			Status: http.StatusRequestTimeout,
		}
	}

	if err != nil {
		return &models.AuthResult{
			OK:          false,
			Error:       err,
			Status:      http.StatusUnauthorized,
		}
	}

	if needsRefreshed {
		return &models.AuthResult{
			OK: true,
			Expired: true,
		}
	}

	if claims.Username == username {
		return &models.AuthResult{
			OK:          true,
			Status:      http.StatusOK,
			JWT:         token,
			Claims: claims,
		}
	}

	return &models.AuthResult{
		OK:          false,
		Error:       errors.New("Not authorized"),
		Status:      http.StatusUnauthorized,
	}
}

func (o *Oauth2Service) GetToken(ctx context.Context, code string, sessionId string, getenv func(string) string) *models.TokenExchangeResult {
	if e := o.ErrNotReady(); e != nil {
		return &models.TokenExchangeResult{
			OK: false,
			StatusMesssage: "Internal server error",
			Error: e,
			Status: http.StatusInternalServerError,
		}
	}
	defer func() {
		err := o.sessionStore.Delete(ctx, sessionId)
		if err != nil {
			log.Log(SOURCE_OAUTH2_SERVICE, fmt.Sprintf("Failed to delete sessionId %s", sessionId), log.ERROR)
		}
	}()

	_, found, err := o.sessionStore.Get(ctx, sessionId)
	if err != nil || !found {
		log.Log(SOURCE_OAUTH2_SERVICE, fmt.Sprintf("Session missing for code %s during oauth callback", code), log.WARNING)
		return &models.TokenExchangeResult{
			OK:     false,
			Status: http.StatusUnauthorized,
			StatusMesssage: "Unauthorized",
			Error:  err,
			JWT:    nil,
		}
	}

	token, err := o.authServerGateway.CodeForToken(ctx, getenv, code, sessionId)

	if err != nil {
		return &models.TokenExchangeResult{
			OK:     false,
			Status: http.StatusInternalServerError,
			StatusMesssage: "Internal server error",
			Error:  err,
			JWT:    nil,
		}
	}

	return &models.TokenExchangeResult{
		OK:     true,
		Status: http.StatusOK,
		Error:  nil,
		JWT:    token,
	}
}

func (o *Oauth2Service) Logout(ctx context.Context, token *models.Token, getenv func(string) string) *models.LogoutResult {
	if e := o.ErrNotReady(); e != nil {
		return &models.LogoutResult{
			OK: false,	
			Status: http.StatusInternalServerError,
			Error: e,
		}
	}

	url, err := o.authServerGateway.LogoutRedirectURL(token)

	if err != nil {
		return &models.LogoutResult{
			OK:          false,
			RedirectUrl: nil,
			Status:      http.StatusBadRequest,
			Error:       err,
		}
	}

	return &models.LogoutResult{
		OK:          true,
		RedirectUrl: url,
		Status:      http.StatusTemporaryRedirect,
		Error:       nil,
	}
}
