package middleware

import (
	"fmt"
	"net/http"

	"github.com/kaleb-white/letthemknow/message-server/log"
)

const DEBUG_REQUEST_LOGGER = "request"

func DebugLogRequest(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		log.Log(DEBUG_REQUEST_LOGGER, fmt.Sprintf("Received request from %s for route %s", r.RemoteAddr, r.URL.Path), log.DEBUG)
		h.ServeHTTP(w, r)
	})
}
