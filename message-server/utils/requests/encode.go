package requests

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/kaleb-white/letthemknow/message-server/log"
)

const SOURCE_REQUEST_ENCODER string = "request_encoder"

// Credit to: https://grafana.com/blog/how-i-write-http-services-in-go-after-13-years/

func Encode[T any](r *http.Request, v T) error {
	r.Header.Set("Content-Type", "application/json")

	jsonBytes, err := json.Marshal(v)
	if err != nil {
		s := fmt.Sprintf("Failed to marshal json: %s", err.Error())
		log.Log(SOURCE_REQUEST_ENCODER, s, log.DEBUG)
		return errors.New(s)
	}

	r.Body = io.NopCloser(bytes.NewReader(jsonBytes))

	return nil
}

func Decode[T any](r *http.Response) (t T, e error) {
	defer func() {
		if r := recover(); r != nil {
			e = fmt.Errorf("Body decode failed: %s", r)
		}
	}()

	var v T

	if r.Body == nil {
		s := fmt.Sprintf("No body in request for %s", r.Request.URL.RawPath)
		log.Log(SOURCE_REQUEST_ENCODER, s, log.DEBUG)
		return v, errors.New(s)
	}

	defer r.Body.Close()
	if err := json.NewDecoder(r.Body).Decode(&v); err != nil {
		s := fmt.Sprintf("Failed to decode json: %s", err.Error())
		log.Log(SOURCE_REQUEST_ENCODER, s, log.DEBUG)
		return v, errors.New(s)
	}
	return v, nil
}

func DecodeToMap(r *http.Response) (map[string]any, error) {
	a, err := Decode[any](r)
	if err != nil {
		return nil, err
	}

	return a.(map[string]any), nil
}
