package mocks

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"math/big"
	"net/url"

	"github.com/kaleb-white/letthemknow/message-server/interfaces"
	"github.com/kaleb-white/letthemknow/message-server/models"
)

const OAUTH2_MOCKS_DEFAULT_KEY_ID string = "SHUJybV9H-M1tiZexsFrF0nfVmUOQyEwhW1lREbrcp4"
const OAUTH2_MOCKS_BASE_REALM string = "letthemknow"
const OAUTH2_MOCKS_BASE_CLIENT string = "letthemknow-client-pool"
const OAUTH2_MOCKS_BASE_URL string = "http://127.0.0.1:8080/realms/" + OAUTH2_MOCKS_BASE_REALM

func MakeJWKS(N *big.Int, E int) *models.JWKS {
	moduloBytes := N.Bytes()

	exponentBytes := make([]byte, 4)
	binary.LittleEndian.PutUint32(exponentBytes, uint32(E))

	return &models.JWKS{
		Keys: []models.JWK{
			{
				KeyID:                OAUTH2_MOCKS_DEFAULT_KEY_ID,
				RsaPublicKeyModulo:   base64.RawURLEncoding.EncodeToString(moduloBytes),
				RsaPublicKeyExponent: base64.RawURLEncoding.EncodeToString(exponentBytes),
				Algorithm:            "RS256",
				AlgorithmFamily:      "RSA",
				Use:                  "sig",
				X509CertChain:        []string{""},
				X509Thumbprint:       "",
			},
		},
	}
}

func authRedirectURL(state string, codeStore interfaces.KeyValueStore[models.OIDCSession]) (*url.URL, error) {
	codeStore.Set(context.Background(), state, models.OIDCSession{})		
	return url.Parse(OAUTH2_MOCKS_BASE_URL + "/?state=" + state)
} 

func jwtHeader() string {
	return `{"alg": "RS256", "typ": "JWT", "kid": "` + OAUTH2_MOCKS_DEFAULT_KEY_ID + `" }`
}

func jwtPayload(iat int, exp int, group string) string {
 	return fmt.Sprintf(`{
		"exp": %d,
		"iat": %d,
		"jti": "onrtro:cb481677-2df4-8da5-c5c9-8e73017b2c20",
		"iss": "http://127.0.0.1:8080/realms/letthemknow",
		"aud": "account",
		"sub": "ba078a83-8485-4fc0-b2f2-d4d7042e13d3",
		"typ": "Bearer",
		"azp": "letthemknow-client-pool",
		"sid": "IW62Ht2uKRBvO_rzDHSsMihP",
		"acr": "1",
		"realm_access": {
			"roles": [
				"default-roles-letthemknow",
				"offline_access",
				"uma_authorization"
			]
		},
		"resource_access": {
			"account": {
				"roles": [
					"manage-account",
					"manage-account-links",
					"view-profile"
				]
			}
		},
		"scope": "email groups profile",
		"email_verified": true,
		"name": "a b",
		"groups": [
			"/%s"
		],
		"preferred_username": "test",
		"given_name": "a",
		"family_name": "b",
		"email": "j.easde3@gmail.com"
	}`, iat, exp, group)
}

