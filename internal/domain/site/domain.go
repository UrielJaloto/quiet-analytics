package site

import (
	"errors"
	"strings"
)

const (
	maximumDomainBytes = 253
	maximumLabelBytes  = 63
	minimumLabels      = 2
	wwwPrefix          = "www."
)

var ErrInvalidDomain = errors.New("invalid domain")

type Domain string

func ParseDomain(text string) (Domain, error) {
	normalized := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(text)), wwwPrefix)
	if normalized == "" || len(normalized) > maximumDomainBytes {
		return "", ErrInvalidDomain
	}
	labels := strings.Split(normalized, ".")
	if len(labels) < minimumLabels {
		return "", ErrInvalidDomain
	}
	for _, label := range labels {
		if !isValidLabel(label) {
			return "", ErrInvalidDomain
		}
	}
	return Domain(normalized), nil
}

func isValidLabel(label string) bool {
	if label == "" || len(label) > maximumLabelBytes {
		return false
	}
	if strings.HasPrefix(label, "-") || strings.HasSuffix(label, "-") {
		return false
	}
	for _, char := range label {
		if !isLabelChar(char) {
			return false
		}
	}
	return true
}

func isLabelChar(char rune) bool {
	return char >= 'a' && char <= 'z' || char >= '0' && char <= '9' || char == '-'
}

func (d Domain) Covers(host string) bool {
	normalized := strings.TrimPrefix(strings.ToLower(host), wwwPrefix)
	return normalized == string(d) || strings.HasSuffix(normalized, "."+string(d))
}
