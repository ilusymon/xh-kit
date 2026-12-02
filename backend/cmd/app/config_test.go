package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/spf13/viper"
)

func TestReadConfigPlaceholders(t *testing.T) {
	const secret = "abc: # xyz ${OTHER}"
	t.Setenv("KIT_TEST_SECRET", secret)
	t.Setenv("KIT_TEST_EMPTY", "")
	cfg := viper.New()
	path := filepath.Join(t.TempDir(), "config.yaml")
	cfg.SetConfigFile(path)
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
	if err := readConfig(cfg); err != nil {
		t.Fatal(err)
	}
	if cfg.GetString("redis.addr") != "redis:6379" || cfg.GetString("redis.password") != "prefix-"+secret || cfg.GetString("redis.empty") != "" {
		t.Fatal("incorrect placeholder expansion")
	}
	write(`required: "${KIT_TEST_MISSING}"`)
	if err := readConfig(cfg); err == nil {
		t.Fatal("expected missing required variable to fail")
	}
}
