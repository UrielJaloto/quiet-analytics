package report

import (
	"errors"
	"slices"
	"strings"
)

const (
	Page            Dimension = "page"
	EntryPage       Dimension = "entry_page"
	SourceDimension Dimension = "source"
	UTMMedium       Dimension = "utm_medium"
	UTMCampaign     Dimension = "utm_campaign"
	Country         Dimension = "country"
	Browser         Dimension = "browser"
	OS              Dimension = "os"
	DeviceDimension Dimension = "device"
	EventDimension  Dimension = "event"
)

const maximumFilterValueBytes = 512

var (
	ErrInvalidProperty = errors.New("invalid property")
	ErrInvalidFilter   = errors.New("invalid filter")
)

var (
	dimensions            = []Dimension{Page, EntryPage, SourceDimension, UTMMedium, UTMCampaign, Country, Browser, OS, DeviceDimension, EventDimension}
	sessionScoped         = []Dimension{EntryPage, SourceDimension, UTMMedium, UTMCampaign}
	dimensionsWithBounces = []Dimension{EntryPage, SourceDimension}
)

type Dimension string

func Dimensions() []Dimension {
	return slices.Clone(dimensions)
}

func ParseDimension(text string) (Dimension, error) {
	if !slices.Contains(dimensions, Dimension(text)) {
		return "", ErrInvalidProperty
	}
	return Dimension(text), nil
}

func (d Dimension) SessionScoped() bool {
	return slices.Contains(sessionScoped, d)
}

func (d Dimension) HasBounceRate() bool {
	return slices.Contains(dimensionsWithBounces, d)
}

type Filter struct {
	Dimension Dimension
	Value     string
}

func ParseFilter(text string) (Filter, error) {
	name, value, _ := strings.Cut(text, ":")
	dimension, err := ParseDimension(name)
	if err != nil || value == "" || len(value) > maximumFilterValueBytes {
		return Filter{}, ErrInvalidFilter
	}
	return Filter{Dimension: dimension, Value: value}, nil
}

func ParseFilters(values []string) ([]Filter, error) {
	filters := make([]Filter, 0, len(values))
	for _, value := range values {
		filter, err := ParseFilter(value)
		if err != nil {
			return nil, err
		}
		filters = append(filters, filter)
	}
	return filters, nil
}
