package event

import (
	"errors"
	"fmt"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/site"
	"github.com/UrielJaloto/quiet-analytics/internal/domain/traffic"
)

var (
	ErrInvalidHit   = errors.New("invalid hit")
	ErrHostMismatch = errors.New("url host does not match domain")
)

type RawHit struct {
	Domain   string
	Name     string
	URL      string
	Referrer string
	Width    float64
}

type Hit struct {
	Domain   site.Domain
	Name     EventName
	Page     traffic.PageURL
	Referrer traffic.Referrer
	Device   traffic.Device
}

func NewHit(raw RawHit) (Hit, error) {
	domain, err := site.ParseDomain(raw.Domain)
	if err != nil {
		return Hit{}, invalidHit(err)
	}
	name, err := ParseEventName(raw.Name)
	if err != nil {
		return Hit{}, invalidHit(err)
	}
	page, err := traffic.ParsePageURL(raw.URL)
	if err != nil {
		return Hit{}, invalidHit(err)
	}
	if !domain.Covers(page.Host) {
		return Hit{}, invalidHit(ErrHostMismatch)
	}
	return Hit{
		Domain:   domain,
		Name:     name,
		Page:     page,
		Referrer: externalReferrer(domain, raw.Referrer),
		Device:   traffic.DeviceFromWidth(raw.Width),
	}, nil
}

func invalidHit(cause error) error {
	return fmt.Errorf("%w: %w", ErrInvalidHit, cause)
}

func externalReferrer(domain site.Domain, raw string) traffic.Referrer {
	referrer := traffic.ParseReferrer(raw)
	if domain.Covers(string(referrer)) {
		return ""
	}
	return referrer
}
