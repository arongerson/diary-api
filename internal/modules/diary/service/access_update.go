package service

import (
	"context"
	"fmt"

	"diary-api/internal/modules/diary/domain"
)

type AccessPermissionUpdater interface {
	UpdatePermission(
		ctx context.Context,
		actorID int64,
		diaryID int64,
		targetUserID int64,
		permission domain.AccessPermission,
	) (*domain.DiaryAccess, error)
}

type AccessUpdateService struct {
	access AccessPermissionUpdater
}

func NewAccessUpdateService(
	access AccessPermissionUpdater,
) *AccessUpdateService {

	return &AccessUpdateService{
		access: access,
	}
}

func (s *AccessUpdateService) UpdatePermission(
	ctx context.Context,
	actorID int64,
	diaryID int64,
	targetUserID int64,
	permission domain.AccessPermission,
) (*domain.DiaryAccess, error) {

	if actorID <= 0 {
		return nil, domain.ErrInvalidOwner
	}

	if diaryID <= 0 {
		return nil, domain.ErrInvalidDiaryID
	}

	if targetUserID <= 0 {
		return nil, domain.ErrInvalidAccessTarget
	}

	if !permission.IsValid() {
		return nil, domain.ErrInvalidPermissionUpdate
	}

	access, err := s.access.UpdatePermission(
		ctx,
		actorID,
		diaryID,
		targetUserID,
		permission,
	)

	if err != nil {
		return nil, fmt.Errorf(
			"modify collaborator permission: %w",
			err,
		)
	}

	return access, nil
}
