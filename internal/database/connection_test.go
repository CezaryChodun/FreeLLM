package database

import (
	"strings"
	"testing"

	"github.com/cezarychodun/freellms/internal/config"
)

func TestOpenRejectsUnsupportedDialect(t *testing.T) {
	_, err := Open(&config.DBConfig{Dialect: "mysql"})
	if err == nil {
		t.Fatal("expected error for unsupported dialect")
	}
	if !strings.Contains(err.Error(), "unsupported database dialect") {
		t.Fatalf("error = %q", err.Error())
	}
}

func TestLoadMigrationsAreSortedAndNonEmpty(t *testing.T) {
	migrations, err := loadMigrations()
	if err != nil {
		t.Fatalf("loadMigrations: %v", err)
	}
	for i, migration := range migrations {
		if migration.Name == "" || strings.TrimSpace(migration.SQL) == "" {
			t.Fatalf("migration %d is empty: %+v", i, migration)
		}
		if i > 0 && migration.Name <= migrations[i-1].Name {
			t.Fatalf("migrations are not sorted: %q after %q", migration.Name, migrations[i-1].Name)
		}
	}
	if !strings.Contains(migrations[len(migrations)-1].SQL, "CREATE UNIQUE INDEX") {
		t.Fatalf("latest migration does not create model uniqueness index: %s", migrations[len(migrations)-1].Name)
	}
}
