package app_test

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestStartupMigrationFailure(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(t.TempDir(), "app")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	build := exec.Command("go", "build", "-o", binary, "./cmd/app")
	build.Dir = root
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build app: %v\n%s", err, output)
	}
	var env []string
	for _, item := range os.Environ() {
		key, _, _ := strings.Cut(strings.ToUpper(item), "=")
		if strings.HasPrefix(key, "XH_") || strings.HasPrefix(key, "QINIU_") || strings.HasPrefix(key, "WECHAT_") || key == "IMAGE_STORAGE_PROVIDER" {
			continue
		}
		env = append(env, item)
	}
	for _, tc := range []struct {
		name, dsn, want string
		migrateOnly     bool
	}{
		{"automatic migration", "user:p+%private-secret@tcp(127.0.0.1:1)/kit", "open database migrations", false},
		{"invalid DSN", "private-secret", "invalid MySQL migration DSN", false},
		{"HTTP-only mode", "", "missing port in address", false},
		{"migration-only requires database", "", "requires XH_MYSQL_DSN", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			envFile := filepath.Join(dir, ".env")
			if err := os.WriteFile(envFile, nil, 0600); err != nil {
				t.Fatal(err)
			}
			// An invalid address ensures no HTTP server can start, including in HTTP-only mode.
			args := []string{"--addr", "invalid-listen-address", "--env-file", envFile, "--migrations-path", filepath.Join(dir, "missing")}
			if tc.migrateOnly {
				args = append(args, "--migrate")
			}
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, binary, args...)
			cmd.Dir = dir
			cmd.Env = append(append([]string{}, env...), "XH_MYSQL_DSN="+tc.dsn)
			var stderr bytes.Buffer
			cmd.Stderr = &stderr
			output, err := cmd.Output()
			log := string(output)
			if err == nil || ctx.Err() != nil || !strings.Contains(log, tc.want) {
				t.Fatalf("expected startup to fail with %q, got %v: %s", tc.want, err, log)
			}
			if stderr.Len() != 0 || !strings.Contains(log, "\ngoroutine") || !strings.Contains(log, "main.go:") {
				t.Fatalf("startup diagnostics must include a stack on stdout; stderr = %s, stdout = %s", stderr.String(), log)
			}
			if strings.Contains(log, "HTTP server listening") || strings.Contains(log, "private-secret") {
				t.Fatalf("startup served requests or exposed credentials: %s", log)
			}
		})
	}
}
