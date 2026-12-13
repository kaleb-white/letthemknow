package requests

import (
	"net/http"
	"strconv"
	"time"
)

var client *http.Client = nil

func DefaultClient(getenv func(string) string) *http.Client {
	if client == nil {

		// Determine timeout
		defaultTimeoutSeconds := 100

		defaultTimeoutStr := getenv("HTTP_CLIENT_DEFAULT_TIMEOUT_SECONDS")

		if _, err := strconv.Atoi(defaultTimeoutStr); err != nil {
			defaultTimeoutSeconds, _ = strconv.Atoi(defaultTimeoutStr)
		}

		// Build client
		client = &http.Client{
			Transport:     http.DefaultTransport,
			CheckRedirect: nil,
			Jar:           nil,
			Timeout:       time.Duration(defaultTimeoutSeconds) * time.Second,
		}
	}

	return client
}
