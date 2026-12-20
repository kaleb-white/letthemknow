package gateways

import (
	"context"
	"net/url"

	"github.com/kaleb-white/letthemknow/message-server/interfaces"
	"github.com/kaleb-white/letthemknow/message-server/models"
)

type Oauth2 interface {
	interfaces.Readyable
	Init(ctx context.Context, codeStore interfaces.KeyValueStore[models.OIDCSession], getenv func(string) string) error

	GetJWKS(ctx context.Context, forceRefresh bool) (*models.JWKS, error)

	AuthRedirectURL(flowFinishedRedirectUrl string) (*url.URL, error)
	LogoutRedirectURL(token *models.Token) (*url.URL, error)

	CodeForToken(ctx context.Context, getenv func(string) string, authCode string, sessionId string) (*models.Token, error)
	RefreshTokenForToken(ctx context.Context, getenv func(string) string, token *models.Token) (*models.Token, error)

	ExtractClaims(claims map[string]any) (*models.Claims, error)
	IsUserInGroup(claims *models.Claims, group string) bool
}
