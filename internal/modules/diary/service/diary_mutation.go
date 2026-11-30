package service

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"diary-api/internal/modules/diary/domain"
)

type DiaryMutator interface {
	UpdateOwned(
		ctx context.Context,
		userID int64,
		diaryID int64,
		update domain.DiaryUpdate,
	) (*domain.Diary, error)

	SoftDeleteOwned(
		ctx context.Context,
		userID int64,
		diaryID int64,
	) error
}

type DiaryMutationService struct {
	diaries DiaryMutator
}

func NewDiaryMutationService(
	diaries DiaryMutator,
) *DiaryMutationService {
	return &DiaryMutationService{
		diaries: diaries,
	}
}

func (s *DiaryMutationService) Update(
	ctx context.Context,
	userID int64,
	diaryID int64,
	update domain.DiaryUpdate,
) (*domain.Diary, error) {
	if userID <= 0 {
		return nil, domain.ErrInvalidOwner
	}

	if diaryID <= 0 {
		return nil, domain.ErrInvalidDiaryID
	}

	if update.IsEmpty() {
		return nil, domain.ErrEmptyDiaryUpdate
	}

	if update.Name != nil {
		name := strings.TrimSpace(*update.Name)

		if name == "" ||
			utf8.RuneCountInString(name) > 100 {
			return nil, domain.ErrInvalidDiaryName
		}

		update.Name = &name
	}

	if update.DescriptionPresent &&
		update.Description != nil {
		if utf8.RuneCountInString(
			*update.Description,
		) > 1000 {
			return nil, domain.ErrInvalidDiaryDescription
		}
	}

	diary, err := s.diaries.UpdateOwned(
		ctx,
		userID,
		diaryID,
		update,
	)

	if err != nil {
		return nil, fmt.Errorf(
			"update diary: %w",
			err,
		)
	}

	return diary, nil
}

func (s *DiaryMutationService) Delete(
	ctx context.Context,
	userID int64,
	diaryID int64,
) error {
	if userID <= 0 {
		return domain.ErrInvalidOwner
	}

	if diaryID <= 0 {
		return domain.ErrInvalidDiaryID
	}

	if err := s.diaries.SoftDeleteOwned(
		ctx,
		userID,
		diaryID,
	); err != nil {
		return fmt.Errorf(
			"delete diary: %w",
			err,
		)
	}

	return nil
}
