package models

import (
	"database/sql"
	"errors"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/jmoiron/sqlx"
)

func newMockModelRepository(t *testing.T) (*ModelRepository, sqlmock.Sqlmock) {
	t.Helper()

	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("creating sqlmock: %v", err)
	}
	sqlxDB := sqlx.NewDb(db, "postgres")
	t.Cleanup(func() { _ = sqlxDB.Close() })
	return NewModelRepository(sqlxDB), mock
}

func TestModelRepositoryUpsert(t *testing.T) {
	repo, mock := newMockModelRepository(t)
	m := &Model{Name: "gemini-flash", Provider: "gemini", Instance: 1}

	mock.ExpectQuery(regexp.QuoteMeta(`INSERT INTO models (name, provider, instance) VALUES ($1, $2, $3) ON CONFLICT (name, provider, instance) DO UPDATE SET name = EXCLUDED.name RETURNING id`)).
		WithArgs("gemini-flash", "gemini", 1).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(42))

	id, err := repo.Upsert(m)
	if err != nil {
		t.Fatalf("Upsert: %v", err)
	}
	if id != 42 || m.ID != 42 {
		t.Fatalf("id = %d, m.ID = %d, want 42", id, m.ID)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}

func TestModelRepositoryDeleteExcept(t *testing.T) {
	t.Run("with IDs", func(t *testing.T) {
		repo, mock := newMockModelRepository(t)
		mock.ExpectExec(regexp.QuoteMeta(`DELETE FROM models WHERE id NOT IN ($1, $2)`)).
			WithArgs(3, 5).
			WillReturnResult(sqlmock.NewResult(0, 1))

		if err := repo.DeleteExcept([]int{3, 5}); err != nil {
			t.Fatalf("DeleteExcept: %v", err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatalf("unmet SQL expectations: %v", err)
		}
	})

	t.Run("without IDs deletes all models", func(t *testing.T) {
		repo, mock := newMockModelRepository(t)
		mock.ExpectExec(regexp.QuoteMeta(`DELETE FROM models`)).
			WillReturnResult(sqlmock.NewResult(0, 2))

		if err := repo.DeleteExcept(nil); err != nil {
			t.Fatalf("DeleteExcept: %v", err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatalf("unmet SQL expectations: %v", err)
		}
	})
}

func TestModelRepositoryFindByIDNotFound(t *testing.T) {
	repo, mock := newMockModelRepository(t)
	mock.ExpectQuery(`SELECT id, name, provider, instance FROM models WHERE id = \$1`).
		WithArgs(7).
		WillReturnError(sql.ErrNoRows)

	_, err := repo.FindByID(7)
	if !errors.Is(err, ErrModelNotFound) {
		t.Fatalf("error = %v, want ErrModelNotFound", err)
	}
}
