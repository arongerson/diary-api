package repository

import (
	"context"
	"database/sql"
	"diary-api/internal/modules/diary/domain"
	"diary-api/internal/modules/diary/dto"
	"errors"
	"fmt"
	"time"
)

type StatisticsRepository struct {
	db *sql.DB
}

func NewStatisticsRepository(
	db *sql.DB,
) *StatisticsRepository {

	return &StatisticsRepository{
		db: db,
	}
}

const accessibleDiaryPredicate = `
	d.deleted_at IS NULL
	AND (
		d.owner_id = ?
		OR (
			d.is_private = FALSE
			AND EXISTS (
				SELECT 1
				FROM diary_access da
				WHERE da.diary_id = d.id
				  AND da.user_id = ?
				  AND da.permission IN (
					  'READ',
					  'READ_WRITE'
				  )
			)
		)
	)
`

const visibleEntryPredicate = `
	e.deleted_at IS NULL
	AND (
		e.is_private = FALSE
		OR e.owner_id = ?
	)
`
const dashboardDiaryCountsSQL = `
	SELECT
		COUNT(CASE
			WHEN d.owner_id = ? THEN 1
		END),
		COUNT(CASE
			WHEN d.owner_id <> ? THEN 1
		END)
	FROM diaries d
	WHERE
` + accessibleDiaryPredicate

const dashboardEntryCountsSQL = `
	SELECT
		COUNT(*),
		COUNT(CASE
			WHEN e.created_at >= ?
			 AND e.created_at < ?
			THEN 1
		END)
	FROM diary_entries e
	JOIN diaries d ON d.id = e.diary_id
	WHERE e.owner_id = ?
	  AND
` + accessibleDiaryPredicate + `
	  AND
` + visibleEntryPredicate

const monthlyActivitySQL = `
	SELECT
		DATE_FORMAT(e.created_at, '%Y-%m'),
		COUNT(*)
	FROM diary_entries e
	JOIN diaries d ON d.id = e.diary_id
	WHERE e.owner_id = ?
	  AND e.created_at >= ?
	  AND e.created_at < ?
	  AND
` + accessibleDiaryPredicate + `
	  AND
` + visibleEntryPredicate + `
	GROUP BY DATE_FORMAT(e.created_at, '%Y-%m')
	ORDER BY DATE_FORMAT(e.created_at, '%Y-%m')
`

const recentEntriesSQL = `
	SELECT
		e.id,
		e.diary_id,
		d.name,
		e.title,
		e.created_at
	FROM diary_entries e
	JOIN diaries d ON d.id = e.diary_id
	WHERE
` + accessibleDiaryPredicate + `
	  AND
` + visibleEntryPredicate + `
	ORDER BY e.created_at DESC, e.id DESC
	LIMIT 5
`

func monthStart(value time.Time) time.Time {

	value = value.UTC()

	return time.Date(
		value.Year(),
		value.Month(),
		1,
		0,
		0,
		0,
		0,
		time.UTC,
	)
}

func (r *StatisticsRepository) GetDashboard(
	ctx context.Context,
	userID int64,
	now time.Time,
) (*dto.DashboardStatistics, error) {

	if userID <= 0 {
		return nil, domain.ErrInvalidOwner
	}

	currentMonth := monthStart(now)

	nextMonth := currentMonth.AddDate(0, 1, 0)

	firstMonth := currentMonth.AddDate(0, -5, 0)

	result := &dto.DashboardStatistics{
		MonthlyActivity: make(
			[]dto.MonthlyEntryCount,
			6,
		),

		RecentEntries: make(
			[]dto.RecentEntrySummary,
			0,
			5,
		),
	}

	for i := range result.MonthlyActivity {

		result.MonthlyActivity[i].Month =
			firstMonth.
				AddDate(0, i, 0).
				Format("2006-01")
	}

	tx, err := r.db.BeginTx(
		ctx,
		&sql.TxOptions{
			ReadOnly:  true,
			Isolation: sql.LevelRepeatableRead,
		},
	)

	if err != nil {
		return nil, fmt.Errorf(
			"begin dashboard statistics: %w",
			err,
		)
	}

	defer tx.Rollback()

	err = tx.QueryRowContext(
		ctx,
		dashboardDiaryCountsSQL,
		userID,
		userID,
		userID,
		userID,
	).Scan(
		&result.OwnedDiaries,
		&result.SharedDiaries,
	)

	if err != nil {
		return nil, fmt.Errorf(
			"count accessible diaries: %w",
			err,
		)
	}

	err = tx.QueryRowContext(
		ctx,
		dashboardEntryCountsSQL,
		currentMonth,
		nextMonth,
		userID,
		userID,
		userID,
		userID,
	).Scan(
		&result.TotalEntries,
		&result.EntriesThisMonth,
	)

	if err != nil {
		return nil, fmt.Errorf(
			"count personal entries: %w",
			err,
		)
	}

	if err := loadMonthlyActivity(
		ctx,
		tx,
		userID,
		firstMonth,
		nextMonth,
		result,
	); err != nil {

		return nil, err
	}

	if err := loadRecentEntries(
		ctx,
		tx,
		userID,
		result,
	); err != nil {

		return nil, err
	}

	if err := tx.Commit(); err != nil {

		return nil, fmt.Errorf(
			"commit dashboard statistics: %w",
			err,
		)
	}

	return result, nil
}

func loadMonthlyActivity(
	ctx context.Context,
	tx *sql.Tx,
	userID int64,
	firstMonth time.Time,
	nextMonth time.Time,
	result *dto.DashboardStatistics,
) error {

	rows, err := tx.QueryContext(
		ctx,
		monthlyActivitySQL,
		userID,
		firstMonth,
		nextMonth,
		userID,
		userID,
		userID,
	)

	if err != nil {

		return fmt.Errorf(
			"query monthly activity: %w",
			err,
		)
	}

	defer rows.Close()

	counts := make(map[string]int64, 6)

	for rows.Next() {

		var month string

		var count int64

		if err := rows.Scan(
			&month,
			&count,
		); err != nil {

			return fmt.Errorf(
				"scan monthly activity: %w",
				err,
			)
		}

		counts[month] = count
	}

	if err := rows.Err(); err != nil {

		return fmt.Errorf(
			"iterate monthly activity: %w",
			err,
		)
	}

	for i := range result.MonthlyActivity {

		month := result.MonthlyActivity[i].Month

		result.MonthlyActivity[i].Count =
			counts[month]
	}

	return nil
}

func loadRecentEntries(
	ctx context.Context,
	tx *sql.Tx,
	userID int64,
	result *dto.DashboardStatistics,
) error {

	rows, err := tx.QueryContext(
		ctx,
		recentEntriesSQL,
		userID,
		userID,
		userID,
	)

	if err != nil {

		return fmt.Errorf(
			"query recent entries: %w",
			err,
		)
	}

	defer rows.Close()

	for rows.Next() {

		var entry dto.RecentEntrySummary

		if err := rows.Scan(
			&entry.ID,
			&entry.DiaryID,
			&entry.DiaryName,
			&entry.Title,
			&entry.CreatedAt,
		); err != nil {

			return fmt.Errorf(
				"scan recent entry: %w",
				err,
			)
		}

		entry.CreatedAt = entry.CreatedAt.UTC()

		result.RecentEntries = append(
			result.RecentEntries,
			entry,
		)
	}

	if err := rows.Err(); err != nil {

		return fmt.Errorf(
			"iterate recent entries: %w",
			err,
		)
	}

	return nil
}

const diaryStatisticsSQL = `
	SELECT
		d.id,
		COUNT(e.id),
		COUNT(CASE
			WHEN e.created_at >= ?
			 AND e.created_at < ?
			THEN 1
		END),
		MIN(e.occurred_at),
		MAX(e.occurred_at)
	FROM diaries d
	LEFT JOIN diary_entries e
		ON e.diary_id = d.id
		AND
` + visibleEntryPredicate + `
	WHERE d.id = ?
	  AND
` + accessibleDiaryPredicate + `
	GROUP BY d.id
`

func (r *StatisticsRepository) GetDiary(
	ctx context.Context,
	userID int64,
	diaryID int64,
	now time.Time,
) (*dto.DiaryStatistics, error) {

	if userID <= 0 {
		return nil, domain.ErrInvalidOwner
	}

	if diaryID <= 0 {
		return nil, domain.ErrInvalidDiaryID
	}

	currentMonth := monthStart(now)

	nextMonth := currentMonth.AddDate(0, 1, 0)

	var result dto.DiaryStatistics

	var firstEntry sql.NullTime

	var latestEntry sql.NullTime

	err := r.db.QueryRowContext(
		ctx,
		diaryStatisticsSQL,
		currentMonth,
		nextMonth,
		userID,
		diaryID,
		userID,
		userID,
	).Scan(
		&result.DiaryID,
		&result.TotalEntries,
		&result.EntriesThisMonth,
		&firstEntry,
		&latestEntry,
	)

	if errors.Is(err, sql.ErrNoRows) {

		return nil, domain.ErrDiaryNotFound
	}

	if err != nil {

		return nil, fmt.Errorf(
			"query diary statistics: %w",
			err,
		)
	}

	if firstEntry.Valid {

		value := firstEntry.Time.UTC()

		result.FirstEntryAt = &value
	}

	if latestEntry.Valid {

		value := latestEntry.Time.UTC()

		result.LatestEntryAt = &value
	}

	return &result, nil
}
