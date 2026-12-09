package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"diary-api/internal/modules/identity/domain"
	"diary-api/internal/modules/identity/repository/identitydb"
	"diary-api/internal/platform/security"
)

func replaceRecoveryCodes(
	ctx context.Context,
	queries *identitydb.Queries,
	userID int64,
	codes []security.RecoveryCode,
) error {

	if len(codes) != security.RecoveryCodeCount {
		return fmt.Errorf(
			"invalid number of recovery codes",
		)
	}

	if err := queries.DeleteUserRecoveryCodes(
		ctx,
		userID,
	); err != nil {

		return err
	}

	for _, code := range codes {

		if len(code.Hash) != 32 {
			return fmt.Errorf(
				"invalid recovery code hash",
			)
		}

		err := queries.CreateRecoveryCode(
			ctx,
			identitydb.CreateRecoveryCodeParams{
				UserID:   userID,
				CodeHash: code.Hash,
			},
		)

		if err != nil {
			return err
		}
	}

	return nil
}

func consumeRecoveryCode(
	ctx context.Context,
	queries *identitydb.Queries,
	userID int64,
	codeHash []byte,
) error {

	if len(codeHash) != 32 {
		return domain.ErrInvalidRecoveryCode
	}

	code, err := queries.GetRecoveryCodeForUpdate(
		ctx,
		identitydb.GetRecoveryCodeForUpdateParams{
			UserID:   userID,
			CodeHash: codeHash,
		},
	)

	if errors.Is(err, sql.ErrNoRows) {
		return domain.ErrInvalidRecoveryCode
	}

	if err != nil {
		return err
	}

	affected, err := queries.ConsumeRecoveryCode(
		ctx,
		code.ID,
	)

	if err != nil {
		return err
	}

	if affected != 1 {
		return domain.ErrInvalidRecoveryCode
	}

	return nil
}

func (r *TOTPRepository) RegenerateRecoveryCodes(
	ctx context.Context,
	userID int64,
	expectedPasswordHash string,
	totpCode string,
	codes []security.RecoveryCode,
) error {

	tx, err := r.db.BeginTx(ctx, nil)

	if err != nil {
		return err
	}

	defer tx.Rollback()

	queries := identitydb.New(tx)

	user, err := lockAccountForChange(
		ctx,
		queries,
		userID,
		expectedPasswordHash,
	)

	if err != nil {
		return err
	}

	if err := revalidateMutationSession(ctx, tx, user.ID); err != nil {
		return err
	}

	if !user.TwoFactorEnabled {
		return domain.ErrTOTPNotEnabled
	}

	guard := NewSensitiveOperationGuard(
		r.cipher,
		r.totp,
	)

	if err := verifySensitiveOperation(
		domain.WithTOTPCode(ctx, totpCode),
		tx,
		user,
		guard,
	); err != nil {

		return err
	}

	if err := replaceRecoveryCodes(
		ctx,
		queries,
		userID,
		codes,
	); err != nil {

		return err
	}

	return tx.Commit()
}

func (r *TOTPRepository) CountRecoveryCodes(
	ctx context.Context,
	userID int64,
) (int64, error) {

	tx, err := r.db.BeginTx(ctx, nil)

	if err != nil {
		return 0, err
	}

	defer tx.Rollback()

	queries := identitydb.New(tx)

	row, err := queries.GetUserForUpdate(
		ctx,
		userID,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return 0, domain.ErrUserNotFound
	}

	if err != nil {
		return 0, err
	}

	user := toDomainUser(row)

	if user.Locked ||
		(user.LockedUntil != nil &&
			time.Now().UTC().Before(*user.LockedUntil)) {

		return 0, domain.ErrAccountLocked
	}

	if !user.TwoFactorEnabled {
		return 0, domain.ErrTOTPNotEnabled
	}

	count, err := queries.CountRemainingRecoveryCodes(
		ctx,
		userID,
	)

	if err != nil {
		return 0, err
	}

	if err := tx.Commit(); err != nil {
		return 0, err
	}

	return count, nil
}
