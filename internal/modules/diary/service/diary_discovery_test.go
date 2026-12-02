package service

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"diary-api/internal/modules/diary/authorization"
	"diary-api/internal/modules/diary/domain"
)

type mockDiaryDiscoveryReader struct {
	listFunc func(
		ctx context.Context,
		userID int64,
		criteria domain.DiaryDiscoveryCriteria,
	) ([]*domain.Diary, error)
}

func (m *mockDiaryDiscoveryReader) ListAccessibleFiltered(
	ctx context.Context,
	userID int64,
	criteria domain.DiaryDiscoveryCriteria,
) ([]*domain.Diary, error) {

	return m.listFunc(
		ctx,
		userID,
		criteria,
	)
}

func TestDiaryDiscoveryServiceList(t *testing.T) {

	databaseError := errors.New(
		"database unavailable",
	)

	ownerDiary := &domain.Diary{
		ID:                  3,
		OwnerID:             42,
		Name:                "Personal Diary",
		EffectivePermission: authorization.PermissionOwner,
	}

	writerDiary := &domain.Diary{
		ID:                  2,
		OwnerID:             15,
		Name:                "Family Diary",
		EffectivePermission: authorization.PermissionReadWrite,
	}

	readerDiary := &domain.Diary{
		ID:                  1,
		OwnerID:             27,
		Name:                "Travel Diary",
		EffectivePermission: authorization.PermissionRead,
	}

	tests := []struct {
		name     string
		userID   int64
		criteria domain.DiaryDiscoveryCriteria
		rows     []*domain.Diary
		repoErr  error
		wantErr  error
		wantCall bool
		wantIDs  []int64
		wantMore bool
	}{
		{
			name:   "all_accessible_diaries",
			userID: 42,
			criteria: domain.DiaryDiscoveryCriteria{
				Scope: domain.DiaryScopeAll,
				Limit: 20,
			},
			rows: []*domain.Diary{
				ownerDiary,
				writerDiary,
				readerDiary,
			},
			wantCall: true,
			wantIDs:  []int64{3, 2, 1},
		},
		{
			name:   "owned_diaries",
			userID: 42,
			criteria: domain.DiaryDiscoveryCriteria{
				Scope: domain.DiaryScopeOwned,
				Limit: 20,
			},
			rows: []*domain.Diary{
				ownerDiary,
			},
			wantCall: true,
			wantIDs:  []int64{3},
		},
		{
			name:   "shared_diaries",
			userID: 42,
			criteria: domain.DiaryDiscoveryCriteria{
				Scope: domain.DiaryScopeShared,
				Limit: 20,
			},
			rows: []*domain.Diary{
				writerDiary,
				readerDiary,
			},
			wantCall: true,
			wantIDs:  []int64{2, 1},
		},
		{
			name:   "read_permission_filter",
			userID: 42,
			criteria: domain.DiaryDiscoveryCriteria{
				Scope:      domain.DiaryScopeAll,
				Permission: authorization.PermissionRead,
				Limit:      20,
			},
			rows: []*domain.Diary{
				readerDiary,
			},
			wantCall: true,
			wantIDs:  []int64{1},
		},
		{
			name:   "read_write_permission_filter",
			userID: 42,
			criteria: domain.DiaryDiscoveryCriteria{
				Scope:      domain.DiaryScopeShared,
				Permission: authorization.PermissionReadWrite,
				Limit:      20,
			},
			rows: []*domain.Diary{
				writerDiary,
			},
			wantCall: true,
			wantIDs:  []int64{2},
		},
		{
			name:   "owner_permission_filter",
			userID: 42,
			criteria: domain.DiaryDiscoveryCriteria{
				Scope:      domain.DiaryScopeAll,
				Permission: authorization.PermissionOwner,
				Limit:      20,
			},
			rows: []*domain.Diary{
				ownerDiary,
			},
			wantCall: true,
			wantIDs:  []int64{3},
		},
		{
			name:   "additional_record_indicates_more",
			userID: 42,
			criteria: domain.DiaryDiscoveryCriteria{
				Scope: domain.DiaryScopeAll,
				Limit: 2,
			},
			rows: []*domain.Diary{
				ownerDiary,
				writerDiary,
				readerDiary,
			},
			wantCall: true,
			wantIDs:  []int64{3, 2},
			wantMore: true,
		},
		{
			name:   "exact_limit_has_no_more",
			userID: 42,
			criteria: domain.DiaryDiscoveryCriteria{
				Scope: domain.DiaryScopeShared,
				Limit: 2,
			},
			rows: []*domain.Diary{
				writerDiary,
				readerDiary,
			},
			wantCall: true,
			wantIDs:  []int64{2, 1},
		},
		{
			name:   "offset_is_preserved",
			userID: 42,
			criteria: domain.DiaryDiscoveryCriteria{
				Scope:  domain.DiaryScopeAll,
				Limit:  1,
				Offset: 2,
			},
			rows: []*domain.Diary{
				readerDiary,
			},
			wantCall: true,
			wantIDs:  []int64{1},
		},
		{
			name:   "empty_results",
			userID: 42,
			criteria: domain.DiaryDiscoveryCriteria{
				Scope: domain.DiaryScopeShared,
				Limit: 20,
			},
			rows:     nil,
			wantCall: true,
			wantIDs:  []int64{},
		},
		{
			name:   "incompatible_filters",
			userID: 42,
			criteria: domain.DiaryDiscoveryCriteria{
				Scope:      domain.DiaryScopeOwned,
				Permission: authorization.PermissionRead,
				Limit:      20,
			},
			rows:     nil,
			wantCall: true,
			wantIDs:  []int64{},
		},
		{
			name:   "maximum_limit",
			userID: 42,
			criteria: domain.DiaryDiscoveryCriteria{
				Scope: domain.DiaryScopeAll,
				Limit: 100,
			},
			rows:     nil,
			wantCall: true,
			wantIDs:  []int64{},
		},
		{
			name:   "invalid_user",
			userID: 0,
			criteria: domain.DiaryDiscoveryCriteria{
				Scope: domain.DiaryScopeAll,
				Limit: 20,
			},
			wantErr: domain.ErrInvalidOwner,
		},
		{
			name:   "invalid_scope",
			userID: 42,
			criteria: domain.DiaryDiscoveryCriteria{
				Scope: "public",
				Limit: 20,
			},
			wantErr: domain.ErrInvalidDiaryScope,
		},
		{
			name:   "invalid_permission",
			userID: 42,
			criteria: domain.DiaryDiscoveryCriteria{
				Scope:      domain.DiaryScopeAll,
				Permission: "ADMIN",
				Limit:      20,
			},
			wantErr: domain.ErrInvalidDiaryPermission,
		},
		{
			name:   "invalid_limit",
			userID: 42,
			criteria: domain.DiaryDiscoveryCriteria{
				Scope: domain.DiaryScopeAll,
				Limit: 101,
			},
			wantErr: domain.ErrInvalidPagination,
		},
		{
			name:   "invalid_offset",
			userID: 42,
			criteria: domain.DiaryDiscoveryCriteria{
				Scope:  domain.DiaryScopeAll,
				Limit:  20,
				Offset: -1,
			},
			wantErr: domain.ErrInvalidPagination,
		},
		{
			name:   "database_failure",
			userID: 42,
			criteria: domain.DiaryDiscoveryCriteria{
				Scope: domain.DiaryScopeAll,
				Limit: 20,
			},
			repoErr:  databaseError,
			wantErr:  databaseError,
			wantCall: true,
		},
	}

	for _, tt := range tests {

		t.Run(tt.name, func(t *testing.T) {

			called := false

			repository := &mockDiaryDiscoveryReader{

				listFunc: func(
					ctx context.Context,
					userID int64,
					criteria domain.DiaryDiscoveryCriteria,
				) ([]*domain.Diary, error) {

					called = true

					if userID != tt.userID {
						t.Errorf(
							"expected user ID %d, got %d",
							tt.userID,
							userID,
						)
					}

					expectedCriteria := tt.criteria
					expectedCriteria.Limit++

					if criteria != expectedCriteria {
						t.Errorf(
							"expected criteria %+v, got %+v",
							expectedCriteria,
							criteria,
						)
					}

					return tt.rows, tt.repoErr
				},
			}

			discoveryService :=
				NewDiaryDiscoveryService(repository)

			page, err := discoveryService.List(
				t.Context(),
				tt.userID,
				tt.criteria,
			)

			if called != tt.wantCall {
				t.Errorf(
					"expected repository called=%t, got %t",
					tt.wantCall,
					called,
				)
			}

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf(
					"expected error %v, got %v",
					tt.wantErr,
					err,
				)
			}

			if tt.wantErr != nil {

				if page != nil {
					t.Fatal("expected nil page on error")
				}

				return
			}

			if page == nil {
				t.Fatal("expected non-nil page")
			}

			if page.Items == nil {
				t.Fatal("items must not be nil")
			}

			if page.Limit != tt.criteria.Limit {
				t.Errorf(
					"expected limit %d, got %d",
					tt.criteria.Limit,
					page.Limit,
				)
			}

			if page.Offset != tt.criteria.Offset {
				t.Errorf(
					"expected offset %d, got %d",
					tt.criteria.Offset,
					page.Offset,
				)
			}

			if page.HasMore != tt.wantMore {
				t.Errorf(
					"expected hasMore=%t, got %t",
					tt.wantMore,
					page.HasMore,
				)
			}

			actualIDs := make(
				[]int64,
				0,
				len(page.Items),
			)

			for _, diary := range page.Items {
				actualIDs = append(
					actualIDs,
					diary.ID,
				)
			}

			if !reflect.DeepEqual(
				actualIDs,
				tt.wantIDs,
			) {
				t.Errorf(
					"expected diary IDs %v, got %v",
					tt.wantIDs,
					actualIDs,
				)
			}
		})
	}
}
