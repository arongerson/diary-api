package repository

import (
	"context"
	"fmt"

	"diary-api/internal/modules/identity/domain"
	"diary-api/internal/modules/identity/repository/identitydb"
)

func (r *SessionRepository) IsActive(
	ctx context.Context,
	userID int64,
	familyID int64,
) (bool, error) {
	count, err := r.queries.IsSessionFamilyActive(
		ctx,
		identitydb.IsSessionFamilyActiveParams{
			FamilyID: familyID,
			UserID:   userID,
		},
	)

	if err != nil {
		return false, fmt.Errorf(
			"validate session family: %w",
			err,
		)
	}

	return count == 1, nil
}

func (r *SessionRepository) RevokeFamily(
	ctx context.Context,
	userID int64,
	familyID int64,
) (bool, error) {
	affected, err := r.queries.RevokeSessionFamily(
		ctx,
		identitydb.RevokeSessionFamilyParams{
			FamilyID: familyID,
			UserID:   userID,
		},
	)

	if err != nil {
		return false, fmt.Errorf(
			"revoke session family: %w",
			err,
		)
	}

	return affected > 0, nil
}

func (r *SessionRepository) RevokeAll(
	ctx context.Context,
	userID int64,
) (int64, error) {
	count, err := r.queries.RevokeAllSessionFamilies(
		ctx,
		userID,
	)

	if err != nil {
		return 0, fmt.Errorf(
			"revoke user sessions: %w",
			err,
		)
	}

	return count, nil
}

func (r *SessionRepository) ListActive(
	ctx context.Context,
	userID int64,
) ([]domain.SessionInfo, error) {
	rows, err := r.queries.ListActiveSessionFamilies(
		ctx,
		userID,
	)

	if err != nil {
		return nil, fmt.Errorf(
			"list active sessions: %w",
			err,
		)
	}

	sessions := make(
		[]domain.SessionInfo,
		0,
		len(rows),
	)

	for _, row := range rows {
		sessions = append(
			sessions,
			domain.SessionInfo{
				ID:              row.ID,
				UserAgent:       nullableString(row.UserAgent),
				IPAddress:       nullableString(row.IpAddress),
				CreatedAt:       row.CreatedAt,
				ExpiresAt:       row.ExpiresAt,
				LastRefreshedAt: row.LastRefreshedAt,
			},
		)
	}

	return sessions, nil
}
