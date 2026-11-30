package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"diary-api/internal/modules/diary/domain"
)

type mockEntryReader struct {
	findFunc func(
		context.Context,
		int64,
		int64,
		int64,
	) (*domain.DiaryEntry, error)

	listFunc func(
		context.Context,
		int64,
		int64,
		domain.EntryFilter,
	) ([]*domain.DiaryEntry, int64, error)
}

func (m *mockEntryReader) FindByID(
	ctx context.Context,
	userID int64,
	diaryID int64,
	entryID int64,
) (*domain.DiaryEntry, error) {
	return m.findFunc(
		ctx,
		userID,
		diaryID,
		entryID,
	)
}

func (m *mockEntryReader) List(
	ctx context.Context,
	userID int64,
	diaryID int64,
	filter domain.EntryFilter,
) ([]*domain.DiaryEntry, int64, error) {
	return m.listFunc(
		ctx,
		userID,
		diaryID,
		filter,
	)
}

func TestGetEntryByID(t *testing.T) {
	databaseError := errors.New("database failure")

	tests := []struct {
		name     string
		userID   int64
		diaryID  int64
		entryID  int64
		repoErr  error
		wantErr  error
		wantCall bool
	}{
		{
			"success",
			7, 42, 100,
			nil, nil, true,
		},
		{
			"invalid_user",
			0, 42, 100,
			nil, domain.ErrInvalidOwner, false,
		},
		{
			"invalid_diary",
			7, 0, 100,
			nil, domain.ErrInvalidDiaryID, false,
		},
		{
			"invalid_entry",
			7, 42, 0,
			nil, domain.ErrInvalidEntryID, false,
		},
		{
			"not_found",
			7, 42, 100,
			domain.ErrEntryNotFound,
			domain.ErrEntryNotFound,
			true,
		},
		{
			"database_failure",
			7, 42, 100,
			databaseError,
			databaseError,
			true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			called := false

			repo := &mockEntryReader{
				findFunc: func(
					ctx context.Context,
					userID int64,
					diaryID int64,
					entryID int64,
				) (*domain.DiaryEntry, error) {
					called = true

					if userID != tt.userID ||
						diaryID != tt.diaryID ||
						entryID != tt.entryID {
						t.Error("incorrect request IDs")
					}

					if tt.repoErr != nil {
						return nil, tt.repoErr
					}

					return &domain.DiaryEntry{
						ID:      entryID,
						DiaryID: diaryID,
						OwnerID: userID,
					}, nil
				},
			}

			svc := NewEntryReadService(repo)

			result, err := svc.GetByID(
				t.Context(),
				tt.userID,
				tt.diaryID,
				tt.entryID,
			)

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf(
					"expected %v, got %v",
					tt.wantErr,
					err,
				)
			}

			if called != tt.wantCall {
				t.Error("unexpected repository call")
			}

			if tt.wantErr != nil {
				if result != nil {
					t.Error("expected nil result")
				}
				return
			}

			if result == nil || result.ID != tt.entryID {
				t.Error("incorrect entry")
			}
		})
	}
}

func TestListEntries(t *testing.T) {
	databaseError := errors.New("database failure")

	from := time.Date(
		2026, 11, 1,
		0, 0, 0, 0,
		time.UTC,
	)

	to := from.AddDate(0, 1, 0)

	tests := []struct {
		name      string
		page      int32
		size      int32
		total     int64
		wantPages int64
		wantNext  bool
		change    func(*domain.EntryFilter)
		repoErr   error
		wantErr   error
		wantCall  bool
	}{
		{
			name:      "first_page",
			page:      1,
			size:      20,
			total:     47,
			wantPages: 3,
			wantNext:  true,
			wantCall:  true,
		},
		{
			name:      "last_page",
			page:      3,
			size:      20,
			total:     47,
			wantPages: 3,
			wantCall:  true,
		},
		{
			name:      "exact_page_count",
			page:      1,
			size:      20,
			total:     40,
			wantPages: 2,
			wantNext:  true,
			wantCall:  true,
		},
		{
			name:     "empty_diary",
			page:     1,
			size:     20,
			wantCall: true,
		},
		{
			name:      "page_beyond_last",
			page:      5,
			size:      20,
			total:     47,
			wantPages: 3,
			wantCall:  true,
		},
		{
			name:    "invalid_page",
			page:    0,
			size:    20,
			wantErr: domain.ErrInvalidEntryPagination,
		},
		{
			name:    "invalid_size",
			page:    1,
			size:    0,
			wantErr: domain.ErrInvalidEntryPagination,
		},
		{
			name:    "size_too_large",
			page:    1,
			size:    101,
			wantErr: domain.ErrInvalidEntryPagination,
		},
		{
			name:    "page_too_large",
			page:    100001,
			size:    20,
			wantErr: domain.ErrInvalidEntryPagination,
		},
		{
			name: "valid_date_range",
			page: 1,
			size: 20,
			change: func(f *domain.EntryFilter) {
				f.From = &from
				f.To = &to
			},
			wantCall: true,
		},
		{
			name: "reversed_date_range",
			page: 1,
			size: 20,
			change: func(f *domain.EntryFilter) {
				f.From = &to
				f.To = &from
			},
			wantErr: domain.ErrInvalidEntryDateRange,
		},
		{
			name: "equal_date_boundaries",
			page: 1,
			size: 20,
			change: func(f *domain.EntryFilter) {
				f.From = &from
				f.To = &from
			},
			wantErr: domain.ErrInvalidEntryDateRange,
		},
		{
			name: "unsupported_date_precision",
			page: 1,
			size: 20,
			change: func(f *domain.EntryFilter) {
				value := from.Add(time.Nanosecond)
				f.From = &value
			},
			wantErr: domain.ErrInvalidEntryDateRange,
		},
		{
			name:     "inaccessible_diary",
			page:     1,
			size:     20,
			repoErr:  domain.ErrDiaryNotFound,
			wantErr:  domain.ErrDiaryNotFound,
			wantCall: true,
		},
		{
			name:     "database_failure",
			page:     1,
			size:     20,
			repoErr:  databaseError,
			wantErr:  databaseError,
			wantCall: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			filter := domain.EntryFilter{
				Page: tt.page,
				Size: tt.size,
			}

			if tt.change != nil {
				tt.change(&filter)
			}

			called := false

			repo := &mockEntryReader{
				listFunc: func(
					ctx context.Context,
					userID int64,
					diaryID int64,
					actual domain.EntryFilter,
				) ([]*domain.DiaryEntry, int64, error) {
					called = true

					if userID != 7 || diaryID != 42 {
						t.Error("incorrect request IDs")
					}

					if actual != filter {
						t.Error("incorrect filter")
					}

					if tt.repoErr != nil {
						return nil, 0, tt.repoErr
					}

					remaining := tt.total -
						int64((tt.page-1)*tt.size)

					if remaining < 0 {
						remaining = 0
					}

					if remaining > int64(tt.size) {
						remaining = int64(tt.size)
					}

					var items []*domain.DiaryEntry

					for i := int64(0); i < remaining; i++ {
						items = append(
							items,
							&domain.DiaryEntry{
								ID: i + 1,
							},
						)
					}

					return items, tt.total, nil
				},
			}

			svc := NewEntryReadService(repo)

			result, err := svc.List(
				t.Context(),
				7,
				42,
				filter,
			)

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf(
					"expected %v, got %v",
					tt.wantErr,
					err,
				)
			}

			if called != tt.wantCall {
				t.Error("unexpected repository call")
			}

			if tt.wantErr != nil {
				if result != nil {
					t.Error("expected nil result")
				}
				return
			}

			if result == nil {
				t.Fatal("missing result")
			}

			if result.Items == nil {
				t.Error("items must not be nil")
			}

			if result.Page != tt.page ||
				result.Size != tt.size ||
				result.TotalItems != tt.total ||
				result.TotalPages != tt.wantPages ||
				result.HasNext != tt.wantNext {
				t.Errorf(
					"incorrect pagination: %+v",
					result,
				)
			}
		})
	}
}
