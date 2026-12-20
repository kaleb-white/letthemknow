package oauthhttp

import (
	"net/http"
	"strings"
	"sync"
	"uuid"

	gateways "github.com/kaleb-white/letthemknow/message-server/gateways/oauth2"
	"github.com/kaleb-white/letthemknow/message-server/models"
)

var setSeparator sync.Once
var flowFinishedRedirectUrlSeparator string = ""

// Generates a 36char separator (uuidv4), and places it between state and redirect url
func AttachRedirectToState(sessionId string, flowFinishedRedirectUrl string) string {
	setSeparator.Do(func() {
		flowFinishedRedirectUrlSeparator = uuid.NewV4().String()
	})

	if flowFinishedRedirectUrl != "" {
		return sessionId + flowFinishedRedirectUrlSeparator + flowFinishedRedirectUrl
	}
	return sessionId
}

// Returns state, redirect url
func DetachRedirectFromState(state string) (string, string) {
	setSeparator.Do(func() {
		flowFinishedRedirectUrlSeparator = uuid.NewV4().String()
	})

	stateAndRedirect := strings.Split(state, flowFinishedRedirectUrlSeparator)
	if len(stateAndRedirect) < 2 {
		return state, ""
	}
	return stateAndRedirect[0], stateAndRedirect[1]
}

func LogoutRedirect(w http.ResponseWriter, r *http.Request, gateway gateways.Oauth2, token *models.Token) error {
	redirectUrl, err := gateway.LogoutRedirectURL(token)
	if err != nil {
		return err
	}

	http.Redirect(w, r, redirectUrl.String(), http.StatusFound)
	return nil
}

// Starts flow, with r.URL.Path as redirect destination unless pathOverride is set.
func StartFlow(w http.ResponseWriter, r *http.Request, gateway gateways.Oauth2, pathOverride string) error {
	flowFinishedUrl := r.URL.Path
	if pathOverride != "" {
		flowFinishedUrl = pathOverride
	}
	redirectUrl, err := gateway.AuthRedirectURL(flowFinishedUrl)
	if err != nil {
		return err
	}

	http.Redirect(w, r, redirectUrl.String(), http.StatusFound)
	return nil
}
