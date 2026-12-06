package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"diary-api/internal/modules/identity/domain"
	"diary-api/internal/modules/identity/repository/identitydb"

	"github.com/go-sql-driver/mysql"
)

type UserRepository struct {
	db             *sql.DB
	queries        *identitydb.Queries
	sensitiveGuard *SensitiveOperationGuard
}

func NewUserRepository(db *sql.DB) *UserRepository {
	return &UserRepository{
		db:      db,
		queries: identitydb.New(db),
	}
}

func (r *UserRepository) Create(
	ctx context.Context,
	user *domain.User,
) error {
	var phoneNumber sql.NullString

	if user.PhoneNumber != nil {
		phoneNumber = sql.NullString{
			String: *user.PhoneNumber,
			Valid:  true,
		}
	}

	id, err := r.queries.CreateUser(
		ctx,
		identitydb.CreateUserParams{
			Username:     user.Username,
			PasswordHash: user.PasswordHash,
			Email:        user.Email,
			PhoneNumber:  phoneNumber,
		},
	)

	if err != nil {
		var mysqlErr *mysql.MySQLError

		if errors.As(err, &mysqlErr) &&
			mysqlErr.Number == 1062 {
			return domain.ErrUserAlreadyExists
		}

		return fmt.Errorf("create user: %w", err)
	}

	user.ID = id

	return nil
}

func toDomainUser(row identitydb.User) *domain.User {
	return &domain.User{
		ID:                  row.ID,
		Username:            row.Username,
		PasswordHash:        row.PasswordHash,
		Email:               row.Email,
		PhoneNumber:         nullableString(row.PhoneNumber),
		Locked:              row.Locked,
		LockedUntil:         nullableTime(row.LockedUntil),
		FailedLoginAttempts: int(row.FailedLoginAttempts),
		EmailVerified:       row.EmailVerified,
		PhoneVerified:       row.PhoneVerified,
		TwoFactorEnabled:    row.TwoFactorEnabled,
		LastLoginAt:         nullableTime(row.LastLoginAt),
		CreatedAt:           row.CreatedAt,
		UpdatedAt:           row.UpdatedAt,
	}
}

func nullableString(value sql.NullString) *string {
	if !value.Valid {
		return nil
	}

	return &value.String
}

func nullableTime(value sql.NullTime) *time.Time {
	if !value.Valid {
		return nil
	}

	return &value.Time
}

func (r *UserRepository) FindForLogin(
	ctx context.Context,
	identifier string,
) (*domain.User, error) {
	row, err := r.queries.GetUserForLogin(
		ctx,
		identitydb.GetUserForLoginParams{
			Identifier: identifier,
		},
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrUserNotFound
	}

	if err != nil {
		return nil, fmt.Errorf("find user for login: %w", err)
	}

	return toDomainUser(row), nil
}

func (r *UserRepository) FindByID(
	ctx context.Context,
	userID int64,
) (*domain.User, error) {
	row, err := r.queries.GetUserByID(
		ctx,
		userID,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrUserNotFound
	}

	if err != nil {
		return nil, fmt.Errorf(
			"find user by ID: %w",
			err,
		)
	}

	return toDomainUser(row), nil
}

func (r *UserRepository) ConfigureSensitiveOperations(
	guard *SensitiveOperationGuard,
) {
	r.sensitiveGuard = guard
}
