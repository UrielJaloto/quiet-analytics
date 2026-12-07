package visitor

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/netip"
	"time"
)

const (
	SaltSize   = 32
	hashLength = 32
	dayLayout  = "2006-01-02"
)

var ErrInvalidHash = errors.New("invalid visitor hash")

type Salt [SaltSize]byte

type Day struct {
	date time.Time
}

func NewDay(moment time.Time) Day {
	year, month, day := moment.UTC().Date()
	return Day{date: time.Date(year, month, day, 0, 0, 0, 0, time.UTC)}
}

func (d Day) Time() time.Time {
	return d.date
}

func (d Day) String() string {
	return d.date.Format(dayLayout)
}

func (d Day) Previous() Day {
	return Day{date: d.date.AddDate(0, 0, -1)}
}

type Hash string

func ParseHash(text string) (Hash, error) {
	if len(text) != hashLength {
		return "", ErrInvalidHash
	}
	for _, char := range text {
		if !isLowerHex(char) {
			return "", ErrInvalidHash
		}
	}
	return Hash(text), nil
}

func isLowerHex(char rune) bool {
	return char >= '0' && char <= '9' || char >= 'a' && char <= 'f'
}

type Identity struct {
	SiteID    string
	IP        netip.Addr
	UserAgent string
	At        time.Time
}

func (i Identity) Day() Day {
	return NewDay(i.At)
}

func (i Identity) Hash(salt Salt) Hash {
	address := i.IP.As16()
	digest := sha256.New()
	digest.Write(salt[:])
	digest.Write([]byte(i.SiteID))
	digest.Write(address[:])
	digest.Write([]byte(i.UserAgent))
	return Hash(hex.EncodeToString(digest.Sum(nil))[:hashLength])
}
