package account

import (
	"errors"
	"net/mail"
	"strings"
)

const maximumEmailBytes = 254

var ErrInvalidEmail = errors.New("invalid email")

type Email string

func ParseEmail(text string) (Email, error) {
	normalized := strings.ToLower(strings.TrimSpace(text))
	if normalized == "" || len(normalized) > maximumEmailBytes {
		return "", ErrInvalidEmail
	}
	parsed, err := mail.ParseAddress(normalized)
	if err != nil || parsed.Address != normalized {
		return "", ErrInvalidEmail
	}
	return Email(normalized), nil
}

func (e Email) LocalPart() string {
	at := strings.LastIndex(string(e), "@")
	return string(e)[:at]
}
