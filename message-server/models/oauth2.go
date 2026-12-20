package models

import (
	"net/url"
)

type OIDCSession struct {
	Nonce    string
	Verifier string
}

type Token struct {
	AccessToken      string `json:"access_token"`
	ExpiresIn        int    `json:"expires_in"`
	RefreshExpiresIn int    `json:"refresh_expires_in"`
	RefreshToken     string `json:"refresh_token"`
	TokenType        string `json:"token_type"`
	IdToken          string `json:"id_token"`
	Scope            string `json:"scope"`
}

// The AS gateway implementer is responsible for the mapping between AS-specific 'private' claims and this struct.
type Claims struct {
	ExpirationUnixSeconds int
	IssuedAtUnixSeconds   int
	JWTID                 string
	Issuer                string
	Audience              string
	Subject               string
	AuthorizedParty       string
	SessionId             string
	Username              string
	Email                 string
	Groups                []string
	FirstName             string
	LastName              string
}

type JWK struct {
	Algorithm            string   `json:"alg"`
	AlgorithmFamily      string   `json:"kty"`
	Use                  string   `json:"use"`
	X509CertChain        []string `json:"x5c"`
	RsaPublicKeyModulo   string   `json:"n"`
	RsaPublicKeyExponent string   `json:"e"`
	KeyID                string   `json:"kid"`
	X509Thumbprint       string   `json:"x5t"`
}

type JWKS struct {
	Keys []JWK `json:"keys"`
}

type AuthResult struct {
	OK          	 	bool
	Expired				 	bool
	RedirectUrl 		*url.URL
	Error       		error
	Status      		int
	Claims 					*Claims
	JWT         		*Token
}

type TokenExchangeResult struct {
	OK     bool
	Status int
	StatusMesssage string
	Error  error
	JWT    *Token
}

type LogoutResult struct {
	OK          bool
	RedirectUrl *url.URL
	Status      int
	Error       error
}
