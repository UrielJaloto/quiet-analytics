package event

import (
	"errors"
	"strings"
)

const (
	Pageview         EventName = "pageview"
	MaximumNameRunes           = 64
)

var ErrInvalidEventName = errors.New("invalid event name")

type EventName string

func ParseEventName(text string) (EventName, error) {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return Pageview, nil
	}
	if len(trimmed) > MaximumNameRunes || strings.IndexFunc(trimmed, isForbiddenNameChar) >= 0 {
		return "", ErrInvalidEventName
	}
	return EventName(trimmed), nil
}

func isForbiddenNameChar(char rune) bool {
	isLetter := char >= 'a' && char <= 'z' || char >= 'A' && char <= 'Z'
	isDigit := char >= '0' && char <= '9'
	return !isLetter && !isDigit && !strings.ContainsRune("_.: -", char)
}

func (n EventName) Pageview() bool {
	return n == Pageview
}
