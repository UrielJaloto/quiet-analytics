package traffic

import (
	"net/url"
	"strings"
)

const MaximumUTMRunes = 100

type UTM struct {
	Source   string
	Medium   string
	Campaign string
}

func ParseUTM(values url.Values) UTM {
	return UTM{
		Source:   utmValue(values, "utm_source"),
		Medium:   utmValue(values, "utm_medium"),
		Campaign: utmValue(values, "utm_campaign"),
	}
}

func utmValue(values url.Values, key string) string {
	runes := []rune(strings.TrimSpace(values.Get(key)))
	return string(runes[:min(len(runes), MaximumUTMRunes)])
}
