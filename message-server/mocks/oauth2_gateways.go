package mocks

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"net/url"
	"reflect"
	"strconv"
	"time"

	"github.com/kaleb-white/letthemknow/message-server/interfaces"
	"github.com/kaleb-white/letthemknow/message-server/models"
)

type Oauth2GatewayAlwaysAdmin struct {
	getenv     func(string) string
	codeStore  interfaces.KeyValueStore[models.OIDCSession]
	privateKey *rsa.PrivateKey
	publicKey  rsa.PublicKey
	ready bool
}

func (o *Oauth2GatewayAlwaysAdmin) Init(ctx context.Context, codeStore interfaces.KeyValueStore[models.OIDCSession], getenv func(string) string) error {
	o.codeStore = codeStore
	o.getenv = getenv
	pk, err := rsa.GenerateKey(rand.Reader, 1024)
	if err != nil {
		return err
	}
	o.privateKey = pk
	o.publicKey = pk.PublicKey

	o.ready = true

	return nil
}

func (o *Oauth2GatewayAlwaysAdmin) Ready() bool {
	return o.ready
}

func (o *Oauth2GatewayAlwaysAdmin) SetKeys(pk *rsa.PrivateKey) {
	o.privateKey = pk
	o.publicKey = pk.PublicKey
}

func (o *Oauth2GatewayAlwaysAdmin) GetJWKS(ctx context.Context) (*models.JWKS, error) {
	return MakeJWKS(o.publicKey.N, o.publicKey.E), nil	
}

func (o *Oauth2GatewayAlwaysAdmin) AuthRedirectURL(state string) (*url.URL, error) {
	return authRedirectURL(state, o.codeStore)
}

func toString(r reflect.Value) string {
	switch r.Kind() {
	case reflect.Int:
		return strconv.Itoa(int(r.Int()))
	case reflect.String:
		return r.String()
	default:
		return ""
	}
}

func (o *Oauth2GatewayAlwaysAdmin) LogoutRedirectURL(token *models.Token) (*url.URL, error) {
	values := url.Values{}
	t := reflect.ValueOf(token)
	for k, v := range t.Fields() {
		values[k.Name] = []string{toString(v)}
	}
	return url.Parse("http://localhost:1234/?" + values.Encode())
}

func MakeAccessToken(header string, body string, pk *rsa.PrivateKey) (string, error) {
	headerUrlEncoded := base64.RawURLEncoding.EncodeToString([]byte(header))
	bodyUrlEncoded := base64.RawURLEncoding.EncodeToString([]byte(body))

	message := headerUrlEncoded + "." + bodyUrlEncoded
	digest := sha256.Sum256([]byte(message))

	signature, err := rsa.SignPKCS1v15(rand.Reader, pk, crypto.SHA256, digest[:])
	if err != nil {
		return "", err
	}
	signatureUrlEncoded := base64.RawURLEncoding.EncodeToString(signature)

	return headerUrlEncoded + "." + bodyUrlEncoded + "." + signatureUrlEncoded, nil
}

func (o *Oauth2GatewayAlwaysAdmin) CodeForToken(ctx context.Context, getenv func(string) string, authCode string, sessionId string) (*models.Token, error) {
	err := o.codeStore.Delete(ctx, "sessionId")
	if err != nil {
		return nil, err
	}
	header := jwtHeader()
	body := jwtPayload(int(time.Now().Unix()), int(time.Now().Unix() + 300), "admin")
	token, err := MakeAccessToken(header, body, o.privateKey)
	if err != nil {
		return nil, err
	}

	return &models.Token{
		AccessToken:      token,
		ExpiresIn:        300,
		RefreshExpiresIn: 1800,
		RefreshToken:     "",
		TokenType:        "Bearer",
		Scope:            "email groups profile",
	}, nil
}

func (o *Oauth2GatewayAlwaysAdmin) RefreshTokenForToken(ctx context.Context, getenv func(string) string, token *models.Token) (*models.Token, error) {
	return nil, nil
}

func extractInt(claim any) (int, bool) {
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

func (o *Oauth2GatewayAlwaysAdmin) ExtractClaims(claims map[string]any) (*models.Claims, error) {
	exp, ok := extractInt(claims["exp"])
	if !ok {
		return nil, fmt.Errorf("Expiration not found or not int in claims, exp %d", exp)
	}

	issuer := o.getenv("KEYCLOAK_ISSUER")
	iss, ok := claims["iss"].(string)
	if ok {
		issuer = iss	
	}

	party := o.getenv("KC_CLIENT_POOL_ID")
	azp, ok := claims["azp"].(string)
	if ok {
		party = azp	
	}
	return &models.Claims{
		AuthorizedParty: party,
		Issuer:          issuer,
		Groups:          []string{"admin"},
		ExpirationUnixSeconds: exp,
	}, nil
}

func (o *Oauth2GatewayAlwaysAdmin) IsUserInGroup(claims *models.Claims, group string) bool {
	return true
}
