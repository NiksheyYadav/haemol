// Command biomarkly runs the web app.
package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/biomarkly/biomarkly/internal/store"
	"github.com/biomarkly/biomarkly/internal/web"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	cfg := web.LoadConfig()
	if cfg.DatabaseURL == "" {
		log.Error("DATABASE_URL is not set")
		os.Exit(1)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	var st *store.Store
	var err error
	for i := 0; i < 10; i++ { // the database can take a moment after a deploy
		st, err = store.New(ctx, cfg.DatabaseURL)
		if err == nil {
			break
		}
		log.Warn("database not ready", "err", err.Error())
		time.Sleep(3 * time.Second)
	}
	if err != nil {
		log.Error("database failed", "err", err.Error())
		os.Exit(1)
	}
	defer st.Close()
	srv := web.New(ctx, cfg, st, log)
	go srv.PurgeLoop(ctx)
	hs := &http.Server{Addr: cfg.Listen, Handler: srv.Handler(), ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 60 * time.Second, WriteTimeout: 60 * time.Second, IdleTimeout: 120 * time.Second}
	go func() {
		<-ctx.Done()
		sc, c := context.WithTimeout(context.Background(), 15*time.Second)
		defer c()
		hs.Shutdown(sc)
	}()
	log.Info("listening", "addr", cfg.Listen, "ocr", cfg.DocIntelEndpoint != "")
	if err := hs.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Error("server", "err", err.Error())
		os.Exit(1)
	}
}
