package mocks

import (
	"context"

	gateways "github.com/kaleb-white/letthemknow/message-server/gateways/oauth2"
	"github.com/kaleb-white/letthemknow/message-server/interfaces"
	"github.com/kaleb-white/letthemknow/message-server/models"
)

type Oauth2ServiceMock struct{
	userId string
	tokenExpirationTime int
	isOkay bool
	isExpired bool
}

func (s *Oauth2ServiceMock) Init(ctx context.Context, sessionStore interfaces.KeyValueStore[models.OIDCSession], authServerGateway gateways.Oauth2, getenv func(string) string) error {
	return nil
}

func (s *Oauth2ServiceMock) Ready() bool {
	return true
}

func (s *Oauth2ServiceMock) VerifyAccessToken(ctx context.Context, accessToken string) (*models.Claims, error, bool, bool) {
	return nil, nil, false, false
}

func (s *Oauth2ServiceMock) CheckAdmin(ctx context.Context, token *models.Token, getenv func(string) string) *models.AuthResult {
	return nil
}

func (s *Oauth2ServiceMock) CheckUser(ctx context.Context, token *models.Token, getenv func(string) string) *models.AuthResult {
	return nil
}

func (s *Oauth2ServiceMock) SetSpecificUser(userId string) {
	s.userId = userId
}

func (s *Oauth2ServiceMock) SetTokenExpirationTime(time int) {
	s.tokenExpirationTime = time
}

func (s *Oauth2ServiceMock) SetIsOkay(isOkay bool) {
	s.isOkay = isOkay
}

func (s *Oauth2ServiceMock) SetIsExpired(isExpired bool) {
	s.isExpired = isExpired
}

func (s *Oauth2ServiceMock) CheckSpecificUser(ctx context.Context, userId string, token *models.Token, getenv func(string) string) *models.AuthResult {
	r := &models.AuthResult{
		OK: s.isOkay,
		Expired: s.isExpired,
		Claims: &models.Claims{
			Username: s.userId,
			ExpirationUnixSeconds: s.tokenExpirationTime,
		},
	}

	return r
}

func (s *Oauth2ServiceMock) GetToken(ctx context.Context, code string, sessionId string, getenv func(string) string) *models.TokenExchangeResult {
	return &models.TokenExchangeResult{
		OK: true,
		JWT: &models.Token{},
	}
}

func (s *Oauth2ServiceMock) Logout(ctx context.Context, token *models.Token, getenv func(string) string) *models.LogoutResult {
	return nil
}
