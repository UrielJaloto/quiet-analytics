package report

import (
	"errors"
	"time"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/site"
)

const (
	Day      PeriodKind = "day"
	Days7    PeriodKind = "7d"
	Days30   PeriodKind = "30d"
	Month    PeriodKind = "month"
	Custom   PeriodKind = "custom"
	Realtime PeriodKind = "realtime"
)

const (
	Hour        Interval = "hour"
	IntervalDay Interval = "day"
)

const (
	MaximumCustomDays = 731
	RealtimeWindow    = 5 * time.Minute
	dateLayout        = "2006-01-02"
	hoursPerDay       = 24
)

var ErrInvalidPeriod = errors.New("invalid period")

type PeriodKind string

type Interval string

type PeriodQuery struct {
	Kind string
	Date string
	From string
	To   string
}

type Period struct {
	Kind PeriodKind
	From time.Time
	To   time.Time
}

type periodRange func(q PeriodQuery, today time.Time) (time.Time, time.Time, error)

var periodRanges = map[PeriodKind]periodRange{
	Day:    dayRange,
	Days7:  lastDaysRange(7),
	Days30: lastDaysRange(30),
	Month:  monthRange,
	Custom: customRange,
}

func ParsePeriod(query PeriodQuery, timezone site.Timezone, now time.Time) (Period, error) {
	kind := PeriodKind(query.Kind)
	if kind == "" {
		kind = Days30
	}
	toRange, isKnown := periodRanges[kind]
	if !isKnown {
		return Period{}, ErrInvalidPeriod
	}
	from, to, err := toRange(query, truncateToDay(now.In(timezone.Location())))
	if err != nil {
		return Period{}, err
	}
	return Period{Kind: kind, From: from, To: to}, nil
}

func RealtimePeriod(now time.Time) Period {
	return Period{Kind: Realtime, From: now.Add(-RealtimeWindow), To: now}
}

func (p Period) Previous() Period {
	if p.Kind == Realtime {
		return Period{Kind: Realtime, From: p.From.Add(-RealtimeWindow), To: p.From}
	}
	days := calendarDays(p.From, p.To)
	return Period{Kind: p.Kind, From: p.From.AddDate(0, 0, -days), To: p.From}
}

func (p Period) Interval() Interval {
	if p.Kind == Day {
		return Hour
	}
	return IntervalDay
}

func (p Period) Buckets() []time.Time {
	var starts []time.Time
	for start := p.From; start.Before(p.To); start = p.next(start) {
		starts = append(starts, start)
	}
	return starts
}

func (p Period) next(start time.Time) time.Time {
	if p.Interval() == Hour {
		return start.Add(time.Hour)
	}
	return start.AddDate(0, 0, 1)
}

func dayRange(query PeriodQuery, today time.Time) (time.Time, time.Time, error) {
	start, err := resolveDate(query.Date, today)
	if err != nil {
		return time.Time{}, time.Time{}, err
	}
	return start, start.AddDate(0, 0, 1), nil
}

func lastDaysRange(days int) periodRange {
	return func(_ PeriodQuery, today time.Time) (time.Time, time.Time, error) {
		return today.AddDate(0, 0, 1-days), today.AddDate(0, 0, 1), nil
	}
}

func monthRange(query PeriodQuery, today time.Time) (time.Time, time.Time, error) {
	first, err := resolveDate(query.Date, today.AddDate(0, 0, 1-today.Day()))
	if err != nil || first.Day() != 1 {
		return time.Time{}, time.Time{}, ErrInvalidPeriod
	}
	return first, first.AddDate(0, 1, 0), nil
}

func customRange(query PeriodQuery, today time.Time) (time.Time, time.Time, error) {
	from, fromErr := parseDate(query.From, today.Location())
	to, toErr := parseDate(query.To, today.Location())
	if fromErr != nil || toErr != nil {
		return time.Time{}, time.Time{}, ErrInvalidPeriod
	}
	span := calendarDays(from, to)
	if span < 0 || span > MaximumCustomDays {
		return time.Time{}, time.Time{}, ErrInvalidPeriod
	}
	return from, to.AddDate(0, 0, 1), nil
}

func resolveDate(value string, today time.Time) (time.Time, error) {
	if value == "" {
		return today, nil
	}
	return parseDate(value, today.Location())
}

func parseDate(value string, location *time.Location) (time.Time, error) {
	parsed, err := time.ParseInLocation(dateLayout, value, location)
	if err != nil {
		return time.Time{}, ErrInvalidPeriod
	}
	return parsed, nil
}

func truncateToDay(moment time.Time) time.Time {
	year, month, day := moment.Date()
	return time.Date(year, month, day, 0, 0, 0, 0, moment.Location())
}

func calendarDays(from, to time.Time) int {
	fromDate := civilDate(from)
	toDate := civilDate(to)
	return int(toDate.Sub(fromDate).Hours()) / hoursPerDay
}

func civilDate(moment time.Time) time.Time {
	year, month, day := moment.Date()
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}
