package traffic

import (
	"net/url"
	"strings"
	"unicode/utf8"
)

const (
	MaximumPathBytes = 512
	rootPath         = "/"
)

type Pathname string

func NormalizePath(escaped string) Pathname {
	path := decodePath(escaped)
	if path == "" {
		return rootPath
	}
	if len(path) > 1 {
		path = strings.TrimSuffix(path, "/")
	}
	return Pathname(truncateBytes(path, MaximumPathBytes))
}

func decodePath(escaped string) string {
	decoded, err := url.PathUnescape(escaped)
	if err != nil || !utf8.ValidString(decoded) {
		return escaped
	}
	return decoded
}

func truncateBytes(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	cut := 0
	for index := range text {
		if index > limit {
			break
		}
		cut = index
	}
	return text[:cut]
}
