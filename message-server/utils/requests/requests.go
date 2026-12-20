package requests

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"time"

	"github.com/kaleb-white/letthemknow/message-server/log"
)

const SOURCE_REQUESTS string = "requests"

func Retry429Or503(status int) bool {
	return status == 429 || status == 503
}

func Retry429(status int) bool {
	return status == 429
}

func logErrResponse(resp *http.Response) {
	if resp == nil {
		return
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		log.Log(SOURCE_REQUESTS, fmt.Sprintf("Failed to decode body while logging errd request, err %s", err.Error()), log.DEBUG)
		return
	}
	
	j := map[string]any{}
	err = json.Unmarshal(body, &j)
	if err != nil {
		log.Log(SOURCE_REQUESTS, fmt.Sprintf("Failed to unmarshal body while logging errd request, err %s", err.Error()), log.DEBUG)
		return
	}

	log.LogJson(SOURCE_REQUESTS, j, log.DEBUG)
	resp.Body.Close()
}

func MakeRequestWithBackoffRetry(client *http.Client, req *http.Request, maxRetries int, backoffMs int, isRetryable func(int) bool) (*http.Response, error) {
	var lastError Error
	var lastResp *http.Response

	for attempt := 0; attempt < int(maxRetries); attempt++ {
		resp, err := client.Do(req)

		// Return early on unretriable errors
		if err != nil {
			if netErr, ok := err.(net.Error); !ok || !netErr.Timeout() {
				logErrResponse(resp)
				return nil, NewError(fmt.Sprintf("error %s during request for %s", err.Error(), req.URL.String()), 0)
			}
		}

		if resp != nil && resp.StatusCode > 400 && !isRetryable(resp.StatusCode) {
			logErrResponse(resp)
			return resp, NewError(fmt.Sprintf("error during request for %s", req.URL.String()), resp.StatusCode)
		}

		// Return on success
		if resp != nil && resp.StatusCode < 400 {
			return resp, nil
		}

		// Retry
		if resp != nil {
			lastResp = resp
			lastError = NewError("", resp.StatusCode)
		} else {
			lastError = NewError(err.Error(), 0)
		}
		sleepDuration := time.Duration(backoffMs*(attempt+1)) * time.Microsecond
		time.Sleep(sleepDuration)
	}
	
	logErrResponse(lastResp)
	return nil, lastError
}
