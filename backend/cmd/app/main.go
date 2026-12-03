package main

import (
	"context"
	"errors"
	"net"
	"net/http"
	"os"
	"os/signal"
	"runtime/debug"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/sirupsen/logrus"
	"github.com/spf13/cobra"
	"github.com/subosito/gotenv"
	"xh_kit/backend/internal/config"
	"xh_kit/backend/internal/database"
	"xh_kit/backend/internal/logging"
	"xh_kit/backend/internal/photos"
	"xh_kit/backend/internal/router"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	logger := logrus.New()
	logging.Configure(logger, "development")
	cmd := &cobra.Command{Use: "app", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, args []string) error { return run(cmd, args, logger) }, SilenceUsage: true, SilenceErrors: true}
	cmd.Flags().String("addr", ":8080", "HTTP listen address")
	cmd.Flags().String("config", "", "External YAML configuration file (or XH_CONFIG_FILE)")
	cmd.Flags().String("env-file", "", "Environment file (or XH_ENV_FILE, default .env)")
	cmd.Flags().Bool("migrate", false, "Apply pending database migrations and exit")
	cmd.Flags().String("migrations-path", "migrations", "SQL migration directory")
	if err := cmd.ExecuteContext(ctx); err != nil {
		logger.WithField("stack", string(debug.Stack())).Fatal(err)
	}
}

func run(cmd *cobra.Command, _ []string, logger *logrus.Logger) error {
	envFile, err := cmd.Flags().GetString("env-file")
	if err != nil {
		return err
	}
	if envFile == "" {
		envFile = os.Getenv("XH_ENV_FILE")
	}
	optionalEnv := envFile == ""
	if optionalEnv {
		envFile = ".env"
	}
	if err := gotenv.Load(envFile); err != nil && !(optionalEnv && errors.Is(err, os.ErrNotExist)) {
		return errors.New("cannot load environment file")
	}
	cfg, err := config.Load(cmd)
	if err != nil {
		return err
	}
	logging.Configure(logger, cfg.GetString("env"))
	logger.WithFields(logrus.Fields{
		"env": cfg.GetString("env"), "addr": cfg.GetString("addr"),
		"database_enabled": cfg.GetString("mysql_dsn") != "",
	}).Info("application starting")
	migrateOnly, _ := cmd.Flags().GetBool("migrate")
	if cfg.GetString("mysql_dsn") != "" || migrateOnly {
		path, _ := cmd.Flags().GetString("migrations-path")
		logger.Info("applying database migrations")
		if err := database.Migrate(cmd.Context(), cfg.GetString("mysql_dsn"), path); err != nil {
			return err
		}
		logger.Info("database migrations complete")
	}
	if migrateOnly {
		return nil
	}
	gin.SetMode(gin.ReleaseMode)
	business := router.Business{Logger: logger, HTTPClient: &http.Client{}, AppID: os.Getenv("WECHAT_APP_ID"), AppSecret: os.Getenv("WECHAT_APP_SECRET")}
	bucket, err := photos.FromEnv()
	if err != nil {
		return err
	}
	if bucket != nil {
		business.Images = bucket
	}
	var db router.Pinger
	if dsn := cfg.GetString("mysql_dsn"); dsn != "" {
		ctx, cancel := context.WithTimeout(cmd.Context(), 5*time.Second)
		store, err := database.Open(ctx, dsn)
		cancel()
		if err != nil {
			return err
		}
		defer store.SQL.Close()
		db = store.SQL
		business.DB = store.SQL
		logger.Info("database connection pool ready")
	}
	cfg.SetDefault("image_retention", "24h")
	retention, err := time.ParseDuration(cfg.GetString("image_retention"))
	if err != nil || retention <= 0 {
		return errors.New("XH_IMAGE_RETENTION must be a positive duration")
	}
	srv := &http.Server{Addr: cfg.GetString("addr"), Handler: business.Router(db), ReadHeaderTimeout: 5 * time.Second}
	done := make(chan error, 1)
	listener, err := net.Listen("tcp", srv.Addr)
	if err != nil {
		return err
	}
	if bucket != nil && business.DB != nil {
		workerCtx, stopWorker := context.WithCancel(cmd.Context())
		finished := make(chan struct{})
		go func() { defer close(finished); photos.RunCollector(workerCtx, business.DB, bucket, retention, logger) }()
		defer func() { stopWorker(); <-finished }()
		logger.WithField("retention", retention.String()).Info("image cleanup worker started")
	}
	logger.WithField("addr", listener.Addr().String()).Info("HTTP server listening")
	go func() { done <- srv.Serve(listener) }()
	select {
	case err := <-done:
		return err
	case <-cmd.Context().Done():
		logger.Info("HTTP server shutting down")
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := srv.Shutdown(ctx); err != nil {
			return err
		}
		if err := <-done; !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		logger.Info("application stopped")
		return nil
	}
}
