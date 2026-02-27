package battle

import (
	"errors"
	"net/http"
)

type DomainError struct {
	Code    int
	Message string
}

func (e DomainError) Error() string {
	return e.Message
}

func NewError(code int, message string) error {
	return DomainError{Code: code, Message: message}
}

func AsDomainError(err error) (DomainError, bool) {
	var de DomainError
	if errors.As(err, &de) {
		return de, true
	}
	return DomainError{Code: http.StatusInternalServerError, Message: "internal server error"}, false
}
