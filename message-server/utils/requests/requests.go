package requests

import (
	"net"
	"net/http"
	"time"
)

func Retry429Or503(status int) bool {
	return status == 429 || status == 503
}

func Retry429(status int) bool {
	return status == 429
}

func MakeRequestWithBackoffRetry(client *http.Client, req *http.Request, maxRetries int, backoffMs int, isRetryable func(int) bool) (*http.Response, error) {
	var lastError Error

	for attempt := 0; attempt < int(maxRetries); attempt++ {
		resp, err := client.Do(req)

		// Return early on unretriable errors
		if err != nil {
			if netErr, ok := err.(net.Error); !ok || !netErr.Timeout() {
				return nil, NewError(err.Error(), 0)
			}
		}

		if resp != nil && resp.StatusCode > 400 && !isRetryable(resp.StatusCode) {
			return resp, NewError("", resp.StatusCode)
		}

		// Return on success
		if resp != nil && resp.StatusCode < 400 {
			return resp, nil
		}

		// Retry
		if resp != nil {
			resp.Body.Close()
			lastError = NewError("", resp.StatusCode)
		} else {
			lastError = NewError(err.Error(), 0)
		}
		sleepDuration := time.Duration(backoffMs*(attempt+1)) * time.Microsecond
		time.Sleep(sleepDuration)
	}

	return nil, lastError
}
