package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"diary-api/internal/modules/diary/domain"
	"diary-api/internal/modules/diary/dto"
)

type statisticsRepositoryStub struct {
	dashboard func(
		context.Context,
		int64,
		time.Time,
	) (*dto.DashboardStatistics, error)

	diary func(
		context.Context,
		int64,
		int64,
		time.Time,
	) (*dto.DiaryStatistics, error)
}

func (s *statisticsRepositoryStub) GetDashboard(
	ctx context.Context,
	userID int64,
	now time.Time,
) (*dto.DashboardStatistics, error) {

	return s.dashboard(ctx, userID, now)
}

func (s *statisticsRepositoryStub) GetDiary(
	ctx context.Context,
	userID int64,
	diaryID int64,
	now time.Time,
) (*dto.DiaryStatistics, error) {

	return s.diary(
		ctx,
		userID,
		diaryID,
		now,
	)
}

func TestStatisticsServiceDashboard(t *testing.T) {

	now := time.Date(
		2026, 12, 11,
		12, 0, 0, 0,
		time.UTC,
	)

	expected := &dto.DashboardStatistics{
		OwnedDiaries: 2,
		TotalEntries: 15,
	}

	repo := &statisticsRepositoryStub{

		dashboard: func(
			_ context.Context,
			userID int64,
			actualTime time.Time,
		) (*dto.DashboardStatistics, error) {

			if userID != 42 {
				t.Fatalf("unexpected user ID")
			}

			if !actualTime.Equal(now) {
				t.Fatalf("unexpected clock value")
			}

			return expected, nil
		},
	}

	svc := NewStatisticsService(repo)

	svc.now = func() time.Time {
		return now
	}

	result, err := svc.GetDashboard(
		context.Background(),
		42,
	)

	if err != nil {
		t.Fatal(err)
	}

	if result != expected {
		t.Fatal("unexpected statistics result")
	}
}

func TestStatisticsServiceDiary(t *testing.T) {

	expected := &dto.DiaryStatistics{
		DiaryID:      101,
		TotalEntries: 12,
	}

	repo := &statisticsRepositoryStub{

		diary: func(
			_ context.Context,
			userID int64,
			diaryID int64,
			_ time.Time,
		) (*dto.DiaryStatistics, error) {

			if userID != 42 || diaryID != 101 {
				t.Fatal("unexpected IDs")
			}

			return expected, nil
		},
	}

	svc := NewStatisticsService(repo)

	result, err := svc.GetDiary(
		context.Background(),
		42,
		101,
	)

	if err != nil {
		t.Fatal(err)
	}

	if result != expected {
		t.Fatal("unexpected statistics result")
	}
}

func TestStatisticsServiceInvalidIDs(
	t *testing.T,
) {

	svc := NewStatisticsService(
		&statisticsRepositoryStub{},
	)

	ctx := context.Background()

	_, err := svc.GetDashboard(ctx, 0)

	if !errors.Is(err, domain.ErrInvalidOwner) {

		t.Fatalf("unexpected error: %v", err)
	}

	_, err = svc.GetDiary(ctx, 0, 42)

	if !errors.Is(err, domain.ErrInvalidOwner) {

		t.Fatalf("unexpected error: %v", err)
	}

	_, err = svc.GetDiary(ctx, 1, 0)

	if !errors.Is(err, domain.ErrInvalidDiaryID) {

		t.Fatalf("unexpected error: %v", err)
	}
}

func TestStatisticsServiceRepositoryError(
	t *testing.T,
) {

	expected := errors.New(
		"database unavailable",
	)

	repo := &statisticsRepositoryStub{

		dashboard: func(
			context.Context,
			int64,
			time.Time,
		) (*dto.DashboardStatistics, error) {

			return nil, expected
		},

		diary: func(
			context.Context,
			int64,
			int64,
			time.Time,
		) (*dto.DiaryStatistics, error) {

			return nil, expected
		},
	}

	svc := NewStatisticsService(repo)

	ctx := context.Background()

	_, err := svc.GetDashboard(ctx, 1)

	if !errors.Is(err, expected) {

		t.Fatalf("unexpected error: %v", err)
	}

	_, err = svc.GetDiary(ctx, 1, 42)

	if !errors.Is(err, expected) {

		t.Fatalf("unexpected error: %v", err)
	}
}
