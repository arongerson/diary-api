package service

import (
	"context"
	"fmt"

	"diary-api/internal/modules/diary/domain"
)

type AccessRevoker interface {
	Revoke(
		ctx context.Context,
		actorID int64,
		diaryID int64,
		targetUserID int64,
	) error
}

type AccessRevokeService struct {
	access AccessRevoker
}

func NewAccessRevokeService(
	access AccessRevoker,
) *AccessRevokeService {

	return &AccessRevokeService{
		access: access,
	}
}

func (s *AccessRevokeService) Revoke(
	ctx context.Context,
	actorID int64,
	diaryID int64,
	targetUserID int64,
) error {

	if actorID <= 0 {
		return domain.ErrInvalidOwner
	}

	if diaryID <= 0 {
		return domain.ErrInvalidDiaryID
	}

	if targetUserID <= 0 {
		return domain.ErrInvalidAccessTarget
	}

	err := s.access.Revoke(
		ctx,
		actorID,
		diaryID,
		targetUserID,
	)

	if err != nil {
		return fmt.Errorf(
			"revoke diary access: %w",
			err,
		)
	}

	return nil
}
