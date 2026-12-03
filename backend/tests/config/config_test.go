package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/spf13/cobra"

	"xh_kit/backend/internal/config"
)

func TestReadConfigPlaceholders(t *testing.T) {
	const secret = "abc: # xyz ${OTHER}"
	t.Setenv("KIT_TEST_SECRET", secret)
	t.Setenv("KIT_TEST_EMPTY", "")
	path := filepath.Join(t.TempDir(), "config.yaml")
	write := func(s string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(s), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(`redis:
  addr: "${KIT_TEST_MISSING:redis:6379}"
  password: "prefix-${KIT_TEST_SECRET}"
  empty: "${KIT_TEST_EMPTY:fallback}"
`)
	cmd := &cobra.Command{}
	cmd.Flags().String("addr", ":8080", "")
	cmd.Flags().String("config", path, "")
	cfg, err := config.Load(cmd)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.GetString("redis.addr") != "redis:6379" || cfg.GetString("redis.password") != "prefix-"+secret || cfg.GetString("redis.empty") != "" {
		t.Fatal("incorrect placeholder expansion")
	}
	write(`required: "${KIT_TEST_MISSING}"`)
	if _, err := config.Load(cmd); err == nil {
		t.Fatal("expected missing required variable to fail")
	}
}

func TestLoadConfigExternalFileAndPrecedence(t *testing.T) {
	cmd := &cobra.Command{}
	cmd.Flags().String("addr", ":8080", "")
	cmd.Flags().String("config", "", "")
	t.Setenv("XH_CONFIG_FILE", "")
	t.Setenv("XH_ADDR", "")
	cfg, err := config.Load(cmd)
	if err != nil || cfg.GetString("addr") != ":8080" {
		t.Fatalf("environment-only configuration: %v", err)
	}
	file := filepath.Join(t.TempDir(), "settings.yaml")
	if err := os.WriteFile(file, []byte("addr: ':8090'"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XH_CONFIG_FILE", file)
	cfg, err = config.Load(cmd)
	if err != nil || cfg.GetString("addr") != ":8090" {
		t.Fatalf("external configuration: %v", err)
	}
	t.Setenv("XH_ADDR", ":8091")
	cfg, err = config.Load(cmd)
	if err != nil || cfg.GetString("addr") != ":8091" {
		t.Fatalf("environment override: %v", err)
	}
	if err := cmd.Flags().Set("addr", ":8092"); err != nil {
		t.Fatal(err)
	}
	cfg, err = config.Load(cmd)
	if err != nil || cfg.GetString("addr") != ":8092" {
		t.Fatalf("flag override: %v", err)
	}
	// An explicit file must be checked even when environment defaults are available.
	if err := cmd.Flags().Set("config", filepath.Join(t.TempDir(), "missing.yaml")); err != nil {
		t.Fatal(err)
	}
	if _, err := config.Load(cmd); err == nil {
		t.Fatal("expected an explicit missing configuration to fail")
	}
}
