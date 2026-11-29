package service

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"diary-api/internal/modules/diary/domain"
)

const (
	maxDiaryNameLength        = 100
	maxDiaryDescriptionLength = 1000
)

type DiaryWriter interface {
	Create(
		ctx context.Context,
		diary *domain.Diary,
	) (*domain.Diary, error)
}

type CreateDiaryInput struct {
	OwnerID     int64
	Name        string
	Description *string
	IsPrivate   *bool
}

type DiaryService struct {
	diaries DiaryWriter
}

func NewDiaryService(
	diaries DiaryWriter,
) *DiaryService {
	return &DiaryService{
		diaries: diaries,
	}
}

func (s *DiaryService) Create(
	ctx context.Context,
	input CreateDiaryInput,
) (*domain.Diary, error) {
	if input.OwnerID <= 0 {
		return nil, domain.ErrInvalidOwner
	}

	name := strings.TrimSpace(input.Name)

	if name == "" ||
		!utf8.ValidString(name) ||
		utf8.RuneCountInString(name) > maxDiaryNameLength {
		return nil, fmt.Errorf(
			"%w: name must contain 1 to 100 characters",
			domain.ErrInvalidDiary,
		)
	}

	var description *string

	if input.Description != nil {
		value := strings.TrimSpace(*input.Description)

		if !utf8.ValidString(value) ||
			utf8.RuneCountInString(value) >
				maxDiaryDescriptionLength {
			return nil, fmt.Errorf(
				"%w: description must not exceed 1000 characters",
				domain.ErrInvalidDiary,
			)
		}

		if value != "" {
			description = &value
		}
	}

	isPrivate := true

	if input.IsPrivate != nil {
		isPrivate = *input.IsPrivate
	}

	diary := &domain.Diary{
		Name:        name,
		Description: description,
		OwnerID:     input.OwnerID,
		IsPrivate:   isPrivate,
	}

	created, err := s.diaries.Create(ctx, diary)

	if err != nil {
		return nil, fmt.Errorf(
			"create diary: %w", err,
		)
	}

	return created, nil
}
