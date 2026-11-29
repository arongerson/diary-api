package security

import (
	"context"
	"testing"
)

func TestUserIDFromContext(t *testing.T) {
	t.Run("authenticated_user", func(t *testing.T) {
		ctx := WithUserID(
			context.Background(),
			42,
		)

		userID, ok := UserIDFromContext(ctx)

		if !ok || userID != 42 {
			t.Fatalf(
				"expected user ID 42, got %d, ok=%v",
				userID,
				ok,
			)
		}
	})

	t.Run("missing_user", func(t *testing.T) {
		userID, ok := UserIDFromContext(
			context.Background(),
		)

		if ok || userID != 0 {
			t.Fatal("unexpected authenticated user")
		}
	})

	t.Run("invalid_user_ID", func(t *testing.T) {
		for _, id := range []int64{0, -1} {
			ctx := WithUserID(
				context.Background(),
				id,
			)

			if _, ok := UserIDFromContext(ctx); ok {
				t.Fatalf(
					"invalid user ID accepted: %d",
					id,
				)
			}
		}
	})

	t.Run("original_context_unchanged", func(t *testing.T) {
		original := context.Background()

		derived := WithUserID(original, 42)

		if _, ok := UserIDFromContext(original); ok {
			t.Fatal("original context was modified")
		}

		if id, ok := UserIDFromContext(derived); !ok || id != 42 {
			t.Fatal("derived context missing user ID")
		}
	})
}
