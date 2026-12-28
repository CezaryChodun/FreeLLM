package ratelimits

import (
	"database/sql"
	"errors"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/jmoiron/sqlx"
)

func newMockRateLimitRepository(t *testing.T) (*RateLimitRepository, sqlmock.Sqlmock) {
	t.Helper()

	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("creating sqlmock: %v", err)
	}
	sqlxDB := sqlx.NewDb(db, "postgres")
	t.Cleanup(func() { _ = sqlxDB.Close() })
	return NewRateLimitRepository(sqlxDB), mock
}

func TestRateLimitRepositoryCreate(t *testing.T) {
	repo, mock := newMockRateLimitRepository(t)
	rl := &RateLimit{
		ModelName:             "gemini-flash",
		ModelProvider:         "gemini",
		InputTokensPerMinute:  1000,
		OutputTokensPerMinute: 0,
		RequestsPerMinute:     5,
		RequestsPerDay:        20,
	}

	mock.ExpectExec(`INSERT INTO rate_limits`).
		WithArgs("gemini-flash", "gemini", 1000, 0, 5, 20).
		WillReturnResult(sqlmock.NewResult(0, 1))

	if err := repo.Create(rl); err != nil {
		t.Fatalf("Create: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}

func TestRateLimitRepositoryFindByModel(t *testing.T) {
	t.Run("found", func(t *testing.T) {
		repo, mock := newMockRateLimitRepository(t)
		rows := sqlmock.NewRows([]string{
			"model_name", "model_provider", "input_tokens_per_minute", "output_tokens_per_minute", "requests_per_minute", "requests_per_day",
		}).AddRow("gemini-flash", "gemini", 1000, 0, 5, 20)
		mock.ExpectQuery(`SELECT \* FROM rate_limits WHERE model_name = \$1 AND model_provider = \$2`).
			WithArgs("gemini-flash", "gemini").
			WillReturnRows(rows)

		rl, err := repo.FindByModel("gemini-flash", "gemini")
		if err != nil {
			t.Fatalf("FindByModel: %v", err)
		}
		if rl.RequestsPerMinute != 5 || rl.RequestsPerDay != 20 || rl.InputTokensPerMinute != 1000 {
			t.Fatalf("unexpected rate limit: %+v", rl)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatalf("unmet SQL expectations: %v", err)
		}
	})

	t.Run("not found", func(t *testing.T) {
		repo, mock := newMockRateLimitRepository(t)
		mock.ExpectQuery(`SELECT \* FROM rate_limits`).
			WithArgs("missing", "gemini").
			WillReturnError(sql.ErrNoRows)

		_, err := repo.FindByModel("missing", "gemini")
		if !errors.Is(err, ErrRateLimitNotFound) {
			t.Fatalf("error = %v, want ErrRateLimitNotFound", err)
		}
	})

	t.Run("database error", func(t *testing.T) {
		repo, mock := newMockRateLimitRepository(t)
		mock.ExpectQuery(`SELECT \* FROM rate_limits`).
			WithArgs("gemini-flash", "gemini").
			WillReturnError(errors.New("db error"))

		if _, err := repo.FindByModel("gemini-flash", "gemini"); err == nil {
			t.Fatal("expected error")
		}
	})
}

func TestRateLimitRepositoryListAndClear(t *testing.T) {
	repo, mock := newMockRateLimitRepository(t)

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT * FROM rate_limits ORDER BY model_provider, model_name`)).
		WillReturnRows(sqlmock.NewRows([]string{
			"model_name", "model_provider", "input_tokens_per_minute", "output_tokens_per_minute", "requests_per_minute", "requests_per_day",
		}).AddRow("model-a", "gemini", 1000, 0, 5, 20))
	limits, err := repo.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(limits) != 1 || limits[0].ModelProvider != "gemini" {
		t.Fatalf("unexpected limits: %+v", limits)
	}

	mock.ExpectExec(regexp.QuoteMeta(`DELETE FROM rate_limits`)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	if err := repo.Clear(); err != nil {
		t.Fatalf("Clear: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}
