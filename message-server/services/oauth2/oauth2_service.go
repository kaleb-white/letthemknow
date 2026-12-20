package services

import (
	"context"

	gateways "github.com/kaleb-white/letthemknow/message-server/gateways/oauth2"
	"github.com/kaleb-white/letthemknow/message-server/interfaces"
	"github.com/kaleb-white/letthemknow/message-server/models"
)

type Oauth2 interface {
	interfaces.Readyable
	Init(ctx context.Context, sessionStore interfaces.KeyValueStore[models.OIDCSession], authServerGateway gateways.Oauth2, getenv func(string) string) error

	// Returns claims, error, expired, timed out
	VerifyAccessToken(ctx context.Context, accessToken string) (*models.Claims, error, bool, bool)

	CheckAdmin(ctx context.Context, token *models.Token, getenv func(string) string) *models.AuthResult
	CheckUser(ctx context.Context, token *models.Token, getenv func(string) string) *models.AuthResult
	CheckSpecificUser(ctx context.Context, userId string, token *models.Token, getenv func(string) string) *models.AuthResult

	GetToken(ctx context.Context, code string, sessionId string, getenv func(string) string) *models.TokenExchangeResult

	Logout(ctx context.Context, token *models.Token, getenv func(string) string) *models.LogoutResult
}
