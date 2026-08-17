package visitor

import (
	"context"
	"fmt"
	"time"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/visitor"
)

type SaltStore interface {
	Salt(ctx context.Context, day visitor.Day) (visitor.Salt, error)
	DeleteBefore(ctx context.Context, day visitor.Day) (int64, error)
}

type VisitorService struct {
	salts SaltStore
}

func NewVisitorService(salts SaltStore) *VisitorService {
	return &VisitorService{salts: salts}
}

func (s *VisitorService) Identify(ctx context.Context, id visitor.Identity) (visitor.Hash, error) {
	salt, err := s.salts.Salt(ctx, id.Day())
	if err != nil {
		return "", fmt.Errorf("load salt: %w", err)
	}
	return id.Hash(salt), nil
}

func (s *VisitorService) Forget(ctx context.Context, now time.Time) error {
	if _, err := s.salts.DeleteBefore(ctx, visitor.NewDay(now).Previous()); err != nil {
		return fmt.Errorf("delete old salts: %w", err)
	}
	return nil
}
