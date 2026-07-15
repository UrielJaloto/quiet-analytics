package account

import (
	"errors"
	"unicode/utf8"
)

const (
	MinimumPasswordLength = 10
	MaximumPasswordLength = 128
)

var ErrPasswordLength = errors.New("password must have 10 to 128 characters")

type Password string

func ParsePassword(text string) (Password, error) {
	length := utf8.RuneCountInString(text)
	if length < MinimumPasswordLength || length > MaximumPasswordLength {
		return "", ErrPasswordLength
	}
	return Password(text), nil
}
