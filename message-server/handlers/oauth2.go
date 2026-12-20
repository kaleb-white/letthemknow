package handlers

import (
	"fmt"
	"net/http"

	"github.com/kaleb-white/letthemknow/message-server/constants"
	gateways "github.com/kaleb-white/letthemknow/message-server/gateways/oauth2"
	"github.com/kaleb-white/letthemknow/message-server/log"
	services "github.com/kaleb-white/letthemknow/message-server/services/oauth2"
	"github.com/kaleb-white/letthemknow/message-server/utils"
	oauthhttp "github.com/kaleb-white/letthemknow/message-server/utils/oauth_http"
)

const SOURCE_AUTH_HANDLER string = "auth_handler"

// Logs error and returns message, status
func logAuthResponseError(err string) (string, int) {
	severity := log.WARNING
	status := 0
	message := ""
	logMessage := ""
	switch err {
	case "invalid_request":
		logMessage = "Auth server returned invalid request"
		severity = log.ERROR
		message = "Internal server error"
		status = http.StatusInternalServerError

	case "unauthorized_client":
		logMessage = "Client unauthorized for auth code flow"
		severity = log.ERROR
		message = "Internal server error"
		status = http.StatusInternalServerError
		
	case "access_denied":
		logMessage = "Authorization server reported access denied"
		severity = log.WARNING
		message = "Unauthorized"
		status = http.StatusUnauthorized

	case "unsupported_response_type":
		logMessage = "Authorization doesn't support auth code flow"
		severity = log.ERROR
		message = "Internal server error"
		status = http.StatusUnauthorized

	case "invalid_scope":
		logMessage = "Authorization server reported bad scope request"
		severity = log.ERROR
		message = "Unauthorized"
		status = http.StatusUnauthorized

	case "server_error":
		logMessage = "Authorization server encountered error"
		severity = log.ERROR
		message = "Bad gateway"
		status = http.StatusBadGateway

	case "temporarily_unavailable":
		logMessage = "Authorization server experiencing overloading"
		severity = log.ERROR
		message = "Bad gateway"
		status = http.StatusBadGateway
	}	

	log.Log(SOURCE_AUTH_HANDLER, logMessage, severity)
	return message, status
}

// https://www.rfc-editor.org/info/rfc6749/#section-4.1.2
func HandleCallback(service services.Oauth2, getenv func(string) string) http.Handler {
	return http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			// Check query params
			err := r.URL.Query().Get("error")	
			if err != "" {
				message, status := logAuthResponseError(err)
				utils.EncodeHttpError(message, status, w, r)
				return
			}

			code := r.URL.Query().Get("code")			
			if code == "" {
				log.Log(SOURCE_AUTH_HANDLER, "Token exchange request without code or err", log.WARNING)
				utils.EncodeHttpError("Unauthorized", http.StatusUnauthorized, w, r)
			}

			state := r.URL.Query().Get("state")
			if state == "" {
				utils.EncodeHttpError("Unauthorized", http.StatusUnauthorized, w, r)
				return
			}

			// Pull out sessionId and exchange token
			_, redirectUrl := oauthhttp.DetachRedirectFromState(state)
			if redirectUrl == "" {
				redirectUrl = constants.ROUTE_USER_LANDING
			}
			
			exchangeResult := service.GetToken(r.Context(), code, state, getenv)

			if exchangeResult == nil {
				s := "No result returned while exchanging code for token"
				log.Log(SOURCE_AUTH_HANDLER, s, log.WARNING)
				utils.EncodeHttpError(s, http.StatusInternalServerError, w, r)
				return
			}
			
			if !exchangeResult.OK && exchangeResult.Error != nil {
				log.Log(SOURCE_AUTH_HANDLER, fmt.Sprintf("Error while exchanging code for token, err %s", exchangeResult.Error.Error()), log.WARNING)
				utils.EncodeHttpError(exchangeResult.Error.Error(), exchangeResult.Status, w, r)
				return
			}

			if !exchangeResult.OK && exchangeResult.Error == nil {
				utils.EncodeHttpError(exchangeResult.StatusMesssage, exchangeResult.Status, w, r)
				return
			}

			if exchangeResult.JWT == nil {
				log.Log(SOURCE_AUTH_HANDLER, "Token exchange reported no error but JWT missing", log.ERROR)
				utils.EncodeHttpError("Internal server error", http.StatusInternalServerError, w, r)
				return 
			}

			oauthhttp.WriteToken(w, exchangeResult.JWT, SOURCE_AUTH_HANDLER)
			http.Redirect(w, r, redirectUrl, http.StatusFound)
		},
	)
}

func HandleLogout(getenv func(string) string, gateway gateways.Oauth2) http.Handler {
	return http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			token := oauthhttp.ReadToken(r, SOURCE_AUTH_HANDLER)
			if token == nil {
				utils.EncodeHttpError("Unauthorized", http.StatusUnauthorized, w, r)
				return
			}

			err := oauthhttp.LogoutRedirect(w, r, gateway, token)
			if err != nil {
				log.Log(SOURCE_AUTH_HANDLER, fmt.Sprintf("Logout redirect failed, error %s", err.Error()), log.ERROR)
				utils.EncodeHttpError("Internal server error", http.StatusBadRequest, w, r)
			}
		},
	)
}

func HandleLogin(gateway gateways.Oauth2) http.Handler {
	return http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			err := oauthhttp.StartFlow(w, r, gateway, constants.ROUTE_USER_LANDING)
			if err != nil {
				log.Log(SOURCE_AUTH_HANDLER, fmt.Sprintf("Flow start failed, error %s", err.Error()), log.ERROR) 
				utils.EncodeHttpError("Internal server error", http.StatusInternalServerError, w, r)
			}
		},
	)
}

func HandleRefresh(gateway gateways.Oauth2, getenv func(string) string) http.Handler {
	return http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			token := oauthhttp.ReadToken(r, SOURCE_AUTH_HANDLER)
			if token == nil {
				utils.EncodeHttpError("Unauthorized", http.StatusUnauthorized, w, r)
				return
			}

			token, err := gateway.RefreshTokenForToken(r.Context(), getenv, token)
			if err != nil {
				log.Log(SOURCE_AUTH_HANDLER, fmt.Sprintf("Error getting refresh token, error %s", err.Error()), log.ERROR)
				utils.EncodeHttpError("Unauthorized", http.StatusUnauthorized, w, r)
				return
			}
			
			oauthhttp.WriteToken(w, token, SOURCE_AUTH_HANDLER)
		},
	)
}
