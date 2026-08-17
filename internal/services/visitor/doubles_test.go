package visitor

import (
	"context"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/visitor"
)

type saltStoreStub struct {
	salt          visitor.Salt
	err           error
	days          []visitor.Day
	deleteErr     error
	deletedBefore []visitor.Day
}

func (s *saltStoreStub) Salt(_ context.Context, day visitor.Day) (visitor.Salt, error) {
	s.days = append(s.days, day)
	return s.salt, s.err
}

func (s *saltStoreStub) DeleteBefore(_ context.Context, day visitor.Day) (int64, error) {
	s.deletedBefore = append(s.deletedBefore, day)
	return 1, s.deleteErr
}
