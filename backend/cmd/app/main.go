package main

import (
	"context"
	"errors"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/sirupsen/logrus"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	"github.com/subosito/gotenv"
	"xh_kit/backend/internal/api"
	"xh_kit/backend/internal/database"
	"xh_kit/backend/internal/photos"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	cmd := &cobra.Command{Use: "app", Args: cobra.NoArgs, RunE: run, SilenceUsage: true, SilenceErrors: true}
	cmd.Flags().String("addr", ":8080", "HTTP listen address")
	if err := cmd.ExecuteContext(ctx); err != nil {
		logrus.Fatal(err)
	}
}

func run(cmd *cobra.Command, _ []string) error {
	if err := gotenv.Load(".env"); err != nil && !errors.Is(err, os.ErrNotExist) {
		return errors.New("cannot load backend .env")
	}
	cfg := viper.New()
	cfg.SetConfigName("config")
	cfg.AddConfigPath("configs")
	if err := readConfig(cfg); err != nil {
		return err
	}
	cfg.SetEnvPrefix("XH")
	cfg.AutomaticEnv()
	cfg.SetDefault("addr", ":8080")
	if err := cfg.BindPFlag("addr", cmd.Flags().Lookup("addr")); err != nil {
		return err
	}
	if cfg.GetString("env") == "production" {
		logrus.SetFormatter(&logrus.JSONFormatter{FieldMap: logrus.FieldMap{logrus.FieldKeyTime: "@timestamp", logrus.FieldKeyMsg: "message"}})
	}
	gin.SetMode(gin.ReleaseMode)
	business := api.Business{AppID: os.Getenv("WECHAT_APP_ID"), AppSecret: os.Getenv("WECHAT_APP_SECRET")}
	bucket, err := photos.FromEnv()
	if err != nil {
		return err
	}
	if bucket != nil {
		business.Images = bucket
	}
	var db api.Pinger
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
		go func() { defer close(finished); photos.RunCollector(workerCtx, business.DB, bucket, retention) }()
		defer func() { stopWorker(); <-finished }()
	}
	logrus.WithField("addr", listener.Addr().String()).Info("HTTP server listening")
	go func() { done <- srv.Serve(listener) }()
	select {
	case err := <-done:
		return err
	case <-cmd.Context().Done():
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := srv.Shutdown(ctx); err != nil {
			return err
		}
		if err := <-done; !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	}
}
