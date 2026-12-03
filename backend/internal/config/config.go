package config

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

var placeholder = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)(:[^}]*)?\}`)

// Load uses environment values by default and reads YAML only when explicitly selected.
func Load(cmd *cobra.Command) (*viper.Viper, error) {
	cfg := viper.New()
	configFile, err := cmd.Flags().GetString("config")
	if err != nil {
		return nil, err
	}
	if configFile == "" {
		configFile = os.Getenv("XH_CONFIG_FILE")
	}
	if configFile != "" {
		cfg.SetConfigFile(configFile)
		if err := readConfig(cfg); err != nil {
			return nil, err
		}
	}
	cfg.SetEnvPrefix("XH")
	cfg.AutomaticEnv()
	cfg.SetDefault("addr", ":8080")
	cfg.SetDefault("env", "development")
	if err := cfg.BindPFlag("addr", cmd.Flags().Lookup("addr")); err != nil {
		return nil, err
	}
	return cfg, nil
}

func readConfig(cfg *viper.Viper) error {
	if err := cfg.ReadInConfig(); err != nil {
		var missing viper.ConfigFileNotFoundError
		if errors.As(err, &missing) {
			return nil
		}
		return err
	}
	settings := cfg.AllSettings()
	if _, err := expandEnv(settings); err != nil {
		return err
	}
	return cfg.MergeConfigMap(settings)
}

// Expand parsed values once so that secrets are treated as literal data.
func expandEnv(value any) (any, error) {
	switch v := value.(type) {
	case map[string]any:
		for key, item := range v {
			resolved, err := expandEnv(item)
			if err != nil {
				return nil, err
			}
			v[key] = resolved
		}
	case []any:
		for i, item := range v {
			resolved, err := expandEnv(item)
			if err != nil {
				return nil, err
			}
			v[i] = resolved
		}
	case string:
		var err error
		resolved := placeholder.ReplaceAllStringFunc(v, func(token string) string {
			name, fallback, optional := strings.Cut(token[2:len(token)-1], ":")
			if s, exists := os.LookupEnv(name); exists {
				return s
			}
			if !optional {
				err = fmt.Errorf("missing environment variable %s", name)
			}
			return fallback
		})
		return resolved, err
	}
	return value, nil
}
