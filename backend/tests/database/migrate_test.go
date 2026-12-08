package database_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/golang-migrate/migrate/v4"

	"xh_kit/backend/internal/database"
)

func TestMigrateRejectsInvalidConfiguration(t *testing.T) {
	for _, tc := range []struct {
		name, dsn, path, want string
	}{
		{"missing DSN", "", ".", "requires XH_MYSQL_DSN"},
		{"invalid DSN", "user:private-secret@invalid", ".", "invalid MySQL migration DSN"},
		{"missing database", "user:private-secret@tcp(localhost:3306)/", ".", "requires a database name"},
		{"missing directory", "user:p+%private-secret@tcp(localhost:3306)/kit", filepath.Join(t.TempDir(), "missing"), "open database migrations"},
		{"empty directory", "user:private-secret@tcp(localhost:3306)/kit", t.TempDir(), "no SQL migrations found"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := database.Migrate(context.Background(), tc.dsn, tc.path)
			if err == nil || !strings.Contains(err.Error(), tc.want) || strings.Contains(err.Error(), "private-secret") {
				t.Fatalf("expected safe configuration error %q, got %v", tc.want, err)
			}
		})
	}
}

func TestMigrateCanceled(t *testing.T) {
	path := t.TempDir()
	if err := os.WriteFile(filepath.Join(path, "000001_test.up.sql"), []byte("SELECT 1;"), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := database.Migrate(ctx, "user:password@tcp(127.0.0.1:1)/kit", path); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation before opening the connection: %v", err)
	}
}

func TestMigrateMySQL(t *testing.T) {
	dsn := os.Getenv("XH_TEST_DSN")
	if dsn == "" {
		t.Skip("set XH_TEST_DSN to disposable MySQL with CREATE/DROP DATABASE privileges")
	}
	cfg, err := mysql.ParseDSN(dsn)
	if err != nil {
		t.Fatal("invalid XH_TEST_DSN")
	}
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	name := fmt.Sprintf("kit_migrate_test_%d", time.Now().UnixNano())
	if _, err := db.Exec("CREATE DATABASE `" + name + "` CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_bin"); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := db.Exec("DROP DATABASE `" + name + "`"); err != nil {
			t.Error(err)
		}
	}()
	cfg.DBName = name
	ctx := context.Background()
	path := filepath.Join("..", "..", "migrations")
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs <- database.Migrate(ctx, cfg.FormatDSN(), path)
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("concurrent startup migration: %v", err)
		}
	}
	if err := database.Migrate(ctx, cfg.FormatDSN(), path); err != nil {
		t.Fatalf("repeat startup migration: %v", err)
	}
	target, err := sql.Open("mysql", cfg.FormatDSN())
	if err != nil {
		t.Fatal(err)
	}
	defer target.Close()
	var count, version int
	var dirty bool
	if err := target.QueryRow("SELECT COUNT(*) FROM ingredient").Scan(&count); err != nil || count != 17 {
		t.Fatalf("baseline dictionary: count=%d err=%v", count, err)
	}
	if err := target.QueryRow("SELECT version, dirty FROM schema_migrations").Scan(&version, &dirty); err != nil || version != 9 || dirty {
		t.Fatalf("migration state: version=%d dirty=%v err=%v", version, dirty, err)
	}
	failing := t.TempDir()
	entries, err := os.ReadDir(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		data, err := os.ReadFile(filepath.Join(path, entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(failing, entry.Name()), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(failing, "000010_failure.up.sql"), []byte("CREATE TABLE migration_probe (id INT); INSERT INTO migration_probe VALUES (1); INSERT INTO nonexistent_migration_table VALUES (1);"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := database.Migrate(ctx, cfg.FormatDSN(), failing); err == nil {
		t.Fatal("expected failed SQL to stop migration")
	}
	var dirtyErr migrate.ErrDirty
	if err := database.Migrate(ctx, cfg.FormatDSN(), failing); !errors.As(err, &dirtyErr) || dirtyErr.Version != 10 {
		t.Fatalf("expected dirty version 10 to block retry: %v", err)
	}
	if err := target.QueryRow("SELECT COUNT(*) FROM migration_probe").Scan(&count); err != nil || count != 1 {
		t.Fatalf("failed migration was replayed: count=%d err=%v", count, err)
	}
}

func TestMigrateR20MultiMealAndLegacyHistory(t *testing.T) {
	dsn := os.Getenv("XH_TEST_DSN")
	if dsn == "" {
		t.Skip("set XH_TEST_DSN to disposable MySQL with CREATE/DROP DATABASE privileges")
	}
	cfg, err := mysql.ParseDSN(dsn)
	if err != nil {
		t.Fatal("invalid XH_TEST_DSN")
	}
	admin, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()

	name := fmt.Sprintf("kit_r20_test_%d", time.Now().UnixNano())
	if _, err := admin.Exec("CREATE DATABASE `" + name + "` CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_bin"); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := admin.Exec("DROP DATABASE `" + name + "`"); err != nil {
			t.Error(err)
		}
	}()
	cfg.DBName = name
	ctx := context.Background()

	// Copy V1–V6 into a temp dir to simulate an existing database before V7.
	v6Dir := t.TempDir()
	migrationsDir := filepath.Join("..", "..", "migrations")
	entries, err := os.ReadDir(migrationsDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), "000007_") || strings.HasPrefix(entry.Name(), "000008_") || strings.HasPrefix(entry.Name(), "000009_") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(migrationsDir, entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(v6Dir, entry.Name()), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := database.Migrate(ctx, cfg.FormatDSN(), v6Dir); err != nil {
		t.Fatalf("migrate to V6: %v", err)
	}

	target, err := sql.Open("mysql", cfg.FormatDSN())
	if err != nil {
		t.Fatal(err)
	}
	defer target.Close()

	// Seed legacy V1–V6 rows: one household with a finished cook_run meal and an open meal.
	if _, err := target.Exec(`INSERT INTO app_user (id, wx_appid, wx_openid, nickname) VALUES (1, 'app', 'oid-1', '测试')`); err != nil {
		t.Fatal(err)
	}
	if _, err := target.Exec(`INSERT INTO household (id, name, owner_id) VALUES (10, '林家小灶', 1)`); err != nil {
		t.Fatal(err)
	}
	if _, err := target.Exec(`INSERT INTO household_member (household_id, user_id, display_name) VALUES (10, 1, '小林')`); err != nil {
		t.Fatal(err)
	}
	if _, err := target.Exec(`INSERT INTO recipe (id, household_id, name, category, difficulty, base_servings, created_by, specialty_user_id)
 VALUES (101, 10, '番茄炒蛋', '素菜', '简单', 3, 1, 1)`); err != nil {
		t.Fatal(err)
	}
	if _, err := target.Exec(`INSERT INTO recipe_step (recipe_id, step_no, instruction, heat, minutes) VALUES (101, 1, '快炒', '大火', 5)`); err != nil {
		t.Fatal(err)
	}
	// Closed historical meal at Shanghai 2026-11-28 18:30 (10:30 UTC -> dinner).
	if _, err := target.Exec(`INSERT INTO meal (id, household_id, service_date, target_at, diners, created_at, closed_at)
 VALUES (201, 10, '2026-11-28', '2026-11-28 10:30:00', 4, '2026-11-28 09:00:00', '2026-11-28 11:00:00')`); err != nil {
		t.Fatal(err)
	}
	if _, err := target.Exec(`INSERT INTO meal_dish (household_id, meal_id, recipe_id, added_by, position) VALUES (10, 201, 101, 1, 1)`); err != nil {
		t.Fatal(err)
	}
	if _, err := target.Exec(`INSERT INTO cook_run (id, household_id, meal_id, request_id, started_by, stove_count, diners, started_at, target_at, planned_end_at, state, elapsed_base_sec, ended_at)
 VALUES (301, 10, 201, UNHEX('00112233445566778899AABBCCDDEEFF'), 1, 2, 4, '2026-11-28 10:25:00', '2026-11-28 10:30:00', '2026-11-28 10:30:00', 'finished', 300, '2026-11-28 10:30:00')`); err != nil {
		t.Fatal(err)
	}
	if _, err := target.Exec(`INSERT INTO cook_run_dish (household_id, run_id, recipe_id, added_by, dish_name, specialty_name, lane_no)
 VALUES (10, 301, 101, 1, '番茄炒蛋', '小林', 1)`); err != nil {
		t.Fatal(err)
	}
	if _, err := target.Exec(`INSERT INTO cook_run_step (run_id, recipe_id, lane_no, step_no, start_sec, end_sec, instruction, heat)
 VALUES (301, 101, 1, 1, 0, 300, '快炒', '大火')`); err != nil {
		t.Fatal(err)
	}
	// Open legacy meal at Shanghai 2026-12-02 12:00 (04:00 UTC -> lunch).
	if _, err := target.Exec(`INSERT INTO meal (id, household_id, service_date, target_at, diners, created_at)
 VALUES (202, 10, '2026-12-02', '2026-12-02 04:00:00', 4, '2026-12-02 01:00:00')`); err != nil {
		t.Fatal(err)
	}
	if _, err := target.Exec(`INSERT INTO meal_dish (household_id, meal_id, recipe_id, added_by, position) VALUES (10, 202, 101, 1, 1)`); err != nil {
		t.Fatal(err)
	}

	// Upgrade to V7.
	if err := database.Migrate(ctx, cfg.FormatDSN(), migrationsDir); err != nil {
		t.Fatalf("upgrade to V7: %v", err)
	}

	var status, mealType string
	var hasCompleted bool
	if err := target.QueryRow("SELECT status, meal_type, completed_at IS NOT NULL FROM meal WHERE id = 201").Scan(&status, &mealType, &hasCompleted); err != nil {
		t.Fatal(err)
	}
	if status != "completed" || mealType != "dinner" || !hasCompleted {
		t.Fatalf("legacy finished meal mapped to status=%s type=%s completed=%v", status, mealType, hasCompleted)
	}
	if err := target.QueryRow("SELECT status, meal_type, completed_at IS NOT NULL FROM meal WHERE id = 202").Scan(&status, &mealType, &hasCompleted); err != nil {
		t.Fatal(err)
	}
	if status != "pending" || mealType != "lunch" || hasCompleted {
		t.Fatalf("legacy open meal mapped to status=%s type=%s completed=%v", status, mealType, hasCompleted)
	}

	// Household 10 already has pending lunch (202); add same-day pending dinner AND one shared draft.
	if _, err := target.Exec(`INSERT INTO meal (household_id, service_date, meal_type, status, diners) VALUES (10, '2026-12-02', 'dinner', 'pending', 4)`); err != nil {
		t.Fatalf("expected same-day pending dinner to succeed: %v", err)
	}
	if _, err := target.Exec(`INSERT INTO meal (household_id, status, meal_type, diners) VALUES (10, 'draft', 'dinner', 4)`); err != nil {
		t.Fatalf("expected first shared draft to succeed: %v", err)
	}
	// Second shared draft in the same household must be blocked by meal_one_draft.
	if _, err := target.Exec(`INSERT INTO meal (household_id, status, meal_type, diners) VALUES (10, 'draft', 'lunch', 4)`); err == nil {
		t.Fatal("expected second shared draft to be rejected")
	}
	// One personal kitchen per user is allowed alongside real families; a second is rejected.
	if _, err := target.Exec(`INSERT INTO household (name, owner_id, is_personal) VALUES ('我的小灶', 1, 1)`); err != nil {
		t.Fatalf("expected first personal kitchen to succeed: %v", err)
	}
	if _, err := target.Exec(`INSERT INTO household (name, owner_id, is_personal) VALUES ('第二个小灶', 1, 1)`); err == nil {
		t.Fatal("expected second personal kitchen for same user to be rejected")
	}
}
