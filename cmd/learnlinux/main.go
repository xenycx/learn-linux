// learnlinux: the Linux Workshop server.
//
//	learnlinux serve     run the site (default)
//	learnlinux migrate   apply database migrations from ./drizzle
package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/xenycx/learn-linux/internal/ai"
	"github.com/xenycx/learn-linux/internal/autopilot"
	"github.com/xenycx/learn-linux/internal/config"
	"github.com/xenycx/learn-linux/internal/db"
	"github.com/xenycx/learn-linux/internal/lab"
	"github.com/xenycx/learn-linux/internal/social"
	"github.com/xenycx/learn-linux/internal/web"
)

func main() {
	log.SetFlags(log.LstdFlags)
	cmd := "serve"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	cfg := config.Load()
	if cfg.DatabaseURL == "" {
		log.Fatal("DATABASE_URL is not set")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatal(err)
	}
	defer pool.Close()

	switch cmd {
	case "migrate":
		if err := db.Migrate(ctx, pool, "drizzle", func(s string) { log.Println(s) }); err != nil {
			log.Fatal(err)
		}
	case "serve":
		h, err := web.New(cfg, pool)
		if err != nil {
			log.Fatal(err)
		}
		// Subject casts (the Linux crew is built in).
		if err := h.Learn.LoadCasts(ctx); err != nil {
			log.Printf("casts: %v", err)
		}
		// The AI pipeline, the job worker and the autopilot. The lab helper
		// (node lab/server.mjs) starts on first use.
		labc := lab.New(cfg)
		defer labc.Close()
		deps := ai.Deps{DB: pool, AI: ai.NewClient(pool, cfg), Lab: labc}
		ai.Register(h.Jobs, deps)
		h.AI = &deps
		// Coins for work logged before coins existed (once, safe to repeat).
		go social.CoinBackfillOnce(ctx, pool)
		if os.Getenv("JOBS") != "0" {
			go h.Jobs.Run(ctx)
			go func() {
				// Old work into the activity log (once), then the nightly social chores.
				social.BackfillOnce(ctx, pool)
				t := time.NewTicker(time.Hour)
				defer t.Stop()
				for {
					social.Nightly(ctx, pool)
					select {
					case <-ctx.Done():
						return
					case <-t.C:
					}
				}
			}()
			h.Pilot = web.PilotOf(autopilot.Start(ctx, pool, h.Jobs, cfg))
		} else {
			h.Pilot = web.PilotOf(autopilot.New(pool, h.Jobs, cfg))
			log.Println("JOBS=0: no job worker and no autopilot ticks in this process")
		}
		serve(ctx, cfg, h)
	default:
		log.Fatalf("unknown command %q (use serve or migrate)", cmd)
	}
}

func serve(ctx context.Context, cfg config.Config, h http.Handler) {
	srv := &http.Server{Addr: cfg.Addr, Handler: h, ReadHeaderTimeout: 10 * time.Second}
	go func() {
		<-ctx.Done()
		sctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = srv.Shutdown(sctx)
	}()
	log.Printf("listening on %s (%s)", cfg.Addr, cfg.Origin)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}
