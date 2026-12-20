package utils

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

func ParseCommaSeparatedList(getenv func(string) string, key string) ([]string, error) {
	listString := getenv(key)
	if listString == "" {
		return []string{}, fmt.Errorf("Could not find %s in env", key)
	}
	return strings.Split(listString, ","), nil
}

// Base is an optional string. Returns an error if value isn't found, caller can decide to respect the error or ignore it.
func ParseEnvString(getenv func(string) string, key string, base string) (string, error) {
	value := getenv(key)
	if value == "" {
		return base, errors.New("Not found")
	}
	return value, nil
}

// Base is an optional string. Returns an error if value isn't found, caller can decide to respect the error or ignore it, and a second error if the string can't be parsed to an int.
func ParseEnvInt(getenv func(string) string, key string, base string) (int, error, error) {
	var notFoundErr error = nil
	value := getenv(key)
	if value == "" {
		value = base
		notFoundErr = errors.New("Not found")
	}
	intValue, parseErr := strconv.Atoi(value)
	return intValue, notFoundErr, parseErr
}

func IsDev(getenv func(string) string) bool {
	if getenv("ENV") == "dev" {
		return true
	}
	return false
}

func EnvAppropriateHttpProtocol(getenv func(string) string) string {
	if IsDev(getenv) {
		return "http://"
	}
	return "https://"
}
