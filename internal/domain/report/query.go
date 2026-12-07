package report

import (
	"errors"
	"strconv"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/site"
)

const (
	DefaultLimit      = 10
	MaximumLimit      = 100
	defaultNumber     = 1
	maximumPageNumber = 100000
)

var ErrInvalidPagination = errors.New("invalid limit or page")

type Pagination struct {
	Limit  int
	Number int
}

func ParsePage(limit, number string) (Pagination, error) {
	parsedLimit, limitErr := parseBounded(limit, DefaultLimit, MaximumLimit)
	parsedNumber, numberErr := parseBounded(number, defaultNumber, maximumPageNumber)
	if limitErr != nil || numberErr != nil {
		return Pagination{}, ErrInvalidPagination
	}
	return Pagination{Limit: parsedLimit, Number: parsedNumber}, nil
}

func parseBounded(value string, fallback, upper int) (int, error) {
	if value == "" {
		return fallback, nil
	}
	parsed, err := strconv.Atoi(value)
	if err != nil || parsed < 1 || parsed > upper {
		return 0, ErrInvalidPagination
	}
	return parsed, nil
}

func (p Pagination) Offset() int {
	return (p.Number - 1) * p.Limit
}

type Query struct {
	SiteID   string
	Timezone site.Timezone
	Period   Period
	Filters  []Filter
}
