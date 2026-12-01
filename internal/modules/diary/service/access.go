package service

import (
	"context"
	"fmt"

	"diary-api/internal/modules/diary/domain"
)

type AccessGranter interface {
	Grant(
		ctx context.Context,
		actorID int64,
		diaryID int64,
		targetUserID int64,
		permission domain.AccessPermission,
	) (*domain.DiaryAccess, error)
}

type GrantAccessInput struct {
	ActorID      int64
	DiaryID      int64
	TargetUserID int64
	Permission   domain.AccessPermission
}

type AccessService struct {
	access AccessGranter
}

func NewAccessService(
	access AccessGranter,
) *AccessService {
	return &AccessService{
		access: access,
	}
}

func (s *AccessService) Grant(
	ctx context.Context,
	input GrantAccessInput,
) (*domain.DiaryAccess, error) {

	if input.ActorID <= 0 {
		return nil, domain.ErrInvalidOwner
	}

	if input.DiaryID <= 0 {
		return nil, domain.ErrInvalidDiaryID
	}

	if input.TargetUserID <= 0 {
		return nil, domain.ErrInvalidAccessGrant
	}

	if !input.Permission.IsValid() {
		return nil, domain.ErrInvalidAccessGrant
	}

	if input.ActorID == input.TargetUserID {
		return nil, domain.ErrSelfAccessGrant
	}

	access, err := s.access.Grant(
		ctx,
		input.ActorID,
		input.DiaryID,
		input.TargetUserID,
		input.Permission,
	)

	if err != nil {
		return nil, fmt.Errorf(
			"grant diary access: %w",
			err,
		)
	}

	return access, nil
}
