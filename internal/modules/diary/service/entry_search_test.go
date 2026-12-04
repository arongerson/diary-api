package service

import (
	"context"
	"errors"
	"testing"

	"diary-api/internal/modules/diary/domain"
)

type entrySearcherStub struct {
	items    []*domain.EntrySearchResult
	err      error
	called   bool
	userID   int64
	criteria domain.EntrySearchCriteria
}

func (s *entrySearcherStub) Search(
	ctx context.Context,
	userID int64,
	criteria domain.EntrySearchCriteria,
) ([]*domain.EntrySearchResult, error) {

	s.called = true
	s.userID = userID
	s.criteria = criteria

	return s.items, s.err
}

func TestEntrySearchService(t *testing.T) {

	t.Run("successful_search_with_more_results", func(t *testing.T) {

		repo := &entrySearcherStub{
			items: []*domain.EntrySearchResult{
				{ID: 1},
				{ID: 2},
				{ID: 3},
			},
		}

		svc := NewEntrySearchService(repo)

		page, err := svc.Search(
			t.Context(),
			42,
			domain.EntrySearchCriteria{
				Query:  " Florida ",
				Limit:  2,
				Offset: 5,
			},
		)

		if err != nil {
			t.Fatal(err)
		}

		if len(page.Items) != 2 {
			t.Fatalf(
				"expected 2 items, got %d",
				len(page.Items),
			)
		}

		if !page.HasMore {
			t.Error("expected HasMore to be true")
		}

		if page.Limit != 2 || page.Offset != 5 {
			t.Errorf("unexpected pagination: %+v", page)
		}

		if repo.userID != 42 {
			t.Errorf("unexpected user ID: %d", repo.userID)
		}

		if repo.criteria.Limit != 3 {
			t.Errorf(
				"expected repository limit 3, got %d",
				repo.criteria.Limit,
			)
		}

		if repo.criteria.Query != "Florida" {
			t.Error("expected normalized query")
		}

		if repo.criteria.Sort != domain.SearchSortRelevance {
			t.Error("expected relevance sorting")
		}
	})

	t.Run("final_page", func(t *testing.T) {

		repo := &entrySearcherStub{
			items: []*domain.EntrySearchResult{
				{ID: 1},
				{ID: 2},
			},
		}

		svc := NewEntrySearchService(repo)

		page, err := svc.Search(
			t.Context(),
			42,
			domain.EntrySearchCriteria{
				Query: "Florida",
				Limit: 2,
			},
		)

		if err != nil {
			t.Fatal(err)
		}

		if page.HasMore {
			t.Error("expected HasMore to be false")
		}

		if len(page.Items) != 2 {
			t.Error("expected both results")
		}
	})

	t.Run("empty_results", func(t *testing.T) {

		repo := &entrySearcherStub{}

		svc := NewEntrySearchService(repo)

		page, err := svc.Search(
			t.Context(),
			42,
			domain.EntrySearchCriteria{
				Query: "Florida",
				Limit: 20,
			},
		)

		if err != nil {
			t.Fatal(err)
		}

		if page.Items == nil {
			t.Fatal("expected non-nil items")
		}

		if len(page.Items) != 0 || page.HasMore {
			t.Error("expected an empty final page")
		}
	})

	t.Run("invalid_user", func(t *testing.T) {

		repo := &entrySearcherStub{}

		svc := NewEntrySearchService(repo)

		_, err := svc.Search(
			t.Context(),
			0,
			domain.EntrySearchCriteria{
				Query: "Florida",
				Limit: 20,
			},
		)

		if !errors.Is(err, domain.ErrInvalidOwner) {
			t.Fatalf("unexpected error: %v", err)
		}

		if repo.called {
			t.Error("repository must not be called")
		}
	})

	t.Run("missing_search_criteria", func(t *testing.T) {

		repo := &entrySearcherStub{}

		svc := NewEntrySearchService(repo)

		_, err := svc.Search(
			t.Context(),
			42,
			domain.EntrySearchCriteria{
				Limit: 20,
			},
		)

		if !errors.Is(err, domain.ErrInvalidSearchCriteria) {
			t.Fatalf("unexpected error: %v", err)
		}

		if repo.called {
			t.Error("repository must not be called")
		}
	})

	t.Run("repository_failure", func(t *testing.T) {

		expectedErr := errors.New("database unavailable")

		repo := &entrySearcherStub{
			err: expectedErr,
		}

		svc := NewEntrySearchService(repo)

		page, err := svc.Search(
			t.Context(),
			42,
			domain.EntrySearchCriteria{
				Query: "Florida",
				Limit: 20,
			},
		)

		if !errors.Is(err, expectedErr) {
			t.Fatalf("unexpected error: %v", err)
		}

		if page != nil {
			t.Error("expected nil page on failure")
		}
	})
}
