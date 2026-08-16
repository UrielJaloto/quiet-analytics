package account

import "errors"

const (
	OpenRegistration       Registration = "open"
	InviteOnlyRegistration Registration = "invite_only"
)

var (
	ErrInvalidRegistration = errors.New("registration must be open or invite_only")
	ErrRegistrationClosed  = errors.New("registration closed")
)

type Registration string

func ParseRegistration(text string) (Registration, error) {
	switch Registration(text) {
	case OpenRegistration, InviteOnlyRegistration:
		return Registration(text), nil
	}
	return "", ErrInvalidRegistration
}

func (r Registration) AllowsSignUp(existingUsers int64) bool {
	return r == OpenRegistration || existingUsers == 0
}
