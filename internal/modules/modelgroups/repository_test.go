package modelgroups

import (
	"errors"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/jmoiron/sqlx"
)

func newMockGroupRepository(t *testing.T) (*ModelGroupRepository, sqlmock.Sqlmock) {
	t.Helper()

	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("creating sqlmock: %v", err)
	}
	sqlxDB := sqlx.NewDb(db, "postgres")
	t.Cleanup(func() { _ = sqlxDB.Close() })
	return NewModelGroupRepository(sqlxDB), mock
}

func TestModelGroupRepositoryCreate(t *testing.T) {
	repo, mock := newMockGroupRepository(t)
	mock.ExpectQuery(`INSERT INTO model_groups`).
		WithArgs("fast").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(5))

	id, err := repo.Create("fast")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if id != 5 {
		t.Fatalf("id = %d, want 5", id)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}

func TestModelGroupRepositoryGroupExists(t *testing.T) {
	repo, mock := newMockGroupRepository(t)
	mock.ExpectQuery(`SELECT EXISTS\(SELECT 1 FROM model_groups WHERE name = \$1\)`).
		WithArgs("fast").
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))

	exists, err := repo.GroupExists("fast")
	if err != nil {
		t.Fatalf("GroupExists: %v", err)
	}
	if !exists {
		t.Fatal("exists = false, want true")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}

func TestModelGroupRepositoryFindModelsByGroupName(t *testing.T) {
	repo, mock := newMockGroupRepository(t)
	rows := sqlmock.NewRows([]string{"id", "name", "provider", "instance"}).
		AddRow(1, "model-a", "gemini", 1).
		AddRow(2, "openai/gpt-oss-120b", "groq", 1)
	mock.ExpectQuery(`SELECT m.id, m.name, m.provider, m.instance FROM models m`).
		WithArgs("fast").
		WillReturnRows(rows)

	result, err := repo.FindModelsByGroupName("fast")
	if err != nil {
		t.Fatalf("FindModelsByGroupName: %v", err)
	}
	if len(result) != 2 || result[1].Name != "openai/gpt-oss-120b" || result[1].Provider != "groq" {
		t.Fatalf("unexpected result: %+v", result)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}

func TestModelGroupRepositoryAddMemberAndListAndClear(t *testing.T) {
	repo, mock := newMockGroupRepository(t)

	mock.ExpectExec(`INSERT INTO model_group_members`).
		WithArgs(5, 7).
		WillReturnResult(sqlmock.NewResult(0, 1))
	if err := repo.AddMember(5, 7); err != nil {
		t.Fatalf("AddMember: %v", err)
	}

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, name FROM model_groups ORDER BY name`)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "name"}).AddRow(1, "fast").AddRow(2, "large"))
	groups, err := repo.ListAll()
	if err != nil {
		t.Fatalf("ListAll: %v", err)
	}
	if len(groups) != 2 || groups[0].Name != "fast" || groups[1].Name != "large" {
		t.Fatalf("unexpected groups: %+v", groups)
	}

	mock.ExpectExec(regexp.QuoteMeta(`DELETE FROM model_groups`)).
		WillReturnResult(sqlmock.NewResult(0, 2))
	if err := repo.Clear(); err != nil {
		t.Fatalf("Clear: %v", err)
	}

	mock.ExpectQuery(`SELECT EXISTS`).WillReturnError(errors.New("db error"))
	if _, err := repo.GroupExists("fast"); err == nil {
		t.Fatal("expected error")
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}
