// Command bot runs the vacancy monitor. Use `bot login` (or `bot login qr`) once to sign in the userbot.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/joho/godotenv"
	"golang.org/x/sync/errgroup"

	"github.com/maxdachevsky/go-vacancy-bot/internal/bot"
	"github.com/maxdachevsky/go-vacancy-bot/internal/config"
	"github.com/maxdachevsky/go-vacancy-bot/internal/filter"
	"github.com/maxdachevsky/go-vacancy-bot/internal/monitor"
	"github.com/maxdachevsky/go-vacancy-bot/internal/storage"
)

func main() {
	if err := run(); err != nil {
		slog.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func run() error {
	_ = godotenv.Load() // optional .env for local development

	cfg, err := config.Load()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(cfg.DataDir, 0o700); err != nil {
		return fmt.Errorf("create data dir: %w", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if len(os.Args) > 1 && os.Args[1] == "login" {
		if len(os.Args) > 2 && os.Args[2] == "qr" {
			if err := cfg.ValidateAPI(); err != nil {
				return err
			}
			return monitor.LoginQR(ctx, cfg)
		}
		if err := cfg.ValidateLogin(); err != nil {
			return err
		}
		return monitor.Login(ctx, cfg)
	}

	if err := cfg.ValidateRun(); err != nil {
		return err
	}
	log := slog.New(slog.NewTextHandler(os.Stdout, nil))

	store, err := storage.Open(filepath.Join(cfg.DataDir, "bot.db"))
	if err != nil {
		return err
	}
	defer store.Close()

	b, err := bot.New(cfg.BotToken, cfg.OwnerID, store, log)
	if err != nil {
		return err
	}
	mon := monitor.New(cfg, store, b, filter.Match, log)
	b.SetResolver(mon)

	g, gctx := errgroup.WithContext(ctx)
	g.Go(func() error { return mon.Run(gctx) })
	g.Go(func() error { b.Run(gctx); return nil })
	return g.Wait()
}
