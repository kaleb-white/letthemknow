package oauthhttp

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"uuid"

	"github.com/kaleb-white/letthemknow/message-server/constants"
	gateways "github.com/kaleb-white/letthemknow/message-server/gateways/oauth2"
	"github.com/kaleb-white/letthemknow/message-server/log"
	"github.com/kaleb-white/letthemknow/message-server/models"
)

var setSeparator sync.Once
var flowFinishedRedirectUrlSeparator string = ""

// Generates a 36char separator (uuidv4), and places it between state and redirect url
func AttachRedirectToState(sessionId string, flowFinishedRedirectUrl string) string {
	setSeparator.Do(func (){
		flowFinishedRedirectUrlSeparator = uuid.NewV4().String()
	})

	if flowFinishedRedirectUrl != "" {
		return sessionId + flowFinishedRedirectUrlSeparator + flowFinishedRedirectUrl
	}
	return sessionId
}

// Returns state, redirect url
func DetachRedirectFromState(state string) (string, string) {
	setSeparator.Do(func (){
		flowFinishedRedirectUrlSeparator = uuid.NewV4().String()
	})

	stateAndRedirect := strings.Split(state, flowFinishedRedirectUrlSeparator)
	if len(stateAndRedirect) < 2 {
		return state, ""
	}
	return stateAndRedirect[0], stateAndRedirect[1]
}

func LogoutRedirect(w http.ResponseWriter, r *http.Request, gateway gateways.Oauth2, token *models.Token) error {
	redirectUrl, err := gateway.LogoutRedirectURL(token)
	if err != nil {
		return err
	}

	http.Redirect(w, r, redirectUrl.Path, http.StatusFound)
	return nil
}

// Starts flow, with r.URL.Path as redirect destination unless pathOverride is set.
func StartFlow(w http.ResponseWriter, r *http.Request, gateway gateways.Oauth2, pathOverride string) error {
	flowFinishedUrl := r.URL.Path
	if pathOverride != "" {
		flowFinishedUrl = pathOverride
	}
	redirectUrl, err := gateway.AuthRedirectURL(flowFinishedUrl)
	if err != nil {
		return err
	}

	http.Redirect(w, r, redirectUrl.Path, http.StatusFound)
	return nil
}

func EncodeTokenForCookie(t *models.Token) (string, error) {
	jsonCookie, err := json.Marshal(*t)
	if err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(jsonCookie), nil
}

func DecodeTokenFromCookie(t string) (*models.Token, error) {
	decoded, err := base64.RawURLEncoding.DecodeString(t)
	if err != nil {
		return nil, err
	}
	token := &models.Token{}
	err = json.Unmarshal(decoded, token)
	if err != nil {
		return nil, err
	}
	return token, nil
}

func readTokenFromCookie(r *http.Request, source string) *models.Token {
	cookie, err := r.Cookie(constants.REQUEST_CONTEXT_TOKEN_KEY)
	if err != nil {
		log.Log(source, fmt.Sprintf("Error while getting token, error %s", err.Error()), log.DEBUG)
		return nil
	}

	token, err := DecodeTokenFromCookie(cookie.Value)
	if err != nil {
		log.Log(source, fmt.Sprintf("Error while decoding token, error %s", err.Error()), log.DEBUG)
		return nil
	}

	return token
}

// Prefer bearer token over cookie.
// If bearer token and cookie: prefer bearer token access token.
// If not bearer token and cookie: pass token from cookie unchanged.
// If bearer token and not cookie: pass token with just acess token.
// Returns nil token on failure.
func ReadToken(r *http.Request, source string) *models.Token {
	// Check for accessToken in authorization header
	bearer := r.Header.Get("Authorization")
	_, accessToken, found := strings.Cut(bearer, "Bearer ")

	token := readTokenFromCookie(r, source)

	if found && token != nil {
		token.AccessToken = accessToken
		return token
	} else if !found && token != nil {
		return token
	} else if found && token == nil {
		return &models.Token{
			AccessToken: accessToken,
		}
	}
	return nil
}

func WriteToken(w http.ResponseWriter, t *models.Token, source string) {
	encodedToken, err := EncodeTokenForCookie(t)
	if err != nil {
		log.Log(source, fmt.Sprintf("Failed to encode token for cookie, err %s", err.Error()), log.ERROR)
		return
	}

	cookie := http.Cookie{
		Name:     constants.REQUEST_CONTEXT_TOKEN_KEY,
		Value:    encodedToken,
		Path:     "/",
		MaxAge:   3600,
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteStrictMode,
	}

	http.SetCookie(w, &cookie)
}
