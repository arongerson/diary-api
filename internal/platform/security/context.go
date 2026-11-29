package security

import "context"

type contextKey uint8

const userIDKey contextKey = iota

func WithUserID(
	ctx context.Context,
	userID int64,
) context.Context {
	return context.WithValue(
		ctx,
		userIDKey,
		userID,
	)
}

func UserIDFromContext(
	ctx context.Context,
) (int64, bool) {
	userID, ok := ctx.Value(userIDKey).(int64)

	if !ok || userID <= 0 {
		return 0, false
	}

	return userID, true
}

const sessionIDKey contextKey = 1

func WithIdentity(
	ctx context.Context,
	identity AuthenticatedIdentity,
) context.Context {
	ctx = WithUserID(ctx, identity.UserID)

	return context.WithValue(
		ctx,
		sessionIDKey,
		identity.SessionID,
	)
}

func SessionIDFromContext(
	ctx context.Context,
) (int64, bool) {
	sessionID, ok := ctx.Value(
		sessionIDKey,
	).(int64)

	if !ok || sessionID <= 0 {
		return 0, false
	}

	return sessionID, true
}

func IdentityFromContext(
	ctx context.Context,
) (AuthenticatedIdentity, bool) {
	userID, userOK := UserIDFromContext(ctx)
	sessionID, sessionOK := SessionIDFromContext(ctx)

	if !userOK || !sessionOK {
		return AuthenticatedIdentity{}, false
	}

	return AuthenticatedIdentity{
		UserID:    userID,
		SessionID: sessionID,
	}, true
}
