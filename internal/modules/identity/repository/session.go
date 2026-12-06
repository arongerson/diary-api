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

	if session == nil ||
		session.UserID <= 0 ||
		session.ExpectedPasswordHash == "" {

		return domain.ErrInvalidCredentials
	}

	tx, err := r.db.BeginTx(ctx, nil)

	if err != nil {
		return err
	}

	defer tx.Rollback()

	queries := r.queries.WithTx(tx)

	user, err := lockAccountForChange(
		ctx,
		queries,
		session.UserID,
		session.ExpectedPasswordHash,
	)

	if err != nil {
		return err
	}

	if user.TwoFactorEnabled {
		return domain.ErrTwoFactorRequired
	}

	if err := insertAuthenticatedSession(
		ctx,
		queries,
		session,
	); err != nil {

		return err
	}

	return tx.Commit()
}

func insertAuthenticatedSession(
	ctx context.Context,
	queries *identitydb.Queries,
	session *domain.Session,
) error {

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

	session.ID = sessionID
	session.FamilyID = familyID

	return nil
}
