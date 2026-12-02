package handler

import (
	"encoding/json"
	"testing"

	"diary-api/internal/modules/diary/authorization"
	"diary-api/internal/modules/diary/domain"
)

func TestDiaryResponseEffectivePermission(t *testing.T) {

	permissions := []authorization.Permission{
		authorization.PermissionOwner,
		authorization.PermissionReadWrite,
		authorization.PermissionRead,
	}

	for _, permission := range permissions {

		t.Run(
			string(permission),
			func(t *testing.T) {

				diary := &domain.Diary{
					ID:                  10,
					Name:                "Test Diary",
					OwnerID:             42,
					EffectivePermission: permission,
				}

				result := toDiaryResponse(diary)

				if result.EffectivePermission !=
					string(permission) {

					t.Fatalf(
						"expected permission %q, got %q",
						permission,
						result.EffectivePermission,
					)
				}

				encoded, err := json.Marshal(result)

				if err != nil {
					t.Fatal(err)
				}

				var body map[string]any

				if err := json.Unmarshal(
					encoded,
					&body,
				); err != nil {

					t.Fatal(err)
				}

				if body["effectivePermission"] !=
					string(permission) {

					t.Errorf(
						"incorrect JSON permission: %v",
						body["effectivePermission"],
					)
				}
			},
		)
	}
}
