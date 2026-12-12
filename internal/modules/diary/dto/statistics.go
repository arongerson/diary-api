package dto

import "time"

type MonthlyEntryCount struct {
	Month string `json:"month"`
	Count int64  `json:"count"`
}

type RecentEntrySummary struct {
	ID        int64     `json:"id"`
	DiaryID   int64     `json:"diaryId"`
	DiaryName string    `json:"diaryName"`
	Title     string    `json:"title"`
	CreatedAt time.Time `json:"createdAt"`
}

type DashboardStatistics struct {
	OwnedDiaries     int64 `json:"ownedDiaries"`
	SharedDiaries    int64 `json:"sharedDiaries"`
	TotalEntries     int64 `json:"totalEntries"`
	EntriesThisMonth int64 `json:"entriesThisMonth"`

	MonthlyActivity []MonthlyEntryCount  `json:"monthlyActivity"`
	RecentEntries   []RecentEntrySummary `json:"recentEntries"`
}

type DiaryStatistics struct {
	DiaryID          int64      `json:"diaryId"`
	TotalEntries     int64      `json:"totalEntries"`
	EntriesThisMonth int64      `json:"entriesThisMonth"`
	FirstEntryAt     *time.Time `json:"firstEntryAt"`
	LatestEntryAt    *time.Time `json:"latestEntryAt"`
}
