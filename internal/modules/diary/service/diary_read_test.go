package service

import (
	"context"
	"errors"
	"testing"

	"diary-api/internal/modules/diary/domain"
)

type mockDiaryReader struct {
	findFunc func(
		context.Context,
		int64,
		int64,
	) (*domain.Diary, error)

	listFunc func(
		context.Context,
		int64,
		int32,
		int32,
	) ([]*domain.Diary, error)
}

func (m *mockDiaryReader) FindAccessibleByID(
	ctx context.Context,
	userID int64,
	diaryID int64,
) (*domain.Diary, error) {
	return m.findFunc(ctx, userID, diaryID)
}

func (m *mockDiaryReader) ListAccessible(
	ctx context.Context,
	userID int64,
	limit int32,
	offset int32,
) ([]*domain.Diary, error) {
	return m.listFunc(ctx, userID, limit, offset)
}

func TestGetDiaryByID(t *testing.T) {
	databaseError := errors.New("database failure")

	tests := []struct {
		name     string
		userID   int64
		diaryID  int64
		repoErr  error
		wantErr  error
		wantCall bool
	}{
		{
			name:     "successful_retrieval",
			userID:   42,
			diaryID:  100,
			wantCall: true,
		},
		{
			name:    "invalid_user",
			userID:  0,
			diaryID: 100,
			wantErr: domain.ErrInvalidOwner,
		},
		{
			name:    "invalid_diary_id",
			userID:  42,
			diaryID: 0,
			wantErr: domain.ErrInvalidDiaryID,
		},
		{
			name:    "negative_diary_id",
			userID:  42,
			diaryID: -1,
			wantErr: domain.ErrInvalidDiaryID,
		},
		{
			name:     "diary_not_found",
			userID:   42,
			diaryID:  100,
			repoErr:  domain.ErrDiaryNotFound,
			wantErr:  domain.ErrDiaryNotFound,
			wantCall: true,
		},
		{
			name:     "database_failure",
			userID:   42,
			diaryID:  100,
			repoErr:  databaseError,
			wantErr:  databaseError,
			wantCall: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			called := false

			repo := &mockDiaryReader{
				findFunc: func(
					ctx context.Context,
					userID int64,
					diaryID int64,
				) (*domain.Diary, error) {
					called = true

					if userID != tt.userID {
						t.Error("incorrect user ID")
					}

					if diaryID != tt.diaryID {
						t.Error("incorrect diary ID")
					}

					if tt.repoErr != nil {
						return nil, tt.repoErr
					}

					return &domain.Diary{
						ID:        diaryID,
						OwnerID:   userID,
						Name:      "My Diary",
						IsPrivate: true,
					}, nil
				},
			}

			svc := NewDiaryReadService(repo)

			result, err := svc.GetByID(
				t.Context(),
				tt.userID,
				tt.diaryID,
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
				if result != nil {
					t.Fatal("expected nil result")
				}

				return
			}

			if result == nil {
				t.Fatal("missing diary")
			}

			if result.ID != tt.diaryID {
				t.Error("incorrect result ID")
			}
		})
	}
}

func TestListDiaries(t *testing.T) {
	databaseError := errors.New("database failure")

	tests := []struct {
		name        string
		userID      int64
		limit       int32
		offset      int32
		repoCount   int
		repoErr     error
		wantErr     error
		wantCall    bool
		wantCount   int
		wantHasMore bool
	}{
		{
			name:     "empty_list",
			userID:   42,
			limit:    20,
			wantCall: true,
		},
		{
			name:      "partial_page",
			userID:    42,
			limit:     20,
			repoCount: 3,
			wantCount: 3,
			wantCall:  true,
		},
		{
			name:      "exact_page",
			userID:    42,
			limit:     3,
			repoCount: 3,
			wantCount: 3,
			wantCall:  true,
		},
		{
			name:        "additional_page_available",
			userID:      42,
			limit:       3,
			repoCount:   4,
			wantCount:   3,
			wantHasMore: true,
			wantCall:    true,
		},
		{
			name:      "nonzero_offset",
			userID:    42,
			limit:     5,
			offset:    10,
			repoCount: 2,
			wantCount: 2,
			wantCall:  true,
		},
		{
			name:        "maximum_limit",
			userID:      42,
			limit:       100,
			repoCount:   101,
			wantCount:   100,
			wantHasMore: true,
			wantCall:    true,
		},
		{
			name:    "invalid_user",
			userID:  0,
			limit:   20,
			wantErr: domain.ErrInvalidOwner,
		},
		{
			name:    "zero_limit",
			userID:  42,
			limit:   0,
			wantErr: domain.ErrInvalidPagination,
		},
		{
			name:    "negative_limit",
			userID:  42,
			limit:   -1,
			wantErr: domain.ErrInvalidPagination,
		},
		{
			name:    "limit_too_large",
			userID:  42,
			limit:   101,
			wantErr: domain.ErrInvalidPagination,
		},
		{
			name:    "negative_offset",
			userID:  42,
			limit:   20,
			offset:  -1,
			wantErr: domain.ErrInvalidPagination,
		},
		{
			name:     "database_failure",
			userID:   42,
			limit:    20,
			repoErr:  databaseError,
			wantErr:  databaseError,
			wantCall: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			called := false

			repo := &mockDiaryReader{
				listFunc: func(
					ctx context.Context,
					userID int64,
					limit int32,
					offset int32,
				) ([]*domain.Diary, error) {
					called = true

					if userID != tt.userID {
						t.Error("incorrect user ID")
					}

					if limit != tt.limit+1 {
						t.Errorf(
							"expected query limit %d, got %d",
							tt.limit+1,
							limit,
						)
					}

					if offset != tt.offset {
						t.Error("incorrect offset")
					}

					if tt.repoErr != nil {
						return nil, tt.repoErr
					}

					var diaries []*domain.Diary

					for i := 0; i < tt.repoCount; i++ {
						diaries = append(
							diaries,
							&domain.Diary{
								ID: int64(i + 1),
							},
						)
					}

					return diaries, nil
				},
			}

			svc := NewDiaryReadService(repo)

			page, err := svc.List(
				t.Context(),
				tt.userID,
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
					t.Fatal("expected nil page")
				}

				return
			}

			if page == nil {
				t.Fatal("missing page")
			}

			if page.Items == nil {
				t.Fatal("items must not be nil")
			}

			if len(page.Items) != tt.wantCount {
				t.Errorf(
					"expected %d items, got %d",
					tt.wantCount,
					len(page.Items),
				)
			}

			if page.HasMore != tt.wantHasMore {
				t.Error("incorrect hasMore value")
			}

			if page.Limit != tt.limit {
				t.Error("incorrect page limit")
			}

			if page.Offset != tt.offset {
				t.Error("incorrect page offset")
			}

			for i, diary := range page.Items {
				if diary.ID != int64(i+1) {
					t.Error("unexpected item order")
				}
			}
		})
	}
}
