// Command devserve runs Biomarkly on this computer with a throwaway local Postgres
// (downloaded once, about 50 MB, kept in the temp folder). For trying the app and for smoke tests.
//
//	go run ./cmd/devserve        then open http://localhost:8080
package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"time"

	embeddedpostgres "github.com/fergusstrange/embedded-postgres"

	"github.com/biomarkly/biomarkly/internal/store"
	"github.com/biomarkly/biomarkly/internal/web"
)

func main() {
	dir, _ := os.MkdirTemp("", "bmdev")
	defer os.RemoveAll(dir)
	pg := embeddedpostgres.NewDatabase(embeddedpostgres.DefaultConfig().Port(54330).
		DataPath(filepath.Join(dir, "data")).RuntimePath(filepath.Join(dir, "run")).BinariesPath(filepath.Join(os.TempDir(), "bm-pg-bin")).
		Username("bm").Password("bm").Database("bm").StartTimeout(90 * time.Second))
	if err := pg.Start(); err != nil {
		fmt.Println("postgres:", err)
		os.Exit(1)
	}
	defer pg.Stop()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	st, err := store.New(ctx, "postgres://bm:bm@localhost:54330/bm?sslmode=disable")
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
	defer st.Close()
	cfg := web.LoadConfig()
	cfg.Listen = "127.0.0.1:" + envOr("PORT", "8080")
	srv := web.New(ctx, cfg, st, slog.New(slog.NewTextHandler(os.Stdout, nil)))
	hs := &http.Server{Addr: cfg.Listen, Handler: srv.Handler()}
	go func() { <-ctx.Done(); hs.Shutdown(context.Background()) }()
	fmt.Println("Biomarkly is running at http://" + cfg.Listen)
	if err := hs.ListenAndServe(); err != http.ErrServerClosed {
		fmt.Println(err)
	}
}

func envOr(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}
