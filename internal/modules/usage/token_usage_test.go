package usage

import (
	"database/sql"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/jmoiron/sqlx"
)

var selectResourcesQuery = regexp.QuoteMeta(`SELECT model_id, input_tokens_per_minute, output_tokens_per_minute, requests_per_minute, requests_per_day, last_used FROM usage_tracking WHERE model_id = $1`)

func newMockRepository(t *testing.T, now time.Time) (*ModelResourcesRepository, sqlmock.Sqlmock) {
	t.Helper()

	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("creating sqlmock: %v", err)
	}
	sqlxDB := sqlx.NewDb(db, "postgres")
	repo := NewModelResourcesRepository(sqlxDB)
	repo.now = func() time.Time { return now }
	t.Cleanup(func() { _ = sqlxDB.Close() })

	return repo, mock
}

func resourceRows(lastUsed time.Time, input, output, rpm, rpd int) *sqlmock.Rows {
	return sqlmock.NewRows([]string{
		"model_id",
		"input_tokens_per_minute",
		"output_tokens_per_minute",
		"requests_per_minute",
		"requests_per_day",
		"last_used",
	}).AddRow(10, input, output, rpm, rpd, lastUsed)
}

func TestModelResourcesNormalize(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 5, 30, 0, time.UTC)

	t.Run("same minute and day keeps all counters", func(t *testing.T) {
		r := ModelResources{
			InputTokensPerMinute:  100,
			OutputTokensPerMinute: 50,
			RequestsPerMinute:     3,
			RequestsPerDay:        20,
			LastUsed:              now.Add(-20 * time.Second),
		}
		r.RefreshUsageWindow(now)
		if r.InputTokensPerMinute != 100 || r.OutputTokensPerMinute != 50 || r.RequestsPerMinute != 3 || r.RequestsPerDay != 20 {
			t.Fatalf("counters unexpectedly reset: %+v", r)
		}
	})

	t.Run("different minute resets only minute counters", func(t *testing.T) {
		r := ModelResources{
			InputTokensPerMinute:  100,
			OutputTokensPerMinute: 50,
			RequestsPerMinute:     3,
			RequestsPerDay:        20,
			LastUsed:              now.Add(-2 * time.Minute),
		}
		r.RefreshUsageWindow(now)
		if r.InputTokensPerMinute != 0 || r.OutputTokensPerMinute != 0 || r.RequestsPerMinute != 0 {
			t.Fatalf("minute counters were not reset: %+v", r)
		}
		if r.RequestsPerDay != 20 {
			t.Fatalf("day counter was unexpectedly reset: %+v", r)
		}
	})

	t.Run("different day resets all counters", func(t *testing.T) {
		r := ModelResources{
			InputTokensPerMinute:  100,
			OutputTokensPerMinute: 50,
			RequestsPerMinute:     3,
			RequestsPerDay:        20,
			LastUsed:              now.Add(-24 * time.Hour),
		}
		r.RefreshUsageWindow(now)
		if r.InputTokensPerMinute != 0 || r.OutputTokensPerMinute != 0 || r.RequestsPerMinute != 0 || r.RequestsPerDay != 0 {
			t.Fatalf("counters were not reset across days: %+v", r)
		}
	})

	t.Run("nil receiver is safe", func(t *testing.T) {
		var r *ModelResources
		r.RefreshUsageWindow(now)
	})
}

func TestIncrementRequestCountCreatesResource(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 5, 30, 0, time.UTC)
	repo, mock := newMockRepository(t, now)

	mock.ExpectQuery(selectResourcesQuery).WithArgs(10).WillReturnError(sql.ErrNoRows)
	mock.ExpectExec("INSERT INTO usage_tracking").
		WithArgs(10, 0, 0, 1, 1, sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, 1))

	if err := repo.IncrementRequestCount(10); err != nil {
		t.Fatalf("IncrementRequestCount: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}

func TestIncrementRequestCountSameMinute(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 5, 30, 0, time.UTC)
	repo, mock := newMockRepository(t, now)

	mock.ExpectQuery(selectResourcesQuery).WithArgs(10).
		WillReturnRows(resourceRows(now.Add(-10*time.Second), 100, 50, 2, 5))
	mock.ExpectExec("UPDATE usage_tracking").
		WithArgs(100, 50, 3, 6, sqlmock.AnyArg(), 10).
		WillReturnResult(sqlmock.NewResult(0, 1))

	if err := repo.IncrementRequestCount(10); err != nil {
		t.Fatalf("IncrementRequestCount: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}

func TestIncrementRequestCountResetsMinuteWindow(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 5, 30, 0, time.UTC)
	repo, mock := newMockRepository(t, now)

	mock.ExpectQuery(selectResourcesQuery).WithArgs(10).
		WillReturnRows(resourceRows(now.Add(-2*time.Minute), 100, 50, 5, 5))
	mock.ExpectExec("UPDATE usage_tracking").
		WithArgs(0, 0, 1, 6, sqlmock.AnyArg(), 10).
		WillReturnResult(sqlmock.NewResult(0, 1))

	if err := repo.IncrementRequestCount(10); err != nil {
		t.Fatalf("IncrementRequestCount: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}

func TestIncrementRequestCountResetsDayWindow(t *testing.T) {
	now := time.Date(2026, 12, 28, 0, 5, 30, 0, time.UTC)
	repo, mock := newMockRepository(t, now)

	mock.ExpectQuery(selectResourcesQuery).WithArgs(10).
		WillReturnRows(resourceRows(now.Add(-time.Hour), 100, 50, 5, 10))
	mock.ExpectExec("UPDATE usage_tracking").
		WithArgs(0, 0, 1, 1, sqlmock.AnyArg(), 10).
		WillReturnResult(sqlmock.NewResult(0, 1))

	if err := repo.IncrementRequestCount(10); err != nil {
		t.Fatalf("IncrementRequestCount: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}

func TestAddTokenUsageWithoutTimestampUsesCurrentTime(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 5, 30, 0, time.UTC)
	repo, mock := newMockRepository(t, now)

	mock.ExpectQuery(selectResourcesQuery).WithArgs(10).WillReturnError(sql.ErrNoRows)
	mock.ExpectExec("INSERT INTO usage_tracking").
		WithArgs(10, 12, 34, 0, 0, now).
		WillReturnResult(sqlmock.NewResult(0, 1))

	if err := repo.AddTokenUsage(10, 12, 34, 0); err != nil {
		t.Fatalf("AddTokenUsage: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}

func TestAddTokenUsageAddsToSameMinute(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 5, 30, 0, time.UTC)
	repo, mock := newMockRepository(t, now)

	mock.ExpectQuery(selectResourcesQuery).WithArgs(10).
		WillReturnRows(resourceRows(now.Add(-10*time.Second), 5, 6, 2, 3))
	mock.ExpectExec("UPDATE usage_tracking").
		WithArgs(15, 20, 2, 3, now, 10).
		WillReturnResult(sqlmock.NewResult(0, 1))

	if err := repo.AddTokenUsage(10, 10, 14, int(now.Unix())); err != nil {
		t.Fatalf("AddTokenUsage: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}

func TestAddTokenUsageResetsExpiredMinuteWindow(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 5, 10, 0, time.UTC)
	previous := time.Date(2026, 12, 28, 12, 4, 50, 0, time.UTC)
	repo, mock := newMockRepository(t, previous)

	mock.ExpectQuery(selectResourcesQuery).WithArgs(10).
		WillReturnRows(resourceRows(previous, 100, 50, 5, 7))
	mock.ExpectExec("UPDATE usage_tracking").
		WithArgs(10, 20, 0, 7, now, 10).
		WillReturnResult(sqlmock.NewResult(0, 1))

	if err := repo.AddTokenUsage(10, 10, 20, int(now.Unix())); err != nil {
		t.Fatalf("AddTokenUsage: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}

func TestAddTokenUsageDoesNotMoveWindowBackwards(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 5, 10, 0, time.UTC)
	previousTimestamp := now.Add(-20 * time.Second)
	repo, mock := newMockRepository(t, now)

	mock.ExpectQuery(selectResourcesQuery).WithArgs(10).
		WillReturnRows(resourceRows(now, 100, 50, 2, 7))
	mock.ExpectExec("UPDATE usage_tracking").
		WithArgs(110, 60, 2, 7, now, 10).
		WillReturnResult(sqlmock.NewResult(0, 1))

	if err := repo.AddTokenUsage(10, 10, 10, int(previousTimestamp.Unix())); err != nil {
		t.Fatalf("AddTokenUsage: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}

func TestAddTokenUsageResetsExpiredDayWindow(t *testing.T) {
	previous := time.Date(2026, 12, 27, 23, 59, 50, 0, time.UTC)
	now := time.Date(2026, 12, 28, 0, 0, 10, 0, time.UTC)
	repo, mock := newMockRepository(t, previous)

	mock.ExpectQuery(selectResourcesQuery).WithArgs(10).
		WillReturnRows(resourceRows(previous, 100, 50, 5, 7))
	mock.ExpectExec("UPDATE usage_tracking").
		WithArgs(10, 20, 0, 0, now, 10).
		WillReturnResult(sqlmock.NewResult(0, 1))

	if err := repo.AddTokenUsage(10, 10, 20, int(now.Unix())); err != nil {
		t.Fatalf("AddTokenUsage: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}
