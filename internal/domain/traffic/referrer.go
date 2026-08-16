package traffic

import "net/url"

type Referrer string

func ParseReferrer(text string) Referrer {
	if text == "" || len(text) > MaximumURLBytes {
		return ""
	}
	parsed, err := url.Parse(text)
	if err != nil || !isWebURL(parsed) {
		return ""
	}
	return Referrer(normalizeHost(parsed.Hostname()))
}

func (r Referrer) Empty() bool {
	return r == ""
}
