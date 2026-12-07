package traffic

import "net/url"

func ParseReferrer(text string) string {
	if text == "" || len(text) > MaximumURLBytes {
		return ""
	}
	parsed, err := url.Parse(text)
	if err != nil || !isWebURL(parsed) {
		return ""
	}
	return normalizeHost(parsed.Hostname())
}
