package service

import (
	"context"

	"diary-api/internal/modules/identity/domain"
)

type SessionStore interface {
	RevokeFamily(
		ctx context.Context,
		userID int64,
		familyID int64,
	) (bool, error)

	RevokeAll(
		ctx context.Context,
		userID int64,
	) (int64, error)

	ListActive(
		ctx context.Context,
		userID int64,
	) ([]domain.SessionInfo, error)
}

type SessionManagementService struct {
	sessions SessionStore
}

func NewSessionManagementService(
	sessions SessionStore,
) *SessionManagementService {
	return &SessionManagementService{
		sessions: sessions,
	}
}

func (s *SessionManagementService) Logout(
	ctx context.Context,
	userID int64,
	familyID int64,
) error {
	if userID <= 0 || familyID <= 0 {
		return domain.ErrInvalidCredentials
	}

	_, err := s.sessions.RevokeFamily(
		ctx,
		userID,
		familyID,
	)

	return err
}

func (s *SessionManagementService) LogoutAll(
	ctx context.Context,
	userID int64,
) error {
	if userID <= 0 {
		return domain.ErrInvalidCredentials
	}

	_, err := s.sessions.RevokeAll(ctx, userID)

	return err
}

func (s *SessionManagementService) ListSessions(
	ctx context.Context,
	userID int64,
) ([]domain.SessionInfo, error) {
	if userID <= 0 {
		return nil, domain.ErrInvalidCredentials
	}

	return s.sessions.ListActive(ctx, userID)
}

func (s *SessionManagementService) RevokeSession(
	ctx context.Context,
	userID int64,
	familyID int64,
) error {
	if userID <= 0 {
		return domain.ErrInvalidCredentials
	}

	if familyID <= 0 {
		return domain.ErrSessionNotFound
	}

	revoked, err := s.sessions.RevokeFamily(
		ctx,
		userID,
		familyID,
	)

	if err != nil {
		return err
	}

	if !revoked {
		return domain.ErrSessionNotFound
	}

	return nil
}
