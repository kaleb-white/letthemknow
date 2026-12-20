package mocks

import "slices"

// Used by oauth gateway and service: KEYCLOAK_HOST, KEYCLOAK_PORT, KC_CLIENT_POOL_ID, KC_CLIENT_POOL_SECRET, KC_REALM, KEYCLOAK_SCOPES, KEYCLOAK_AUTH_GRANT_TYPE, KEYCLOAK_RESPONSE_TYPE, KEYCLOAK_CHALLENGE_TYPE, KEYCLOAK_TOKEN_CALLBACK_URL, KEYCLOAK_LOGOUT_URL, KEYCLOAK_ISSUER
func OauthEnvBuilder(remap map[string]string, exclude []string) func(string) string {
	return func(k string) string {
		if v := remap[k]; v != "" {
			return v
		}
		if slices.Contains(exclude, k) {
			return ""
		}
		switch k {
			case "KEYCLOAK_HOST": 
				return "localhost"
			case "KEYCLOAK_PORT":
				return "8080"
			case "KEYCLOAK_PROXY_PREFIX":
				return "/as/"
			case "KEYCLOAK_DIRECT_URL":
				return "localhost:8080"
			case "KEYCLOAK_PROXY_URL":
				return "localhost:2000/as/"
			case "KC_CLIENT_POOL_ID":
				return "letthemknow-client-pool"
			case "CLIENT_POOL_ID":
				return "letthemknow-client-pool"
			case "KC_CLIENT_POOL_SECRET":
				return "asdlkfajsdkflsadlfj"
			case "KC_REALM":
				return "letthemknow"
			case "KEYCLOAK_SCOPES":
				return "openid,email,phone,roles"
			case "KEYCLOAK_AUTH_GRANT_TYPE":
				return "authorization_code"
			case "KEYCLOAK_RESPONSE_TYPE":
				return "code"
			case "KEYCLOAK_CHALLENGE_TYPE":
				return "HS256"
			case "KEYCLOAK_TOKEN_CALLBACK_URL":
				return "http://localhost:2000/api/auth/callback"
			case "KEYCLOAK_LOGOUT_URL":
				return "http://localhost:2000/api/auth/logout"
			case "ISSUER":
				return "http://127.0.0.1:8080/realms/letthemknow"
			case "API_PROXY_URL":
				return "http://127.0.0.1:2000"
			case "ENV":
				return "dev"
			default:
				return ""
		}
	}	
}
