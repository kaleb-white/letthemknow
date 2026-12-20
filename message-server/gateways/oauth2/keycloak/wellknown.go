package keycloak

import (
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/kaleb-white/letthemknow/message-server/utils"
)

type WellKnown struct {
	AuthorizationEndpoint string `json:"authorization_endpoint"`
	TokenEndpoint         string `json:"token_endpoint"`
	LogoutEndpoint        string `json:"end_session_endpoint"`
	JwksEndpoint          string `json:"jwks_uri"`

	AvailableGrantTypes     []string `json:"grant_types_supported"`
	AvailableResponseTypes  []string `json:"response_types_supported"`
	AvailableScopes         []string `json:"scopes_supported"`
	AvailableChallengeTypes []string `json:"token_endpoint_auth_signing_alg_values_supported"`

	AuthGrantType string
	ResponseType  string
	Scopes        string
	ChallengeType string
}

func (k *KeycloakGateway) stripKeycloakProxyPath(u string) string {
	trimmed := strings.TrimPrefix(u, k.getenv("KEYCLOAK_PROXY_PREFIX"))
	if !strings.HasPrefix(trimmed, "/") {
		trimmed = "/" + trimmed
	}
	return trimmed
}

func (k *KeycloakGateway) prependProtocol(u string) string {
	if !strings.HasPrefix(u, "http") {
		return utils.EnvAppropriateHttpProtocol(k.getenv) + u
	}
	return u
}

func buildFQDN(host string, path string) string {
	if strings.HasSuffix(host, "/") && strings.HasPrefix(path, "/") {
		return host + strings.TrimPrefix(path, "/")
	}
	return host + path
}

func (k *KeycloakGateway) rewriteForDirectASConnection(route string) (string, error) {
	u, err := url.Parse(route)
	if err != nil {
		return "", fmt.Errorf("Provided route invalid, err %s", err.Error())
	}

	direct_url := k.getenv("KEYCLOAK_DIRECT_URL")
	if direct_url == "" {
		return "", errors.New("KEYCLOAK_DIRECT_URL must be defined in env")
	}

	// Add protocol if needed
	direct_url = k.prependProtocol(direct_url)

	unprefixedPath := k.stripKeycloakProxyPath(u.EscapedPath())

	fqdn := buildFQDN(direct_url, unprefixedPath)

	newPath, err := url.Parse(fqdn)
	if err != nil{
			return "", fmt.Errorf("Building redirect path failed, err %s", err.Error())
	}

	return newPath.String(), nil
}

func (k *KeycloakGateway) rewriteForAPIRedirect(route string) (string, error) {
	u, err := url.Parse(route)
	if err != nil {
		return "", fmt.Errorf("Provided route invalid, err %s", err.Error())
	}

	direct_url := k.getenv("API_PROXY_URL")
	if direct_url == "" {
		return "", errors.New("API_PROXY_URL must be defined in env")
	}

	// Add protocol if needed
	direct_url = k.prependProtocol(direct_url)
	
	fqdn := buildFQDN(direct_url, u.EscapedPath())

	newPath, err := url.Parse(fqdn)
	if err != nil{
			return "", fmt.Errorf("Building redirect path failed, err %s", err.Error())
	}

	return newPath.String(), nil
}

func(k *KeycloakGateway) useProxyOrDirectUrls(w *WellKnown) (*WellKnown, error) {
	errors := []error{}
	
	jwksEndpoint, err := k.rewriteForDirectASConnection(w.JwksEndpoint)
	if err != nil {
		errors = append(errors, err)
	}
	w.JwksEndpoint = jwksEndpoint

	tokenEndpoint, err := k.rewriteForDirectASConnection(w.TokenEndpoint)
	if err != nil {
		errors = append(errors, err)
	}
	w.TokenEndpoint = tokenEndpoint

	if len(errors) == 0 {
		return w, nil
	} else {
		return nil, fmt.Errorf("Rewriting wellknowns failed, errs %s", utils.PrettyPrintErrors(errors))
	}
}
