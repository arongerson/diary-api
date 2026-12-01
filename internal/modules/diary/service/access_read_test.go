package service

import (
	"context"
	"errors"
	"testing"

	"diary-api/internal/modules/diary/domain"
)

type mockAccessReader struct {
	listFunc func(
		context.Context,
		int64,
		int64,
		int32,
		int32,
	) ([]*domain.DiaryCollaborator, error)
}

func (m *mockAccessReader) List(
	ctx context.Context,
	actorID int64,
	diaryID int64,
	limit int32,
	offset int32,
) ([]*domain.DiaryCollaborator, error) {
	return m.listFunc(
		ctx,
		actorID,
		diaryID,
		limit,
		offset,
	)
}

func TestListDiaryCollaborators(t *testing.T) {
	databaseError := errors.New("database failure")

	tests := []struct {
		name      string
		actorID   int64
		diaryID   int64
		limit     int32
		offset    int32
		rowCount  int
		repoErr   error
		wantErr   error
		wantCall  bool
		wantItems int
		wantMore  bool
	}{
		{
			name:      "successful_listing",
			actorID:   5,
			diaryID:   42,
			limit:     20,
			rowCount:  3,
			wantCall:  true,
			wantItems: 3,
		},
		{
			name:     "empty_listing",
			actorID:  5,
			diaryID:  42,
			limit:    20,
			wantCall: true,
		},
		{
			name:      "additional_page_exists",
			actorID:   5,
			diaryID:   42,
			limit:     2,
			rowCount:  3,
			wantCall:  true,
			wantItems: 2,
			wantMore:  true,
		},
		{
			name:      "exact_page_size",
			actorID:   5,
			diaryID:   42,
			limit:     2,
			rowCount:  2,
			wantCall:  true,
			wantItems: 2,
		},
		{
			name:      "nonzero_offset",
			actorID:   5,
			diaryID:   42,
			limit:     20,
			offset:    40,
			rowCount:  1,
			wantCall:  true,
			wantItems: 1,
		},
		{
			name:      "maximum_limit",
			actorID:   5,
			diaryID:   42,
			limit:     100,
			rowCount:  101,
			wantCall:  true,
			wantItems: 100,
			wantMore:  true,
		},
		{
			name:    "invalid_actor",
			diaryID: 42,
			limit:   20,
			wantErr: domain.ErrInvalidOwner,
		},
		{
			name:    "invalid_diary",
			actorID: 5,
			limit:   20,
			wantErr: domain.ErrInvalidDiaryID,
		},
		{
			name:    "zero_limit",
			actorID: 5,
			diaryID: 42,
			wantErr: domain.ErrInvalidPagination,
		},
		{
			name:    "negative_limit",
			actorID: 5,
			diaryID: 42,
			limit:   -1,
			wantErr: domain.ErrInvalidPagination,
		},
		{
			name:    "excessive_limit",
			actorID: 5,
			diaryID: 42,
			limit:   101,
			wantErr: domain.ErrInvalidPagination,
		},
		{
			name:    "negative_offset",
			actorID: 5,
			diaryID: 42,
			limit:   20,
			offset:  -1,
			wantErr: domain.ErrInvalidPagination,
		},
		{
			name:     "diary_not_found",
			actorID:  5,
			diaryID:  42,
			limit:    20,
			repoErr:  domain.ErrDiaryNotFound,
			wantErr:  domain.ErrDiaryNotFound,
			wantCall: true,
		},
		{
			name:     "forbidden",
			actorID:  5,
			diaryID:  42,
			limit:    20,
			repoErr:  domain.ErrAccessManagementForbidden,
			wantErr:  domain.ErrAccessManagementForbidden,
			wantCall: true,
		},
		{
			name:     "database_failure",
			actorID:  5,
			diaryID:  42,
			limit:    20,
			repoErr:  databaseError,
			wantErr:  databaseError,
			wantCall: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			called := false

			repo := &mockAccessReader{
				listFunc: func(
					ctx context.Context,
					actorID int64,
					diaryID int64,
					limit int32,
					offset int32,
				) ([]*domain.DiaryCollaborator, error) {

					called = true

					if actorID != tt.actorID ||
						diaryID != tt.diaryID ||
						limit != tt.limit+1 ||
						offset != tt.offset {

						t.Error(
							"incorrect repository arguments",
						)
					}

					if tt.repoErr != nil {
						return nil, tt.repoErr
					}

					// Intentionally return nil for
					// empty results.

					var rows []*domain.DiaryCollaborator

					for i := 0; i < tt.rowCount; i++ {
						rows = append(
							rows,
							&domain.DiaryCollaborator{
								DiaryAccess: domain.DiaryAccess{
									DiaryID:    diaryID,
									UserID:     int64(i + 10),
									Permission: domain.PermissionRead,
									GrantedBy:  actorID,
								},
								Username: "collaborator",
							},
						)
					}

					return rows, nil
				},
			}

			svc := NewAccessReadService(repo)

			page, err := svc.List(
				t.Context(),
				tt.actorID,
				tt.diaryID,
				tt.limit,
				tt.offset,
			)

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf(
					"expected error %v, got %v",
					tt.wantErr,
					err,
				)
			}

			if called != tt.wantCall {
				t.Error("unexpected repository call")
			}

			if tt.wantErr != nil {
				if page != nil {
					t.Error("expected nil page")
				}

				return
			}

			if page == nil {
				t.Fatal("expected a page")
			}

			if page.Items == nil {
				t.Error("items must not be nil")
			}

			if len(page.Items) != tt.wantItems {
				t.Errorf(
					"expected %d items, got %d",
					tt.wantItems,
					len(page.Items),
				)
			}

			if page.HasMore != tt.wantMore {
				t.Errorf(
					"expected hasMore=%v, got %v",
					tt.wantMore,
					page.HasMore,
				)
			}

			if page.Limit != tt.limit ||
				page.Offset != tt.offset {

				t.Error("incorrect pagination metadata")
			}

			for i, item := range page.Items {
				if item.UserID != int64(i+10) {
					t.Error("incorrect item ordering")
				}
			}
		})
	}
}
