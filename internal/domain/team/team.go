package team

import (
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/account"
)

const (
	MaximumTeamsPerUser  = 10
	maximumTeamNameRunes = 60
	personalTeamLabel    = "'s team"
)

var (
	ErrInvalidTeamName = errors.New("team name must have 1 to 60 characters")
	ErrTeamNotFound    = errors.New("team not found")
	ErrTeamLimit       = errors.New("team limit reached")
)

type TeamName string

func ParseTeamName(text string) (TeamName, error) {
	trimmed := strings.TrimSpace(text)
	length := utf8.RuneCountInString(trimmed)
	if length < 1 || length > maximumTeamNameRunes {
		return "", ErrInvalidTeamName
	}
	return TeamName(trimmed), nil
}

func PersonalTeamName(email account.Email) TeamName {
	name := []rune(email.LocalPart() + personalTeamLabel)
	return TeamName(name[:min(len(name), maximumTeamNameRunes)])
}

type Team struct {
	ID        string
	Name      TeamName
	CreatedAt time.Time
}
