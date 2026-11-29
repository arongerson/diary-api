package repository

import (
	"context"
	"database/sql"
	"fmt"

	"diary-api/internal/modules/identity/domain"
	"diary-api/internal/modules/identity/repository/identitydb"
)

type SessionRepository struct {
	db      *sql.DB
	queries *identitydb.Queries
}

func NewSessionRepository(
	db *sql.DB,
) *SessionRepository {
	return &SessionRepository{
		db:      db,
		queries: identitydb.New(db),
	}
}

func (r *SessionRepository) Create(
	ctx context.Context,
	session *domain.Session,
) error {
	tx, err := r.db.BeginTx(ctx, nil)

	if err != nil {
		return fmt.Errorf(
			"begin session transaction: %w",
			err,
		)
	}

	defer tx.Rollback()

	queries := r.queries.WithTx(tx)

	familyID, err := queries.CreateSessionFamily(
		ctx,
		identitydb.CreateSessionFamilyParams{
			UserID:    session.UserID,
			ExpiresAt: session.ExpiresAt,
		},
	)

	if err != nil {
		return fmt.Errorf(
			"create session family: %w",
			err,
		)
	}

	var userAgent sql.NullString
	var ipAddress sql.NullString

	if session.UserAgent != nil {
		userAgent = sql.NullString{
			String: *session.UserAgent,
			Valid:  true,
		}
	}

	if session.IPAddress != nil {
		ipAddress = sql.NullString{
			String: *session.IPAddress,
			Valid:  true,
		}
	}

	sessionID, err := queries.CreateSession(
		ctx,
		identitydb.CreateSessionParams{
			FamilyID:         familyID,
			UserID:           session.UserID,
			RefreshTokenHash: session.RefreshTokenHash,
			UserAgent:        userAgent,
			IpAddress:        ipAddress,
			ExpiresAt:        session.ExpiresAt,
		},
	)

	if err != nil {
		return fmt.Errorf(
			"create initial session: %w",
			err,
		)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf(
			"commit session creation: %w",
			err,
		)
	}

	session.ID = sessionID
	session.FamilyID = familyID

	return nil
}
