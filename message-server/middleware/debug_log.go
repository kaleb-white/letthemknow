package middleware

import (
	"fmt"
	"net/http"

	"github.com/kaleb-white/letthemknow/message-server/log"
)

const DEBUG_REQUEST_LOGGER = "request"

func CookiePrinter(r *http.Request) {
	cookies := r.Cookies()
	for _, c := range cookies {
		log.LogStruct(DEBUG_REQUEST_LOGGER, *c, log.DEBUG)
	}
}

func DebugLogRequest(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		log.Log(DEBUG_REQUEST_LOGGER, fmt.Sprintf("Received request from %s for route %s", r.RemoteAddr, r.URL.String()), log.DEBUG)
		CookiePrinter(r)
		h.ServeHTTP(w, r)
	})
}
