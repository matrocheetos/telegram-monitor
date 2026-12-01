package service

import (
	"context"
	"fmt"

	"github.com/matrocheetos/telegram-monitor/internal/domain"
	"github.com/matrocheetos/telegram-monitor/internal/port"
)

var _ port.InterestUseCase = (*InterestService)(nil)

type InterestService struct {
	interestRepo      port.InterestRepository
	snapshotRebuilder port.SnapshotRebuilder
}

func NewInterestService(
	interestRepo port.InterestRepository,
	snapshotRebuilder port.SnapshotRebuilder,
) *InterestService {
	return &InterestService{
		interestRepo:      interestRepo,
		snapshotRebuilder: snapshotRebuilder,
	}
}

func (s *InterestService) AddInterest(ctx context.Context, userID int64, rawTerm, excludedTerms string, maxPrice *float64) (*domain.UserInterest, error) {
	interest, err := domain.NewUserInterestWithExclusions(userID, rawTerm, excludedTerms, maxPrice)
	if err != nil {
		return nil, err
	}

	if err := s.interestRepo.CreateInterest(ctx, interest); err != nil {
		return nil, fmt.Errorf("create interest: %w", err)
	}

	if s.snapshotRebuilder != nil {
		if err := s.snapshotRebuilder.RebuildSnapshot(ctx); err != nil {
			return nil, fmt.Errorf("rebuild snapshot: %w", err)
		}
	}

	return interest, nil
}

func (s *InterestService) UpdateInterest(ctx context.Context, userID, interestID int64, rawTerm, excludedTerms string, maxPrice *float64) (*domain.UserInterest, error) {
	if userID <= 0 {
		return nil, domain.ErrUnauthorized
	}
	if interestID <= 0 {
		return nil, domain.ErrNotFound
	}

	interest, err := domain.NewUserInterestWithExclusions(userID, rawTerm, excludedTerms, maxPrice)
	if err != nil {
		return nil, err
	}
	interest.ID = interestID

	if err := s.interestRepo.UpdateInterest(ctx, interest); err != nil {
		return nil, fmt.Errorf("update interest: %w", err)
	}

	if s.snapshotRebuilder != nil {
		if err := s.snapshotRebuilder.RebuildSnapshot(ctx); err != nil {
			return nil, fmt.Errorf("rebuild snapshot: %w", err)
		}
	}

	return interest, nil
}

func (s *InterestService) ListUserInterests(ctx context.Context, userID int64) ([]*domain.UserInterest, error) {
	if userID <= 0 {
		return nil, domain.ErrUnauthorized
	}

	return s.interestRepo.ListInterestsByUserID(ctx, userID)
}

func (s *InterestService) DeleteInterest(ctx context.Context, userID, interestID int64) error {
	if userID <= 0 {
		return domain.ErrUnauthorized
	}

	if err := s.interestRepo.DeleteInterest(ctx, userID, interestID); err != nil {
		return fmt.Errorf("delete interest: %w", err)
	}

	if s.snapshotRebuilder != nil {
		if err := s.snapshotRebuilder.RebuildSnapshot(ctx); err != nil {
			return fmt.Errorf("rebuild snapshot: %w", err)
		}
	}

	return nil
}

func (s *InterestService) CountActiveInterestsByUser(ctx context.Context) (map[int64]int, error) {
	return s.interestRepo.CountActiveInterestsByUser(ctx)
}
