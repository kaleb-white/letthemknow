package middleware

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/kaleb-white/letthemknow/message-server/constants"
	gateways "github.com/kaleb-white/letthemknow/message-server/gateways/oauth2"
	"github.com/kaleb-white/letthemknow/message-server/log"
	"github.com/kaleb-white/letthemknow/message-server/models"
	services "github.com/kaleb-white/letthemknow/message-server/services/oauth2"
	"github.com/kaleb-white/letthemknow/message-server/utils"
	oauthhttp "github.com/kaleb-white/letthemknow/message-server/utils/oauth_http"
)

const SOURCE_AUTH_MIDDLEWARE string = "auth_middleware"

// Starts auth flow if no token
func RequiresToken(h http.Handler, gateway gateways.Oauth2) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request){
		requestTimeToken := oauthhttp.ReadToken(r, SOURCE_AUTH_MIDDLEWARE)
		if requestTimeToken == nil {
			err := oauthhttp.StartFlow(w, r, gateway, r.URL.String())
			if err != nil {
				utils.EncodeHttpError("Internal server error", http.StatusInternalServerError, w, r)
			}	
			return 
		}

		oauthhttp.WriteToken(w, requestTimeToken, SOURCE_AUTH_MIDDLEWARE)
		h.ServeHTTP(w, r)
	})
}

// Stamps auth result errors onto the request, if present. Returns true if provided auth result has error. 
func stampAuthErrorsIfNeeded(w http.ResponseWriter, r *http.Request, authResult *models.AuthResult) bool {
	if authResult.OK {
		return false
	}
	
	status := authResult.Status
	if status == 0 {
		status = http.StatusInternalServerError
	}

	err := authResult.Error
	if err == nil {
		err = errors.New("Unknown error")
	}
	utils.EncodeHttpError(err.Error(), status, w, r)

	// StatusUnauthorized is really the only expected status here
	if authResult.Status != http.StatusUnauthorized {
		log.Log(SOURCE_AUTH_MIDDLEWARE, fmt.Sprintf("Non-unauthorized error during auth, err %s", err.Error()), log.WARNING)
	}

	return true
}

// Refreshes token. 
// Returns true when request should not continue.
func refreshTokenIfNeeded(w http.ResponseWriter, r *http.Request, getenv func(string) string, gateway gateways.Oauth2, authResult *models.AuthResult, token *models.Token) bool {
	if !authResult.Expired {
		return false
	}
	
	newToken, err := gateway.RefreshTokenForToken(r.Context(), getenv, token)
	if err != nil {
		log.Log(SOURCE_AUTH_MIDDLEWARE, fmt.Sprintf("Error during token refresh, error %s", err.Error()))
		utils.EncodeHttpError("Unauthorized", http.StatusUnauthorized, w, r)
		return true
	}

	oauthhttp.WriteToken(w, newToken, SOURCE_AUTH_MIDDLEWARE)
	return true
}

// Redirects expired and unrefreshable tokens.
// Returns true when request should not continue.
func expiredRedirectIfNeeded(w http.ResponseWriter, r *http.Request, gateway gateways.Oauth2, authResult *models.AuthResult, token *models.Token) bool {
	// No issue or issue not expiration
	if authResult.OK || !authResult.Expired {
		return false
	}

	// Issued at + refresh time (no need to decode refresh token)
	if authResult.Claims.IssuedAtUnixSeconds + token.RefreshExpiresIn < int(time.Now().Unix()) {
		err := oauthhttp.StartFlow(w, r, gateway, "")
		if err != nil {
			log.Log(SOURCE_AUTH_MIDDLEWARE, fmt.Sprintf("Error during redirect with expired token, error %s", err.Error()), log.ERROR)
			utils.EncodeHttpError("Unauthorized", http.StatusUnauthorized, w, r)
		}
		return true
	}

	return false
}


func IsSluggedUser(h http.Handler, userIdSlug string, service services.Oauth2, gateway gateways.Oauth2, getenv func(string) string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Extract username		
		userId := r.PathValue(userIdSlug)
		if userId == "" {
			utils.EncodeHttpError("Bad request", http.StatusUnauthorized, w, r)	
			return
		}

		// Get token from context
		token := oauthhttp.ReadToken(r, SOURCE_AUTH_MIDDLEWARE)
		println("token.AccessToken")
		println(token.AccessToken)
		if token == nil {
			log.Log(SOURCE_AUTH_MIDDLEWARE, "Failed to read token from context during authentication, check routes", log.ERROR)
			utils.EncodeHttpError("Internal server error", http.StatusInternalServerError, w, r)
			return
		}

		// Check username against token
		authResult := service.CheckSpecificUser(r.Context(), userId, token, getenv)
		if (
			expiredRedirectIfNeeded(w, r, gateway, authResult, token) || 
			stampAuthErrorsIfNeeded(w, r, authResult) ||
			refreshTokenIfNeeded(w, r, getenv, gateway, authResult, token)) {
			return
		}

		// Check if users match
		if authResult.Claims.Username != userId {
			utils.EncodeHttpError("Unauthorized", http.StatusUnauthorized, w, r)
			return
		}
		
		// Attach username to context
		r = r.WithContext(context.WithValue(r.Context(), constants.REQUEST_CONTEXT_USERNAME_KEY, userId))

		// Continue
		h.ServeHTTP(w, r)
	})
}

func IsUser(h http.Handler, service services.Oauth2, gateway gateways.Oauth2, getenv func(string) string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Get token from context
		token := oauthhttp.ReadToken(r, SOURCE_AUTH_MIDDLEWARE)
		if token == nil {
			log.Log(SOURCE_AUTH_MIDDLEWARE, "Failed to read token from context during authentication, check routes", log.ERROR)
			utils.EncodeHttpError("Internal server error", http.StatusInternalServerError, w, r)
			return
		}

		// Check token 
		authResult := service.CheckUser(r.Context(), token, getenv)
		if (
			expiredRedirectIfNeeded(w, r, gateway, authResult, token) || 
			stampAuthErrorsIfNeeded(w, r, authResult) ||
			refreshTokenIfNeeded(w, r, getenv, gateway, authResult, token)) {
			return
		}
		
		// Continue
		h.ServeHTTP(w, r)
	})
}

func IsAdmin(h http.Handler, service services.Oauth2, gateway gateways.Oauth2, getenv func(string) string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Get token from context
		token := oauthhttp.ReadToken(r, SOURCE_AUTH_MIDDLEWARE)
		if token == nil {
			log.Log(SOURCE_AUTH_MIDDLEWARE, "Failed to read token from context during authentication, check routes", log.ERROR)
			utils.EncodeHttpError("Internal server error", http.StatusInternalServerError, w, r)
			return
		}

		// Check username against token
		authResult := service.CheckAdmin(r.Context(), token, getenv)
		if (
			expiredRedirectIfNeeded(w, r, gateway, authResult, token) || 
			stampAuthErrorsIfNeeded(w, r, authResult) ||
			refreshTokenIfNeeded(w, r, getenv, gateway, authResult, token)) {
			return
		}
		
		// Continue
		h.ServeHTTP(w, r)
	})
}
