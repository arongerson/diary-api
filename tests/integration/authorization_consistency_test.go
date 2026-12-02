//go:build integration

package integration

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"time"

	"diary-api/internal/modules/diary/authorization"
	"diary-api/internal/modules/diary/repository/diarydb"
	"diary-api/tests/testutil"
)

func TestReadAuthorizationConsistency(t *testing.T) {

	db := testutil.NewMySQL(t)

	router, manager := newDiaryTestRouter(t, db)

	ctx := t.Context()

	queries := diarydb.New(db)

	// 1. Create the test users.

	usernames := []string{
		"policyowner",
		"policywriter",
		"policyreader",
		"policystranger",
	}

	tokens := make(map[string]string)
	userIDs := make(map[string]int64)

	for _, username := range usernames {

		registerLoginTestUser(
			t,
			router,
			username,
		)

		token := readRefreshTestTokens(
			t,
			loginRequest(
				router,
				username,
				loginTestPassword,
			),
		).AccessToken

		identity, err :=
			manager.ValidateAccessToken(token)

		if err != nil {
			t.Fatal(err)
		}

		tokens[username] = token
		userIDs[username] = identity.UserID
	}

	ownerID := userIDs["policyowner"]
	writerID := userIDs["policywriter"]
	readerID := userIDs["policyreader"]

	// 2. Create the shareable diary.

	diary := readCreatedDiary(
		t,
		createDiaryRequest(
			router,
			tokens["policyowner"],
			`{
                "name": "Authorization Consistency",
                "isPrivate": false
            }`,
		),
	)

	// 3. Create the collaborator grants.

	grants := map[int64]string{
		writerID: "READ_WRITE",
		readerID: "READ",
	}

	for userID, permission := range grants {

		_, err := db.ExecContext(
			ctx,
			`INSERT INTO diary_access (
                diary_id,
                user_id,
                permission,
                granted_by
            ) VALUES (?, ?, ?, ?)`,
			diary.ID,
			userID,
			permission,
			ownerID,
		)

		if err != nil {
			t.Fatal(err)
		}
	}

	// 4. Define entry fixtures.

	type entryFixture struct {
		name      string
		username  string
		isPrivate bool
		isDeleted bool
		id        int64
	}

	fixtures := []entryFixture{
		{
			name:     "owner_shared",
			username: "policyowner",
		},
		{
			name:      "owner_private",
			username:  "policyowner",
			isPrivate: true,
		},
		{
			name:     "writer_shared",
			username: "policywriter",
		},
		{
			name:      "writer_private",
			username:  "policywriter",
			isPrivate: true,
		},
		{
			name:      "deleted_entry",
			username:  "policyowner",
			isDeleted: true,
		},
	}

	// 5. Persist the entry fixtures.

	for i := range fixtures {

		fixture := &fixtures[i]

		body, err := json.Marshal(
			map[string]any{
				"title":       fixture.name,
				"description": "Authorization fixture",
				"occurredAt":  "2026-11-15T12:00:00Z",
				"isPrivate":   fixture.isPrivate,
			},
		)

		if err != nil {
			t.Fatal(err)
		}

		entry := readCreatedEntry(
			t,
			createEntryRequest(
				router,
				tokens[fixture.username],
				diary.ID,
				string(body),
			),
		)

		fixture.id = entry.ID

		if fixture.isDeleted {

			_, err := db.ExecContext(
				ctx,
				`UPDATE diary_entries
                 SET deleted_at = CURRENT_TIMESTAMP(6)
                 WHERE id = ?`,
				fixture.id,
			)

			if err != nil {
				t.Fatal(err)
			}
		}
	}

	fromDate := time.Date(
		2026, 11, 1,
		0, 0, 0, 0,
		time.UTC,
	)

	toDate := time.Date(
		2026, 12, 1,
		0, 0, 0, 0,
		time.UTC,
	)

	// 6. Define diary authorization states.

	states := []struct {
		name         string
		isPrivate    bool
		isDeleted    bool
		revokeWriter bool
	}{
		{
			name: "shareable_diary",
		},
		{
			name:      "private_diary",
			isPrivate: true,
		},
		{
			name:         "revoked_writer",
			revokeWriter: true,
		},
		{
			name:      "deleted_diary",
			isDeleted: true,
		},
	}

	for _, state := range states {

		t.Run(state.name, func(t *testing.T) {

			// Restore the baseline before each state.

			_, err := db.ExecContext(
				t.Context(),
				`UPDATE diaries
                 SET is_private = ?,
                     deleted_at = NULL
                 WHERE id = ?`,
				state.isPrivate,
				diary.ID,
			)

			if err != nil {
				t.Fatal(err)
			}

			_, err = db.ExecContext(
				t.Context(),
				`DELETE FROM diary_access
                 WHERE diary_id = ?
                   AND user_id = ?`,
				diary.ID,
				writerID,
			)

			if err != nil {
				t.Fatal(err)
			}

			if !state.revokeWriter {

				_, err = db.ExecContext(
					t.Context(),
					`INSERT INTO diary_access (
                        diary_id,
                        user_id,
                        permission,
                        granted_by
                    ) VALUES (?, ?, ?, ?)`,
					diary.ID,
					writerID,
					"READ_WRITE",
					ownerID,
				)

				if err != nil {
					t.Fatal(err)
				}
			}

			if state.isDeleted {

				_, err = db.ExecContext(
					t.Context(),
					`UPDATE diaries
                     SET deleted_at = CURRENT_TIMESTAMP(6)
                     WHERE id = ?`,
					diary.ID,
				)

				if err != nil {
					t.Fatal(err)
				}
			}

			// 7. Test each actor.

			for _, username := range usernames {

				t.Run(username, func(t *testing.T) {

					actorID := userIDs[username]

					grant := grants[actorID]

					if state.revokeWriter &&
						actorID == writerID {

						grant = ""
					}

					authContext :=
						authorization.Context{
							ActorID: actorID,
							Diary: authorization.DiaryFacts{
								OwnerID:           ownerID,
								IsPrivate:         state.isPrivate,
								IsDeleted:         state.isDeleted,
								GrantedPermission: grant,
							},
						}

					wantDiaryAccess :=
						authorization.Authorize(
							authorization.ViewDiary,
							authContext,
						) == authorization.Allow

					wantEntryListAccess :=
						authorization.Authorize(
							authorization.ListEntries,
							authContext,
						) == authorization.Allow

					// 8. Verify individual diary lookup.

					diaryRow, err :=
						queries.GetAccessibleDiaryByID(
							t.Context(),
							diarydb.GetAccessibleDiaryByIDParams{
								DiaryID: diary.ID,
								UserID:  actorID,
							},
						)

					assertPolicyQueryResult(
						t,
						"GetAccessibleDiaryByID",
						err,
						wantDiaryAccess,
					)

					if err == nil && wantDiaryAccess {

						expectedPermission :=
							authorization.ResolvePermission(
								actorID,
								authContext.Diary,
							)

						actualPermission, err := effectivePermissionString(diaryRow.EffectivePermission)

						if err != nil {

							t.Fatal(err)

						}

						if actualPermission != string(expectedPermission) {

							t.Errorf(
								"expected permission %q, got %q",
								expectedPermission,
								diaryRow.EffectivePermission,
							)
						}
					}

					// 9. Verify diary listing.

					diaries, err :=
						queries.ListAccessibleDiaries(
							t.Context(),
							diarydb.ListAccessibleDiariesParams{
								UserID: actorID,
								Limit:  100,
								Offset: 0,
							},
						)

					if err != nil {
						t.Fatal(err)
					}

					foundDiary := false

					for _, row := range diaries {

						if row.ID != diary.ID {
							continue
						}

						foundDiary = true

						expectedPermission :=
							authorization.ResolvePermission(
								actorID,
								authContext.Diary,
							)

						actualPermission, err := effectivePermissionString(row.EffectivePermission)

						if err != nil {

							t.Fatal(err)

						}

						if actualPermission != string(expectedPermission) {

							t.Errorf(
								"listed diary permission: expected %q, got %q",
								expectedPermission,
								row.EffectivePermission,
							)
						}
					}

					if foundDiary != wantDiaryAccess {

						t.Errorf(
							"ListAccessibleDiaries: "+
								"expected %t, got %t",
							wantDiaryAccess,
							foundDiary,
						)
					}

					// 10. Verify parent diary lookup.

					_, err =
						queries.GetAccessibleDiaryForEntries(
							t.Context(),
							diarydb.GetAccessibleDiaryForEntriesParams{
								DiaryID: diary.ID,
								UserID:  actorID,
							},
						)

					assertPolicyQueryResult(
						t,
						"GetAccessibleDiaryForEntries",
						err,
						wantEntryListAccess,
					)

					// 11. Calculate expected visible entries
					// using the centralized Go policy.

					expectedIDs := make(map[int64]bool)

					for _, fixture := range fixtures {

						entryContext := authContext

						entryContext.Entry =
							&authorization.EntryFacts{
								OwnerID:   userIDs[fixture.username],
								IsPrivate: fixture.isPrivate,
								IsDeleted: fixture.isDeleted,
							}

						wantEntryAccess :=
							authorization.Authorize(
								authorization.ViewEntry,
								entryContext,
							) == authorization.Allow

						if wantEntryAccess {

							expectedIDs[fixture.id] = true
						}

						// Verify individual entry lookup.

						_, err :=
							queries.GetAccessibleDiaryEntry(
								t.Context(),
								diarydb.GetAccessibleDiaryEntryParams{
									EntryID: fixture.id,
									DiaryID: diary.ID,
									UserID:  actorID,
								},
							)

						assertPolicyQueryResult(
							t,
							fixture.name,
							err,
							wantEntryAccess,
						)
					}

					// 12. Query the count directly,
					// without prior repository authorization.

					count, err :=
						queries.CountAccessibleDiaryEntries(
							t.Context(),
							diarydb.CountAccessibleDiaryEntriesParams{
								DiaryID:  diary.ID,
								UserID:   actorID,
								FromDate: fromDate,
								ToDate:   toDate,
							},
						)

					if err != nil {
						t.Fatal(err)
					}

					if count != int64(len(expectedIDs)) {

						t.Errorf(
							"CountAccessibleDiaryEntries: "+
								"expected %d, got %d",
							len(expectedIDs),
							count,
						)
					}

					// 13. Query the entry list directly.

					entries, err :=
						queries.ListAccessibleDiaryEntries(
							t.Context(),
							diarydb.ListAccessibleDiaryEntriesParams{
								DiaryID:  diary.ID,
								UserID:   actorID,
								FromDate: fromDate,
								ToDate:   toDate,
								Limit:    100,
								Offset:   0,
							},
						)

					if err != nil {
						t.Fatal(err)
					}

					if len(entries) != len(expectedIDs) {

						t.Errorf(
							"expected %d entries, got %d",
							len(expectedIDs),
							len(entries),
						)
					}

					actualIDs := make(map[int64]bool)

					for _, entry := range entries {

						if !expectedIDs[entry.ID] {

							t.Errorf(
								"unauthorized entry returned: %d",
								entry.ID,
							)
						}

						if actualIDs[entry.ID] {

							t.Errorf(
								"duplicate entry returned: %d",
								entry.ID,
							)
						}

						actualIDs[entry.ID] = true
					}

					for id := range expectedIDs {

						if !actualIDs[id] {

							t.Errorf(
								"authorized entry missing: %d",
								id,
							)
						}
					}

					// 14. Verify that authorization is applied
					// before pagination.

					for offset := 0; offset <= len(entries); offset++ {

						page, err :=
							queries.ListAccessibleDiaryEntries(
								t.Context(),
								diarydb.ListAccessibleDiaryEntriesParams{
									DiaryID:  diary.ID,
									UserID:   actorID,
									FromDate: fromDate,
									ToDate:   toDate,
									Limit:    1,
									Offset:   int32(offset),
								},
							)

						if err != nil {
							t.Fatal(err)
						}

						// The page immediately after the final
						// visible entry must be empty.

						if offset == len(entries) {

							if len(page) != 0 {

								t.Errorf(
									"offset %d: expected empty page, got %d entries",
									offset,
									len(page),
								)
							}

							continue
						}

						if len(page) != 1 {

							t.Errorf(
								"offset %d: expected one entry, got %d",
								offset,
								len(page),
							)

							continue
						}

						if page[0].ID != entries[offset].ID {

							t.Errorf(
								"offset %d: expected entry %d, got %d",
								offset,
								entries[offset].ID,
								page[0].ID,
							)
						}

						if !expectedIDs[page[0].ID] {

							t.Errorf(
								"offset %d: unauthorized entry %d",
								offset,
								page[0].ID,
							)
						}
					}
				})
			}
		})
	}
}

func assertPolicyQueryResult(
	t *testing.T,
	queryName string,
	err error,
	expectedAccess bool,
) {

	t.Helper()

	if expectedAccess {

		if err != nil {

			t.Errorf(
				"%s: expected access, got %v",
				queryName,
				err,
			)
		}

		return
	}

	if !errors.Is(err, sql.ErrNoRows) {

		t.Errorf(
			"%s: expected sql.ErrNoRows, got %v",
			queryName,
			err,
		)
	}
}

func effectivePermissionString(value any) (string, error) {
	switch v := value.(type) {
	case string:
		return v, nil

	case []byte:
		return string(v), nil

	case sql.NullString:
		if v.Valid {
			return v.String, nil
		}

	case diarydb.DiaryAccessPermission:
		return string(v), nil
	}

	return "", fmt.Errorf(
		"unexpected effective permission: %v (type %T)",
		value,
		value,
	)
}
