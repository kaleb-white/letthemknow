package requests

import "fmt"

type Error struct {
	status int
	err    string
}

func (e Error) Error() string {
	var errString string
	if e.err == "" {
		errString = fmt.Sprintf("Error during http request: %d", e.status)
	} else {
		errString = e.err
	}
	return errString
}

func (e Error) Status() int {
	return e.status
}

func NewError(err string, status int) Error {
	return Error{
		status: status,
		err:    err,
	}
}
