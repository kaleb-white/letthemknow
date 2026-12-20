package oauthhttp

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"strings"

	"github.com/kaleb-white/letthemknow/message-server/log"
	"github.com/kaleb-white/letthemknow/message-server/models"
)

const ACCESS_TOKEN_COOKIE_NAME string = "access_token_cookie"
const ID_TOKEN_COOKIE_NAME string = "id_token_cookie"
const REFRESH_TOKEN_COOKIE_NAME string = "refresh_token_cookie"
const TOKEN_CONFIG_COOKIE_NAME string = "token_config_cookie"

type tokenConfig struct {
	ExpiresIn        int    `json:"expires_in"`
	RefreshExpiresIn int    `json:"refresh_expires_in"`
	TokenType        string `json:"token_type"`
	Scope            string `json:"scope"`
}

func urlDecode(s string) (string, error) {
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// Returns string token or "" on error
func decodeWarnIfMissing(c *http.Cookie, getCookieErr error, source string) string {
	if getCookieErr != nil || c == nil {
		return ""
	} 

	token, err := urlDecode(c.Value)
	if err != nil {
		log.Log(source, fmt.Sprintf("Failed to decode token from cookie, err %s", err.Error()), log.WARNING)
		return ""
	}

	return token
}

func attachTcValuesToToken(tcString string, t *models.Token, source string){
	if tcString == "" {
		return
	}
	
	tcStringDecoded, err := base64.RawURLEncoding.DecodeString(tcString)
	if err != nil {
		log.Log(source, fmt.Sprintf("Failed url to decode token config from cookie, err %s", err.Error()), log.WARNING)
		return
	}

	tcStruct := &tokenConfig{}
	err = json.Unmarshal(tcStringDecoded, tcStruct)
	if err != nil {
		log.Log(source, fmt.Sprintf("Failed to decode token config from cookie, err %s", err.Error()), log.WARNING)
	} else {
		t.ExpiresIn = tcStruct.ExpiresIn
		t.RefreshExpiresIn = tcStruct.RefreshExpiresIn
		t.Scope = tcStruct.Scope
		t.TokenType = tcStruct.TokenType
	}
}

// Returns nil if no access token was found or couldn't decode it
func readTokenFromRequest(r *http.Request, source string) *models.Token {
	t := &models.Token{}

	atCookie, err := r.Cookie(ACCESS_TOKEN_COOKIE_NAME)
	t.AccessToken = decodeWarnIfMissing(atCookie, err, source)

	rt, err := r.Cookie(REFRESH_TOKEN_COOKIE_NAME)
	t.RefreshToken = decodeWarnIfMissing(rt, err, source)

	it, err := r.Cookie(ID_TOKEN_COOKIE_NAME)
	t.IdToken = decodeWarnIfMissing(it, err, source)

	tcCookie, _ := r.Cookie(TOKEN_CONFIG_COOKIE_NAME)
	if tcCookie != nil {
		attachTcValuesToToken(tcCookie.Value, t, source)
	}
	
	return t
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

	token := readTokenFromRequest(r, source)

	if found {
		token.AccessToken = accessToken
	} 	

	if reflect.ValueOf(*token).IsZero() {
		return nil
	}

	return token
}

// Internally, since full token exceeds 4KiB max accepted browser cookie length, the token is split into separate cookies. If there's an error with decoding any of those parts, or any is missing, nil is returned.
func ReadTokenFromResponse(w http.ResponseWriter, source string) *models.Token {
	t := &models.Token{}

	// All cookies are appended on the same header, see https://cs.opensource.google/go/go/+/refs/tags/go1.27.5:src/net/textproto/header.go;l=13
	setCookieStrings := w.Header().Values("Set-Cookie")
	if len(setCookieStrings) == 0 {
		return t
	}

	var cookies []*http.Cookie
	for _, s := range setCookieStrings {
		c, err := http.ParseSetCookie(s)
		if err == nil && c != nil {
			cookies = append(cookies, c)
		}
	}
	
	for _, c := range cookies {
		switch c.Name {
		case ACCESS_TOKEN_COOKIE_NAME:
			t.AccessToken = decodeWarnIfMissing(c, nil, source)
		case ID_TOKEN_COOKIE_NAME:
			t.IdToken = decodeWarnIfMissing(c, nil, source)
		case REFRESH_TOKEN_COOKIE_NAME:
			t.RefreshToken = decodeWarnIfMissing(c, nil, source)
		case TOKEN_CONFIG_COOKIE_NAME:
			attachTcValuesToToken(c.Value, t, source)
		}
	}

	if reflect.ValueOf(*t).IsZero() {
		return nil
	}

	return t
}

func urlEncode(s string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(s))
}

func makeCookie(name string, value string, maxAge int) *http.Cookie {
	// This is safe. See https://cs.opensource.google/go/go/+/refs/tags/go1.27.5:src/net/http/cookie.go;l=250 - if cookie is nil, it won't be set.
	if value == "" {
		return nil
	}

	return &http.Cookie{
		Name:     name,
		Value:    value,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteStrictMode,
	}
}

// Will not return nil, but, if there's no cookie to set (token string on Token struct is zero-valued), will return nil at the key for that token
func generateCookies(t *models.Token, source string) map[string]*http.Cookie {
	tc := &tokenConfig{
		ExpiresIn: t.ExpiresIn,	
		RefreshExpiresIn: t.RefreshExpiresIn,
		TokenType: t.TokenType,
		Scope: t.Scope,
	}

	tcString, err := json.Marshal(*tc)
	if err != nil {
		log.Log(source, fmt.Sprintf("Failed to marshal token config, err %s", err.Error()), log.WARNING)
		return map[string]*http.Cookie{}
	}

	tcEncoded := urlEncode(string(tcString))
	idTokenEncoded := urlEncode(t.IdToken)
	refreshTokenEncoded := urlEncode(t.RefreshToken)
	accessTokenEncoded := urlEncode(t.AccessToken)

	tcCookie := makeCookie(TOKEN_CONFIG_COOKIE_NAME, tcEncoded, t.ExpiresIn)
	idCookie := makeCookie(ID_TOKEN_COOKIE_NAME, idTokenEncoded, t.ExpiresIn)
	refreshCookie := makeCookie(REFRESH_TOKEN_COOKIE_NAME, refreshTokenEncoded, t.RefreshExpiresIn)
	accessCookie := makeCookie(ACCESS_TOKEN_COOKIE_NAME, accessTokenEncoded, t.ExpiresIn)

	return map[string]*http.Cookie{
		TOKEN_CONFIG_COOKIE_NAME: tcCookie,
		ID_TOKEN_COOKIE_NAME: idCookie,
		REFRESH_TOKEN_COOKIE_NAME: refreshCookie,
		ACCESS_TOKEN_COOKIE_NAME: accessCookie,	
	}
}

func WriteToken(w http.ResponseWriter, t *models.Token, source string) {
	cookieMap := generateCookies(t, source)

	http.SetCookie(w, cookieMap[TOKEN_CONFIG_COOKIE_NAME])
	http.SetCookie(w, cookieMap[ID_TOKEN_COOKIE_NAME])
	http.SetCookie(w, cookieMap[REFRESH_TOKEN_COOKIE_NAME])
	http.SetCookie(w, cookieMap[ACCESS_TOKEN_COOKIE_NAME])
}

func WriteTokenOnRequest(r *http.Request, t *models.Token, source string) {
	cookieMap := generateCookies(t, source)

	tc := cookieMap[TOKEN_CONFIG_COOKIE_NAME]
	it := cookieMap[ID_TOKEN_COOKIE_NAME]
	rt := cookieMap[REFRESH_TOKEN_COOKIE_NAME]
	at := cookieMap[ACCESS_TOKEN_COOKIE_NAME]

	if r.Header == nil {
		r.Header = http.Header{}
	}
	
	if tc != nil {
		r.AddCookie(tc)
	}
	if it != nil {
		r.AddCookie(it)
	}
	if rt != nil {
		r.AddCookie(rt)
	}
	if at != nil {
		r.AddCookie(at)
	}
}
