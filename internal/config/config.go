// Package config loads application settings from environment variables.
package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"time"
)

// Config is the application configuration.
type Config struct {
	APIID        int
	APIHash      string
	Phone        string
	BotToken     string
	OwnerID      int64
	DataDir      string
	PollInterval time.Duration
}

// Load reads the configuration from the environment.
func Load() (Config, error) {
	cfg := Config{
		APIHash:      os.Getenv("TG_API_HASH"),
		Phone:        os.Getenv("TG_PHONE"),
		BotToken:     os.Getenv("BOT_TOKEN"),
		DataDir:      getenv("DATA_DIR", "data"),
		PollInterval: 2 * time.Minute,
	}

	if v := os.Getenv("TG_API_ID"); v != "" {
		id, err := strconv.Atoi(v)
		if err != nil {
			return cfg, fmt.Errorf("TG_API_ID must be a number: %w", err)
		}
		cfg.APIID = id
	}
	if v := os.Getenv("OWNER_ID"); v != "" {
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			return cfg, fmt.Errorf("OWNER_ID must be a number: %w", err)
		}
		cfg.OwnerID = id
	}
	if v := os.Getenv("POLL_INTERVAL"); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil {
			return cfg, fmt.Errorf("POLL_INTERVAL: %w", err)
		}
		if d < 30*time.Second {
			return cfg, errors.New("POLL_INTERVAL must be at least 30s to stay clear of Telegram flood limits")
		}
		cfg.PollInterval = d
	}
	return cfg, nil
}

// ValidateAPI checks only the MTProto application credentials (enough for QR login).
func (c Config) ValidateAPI() error {
	if c.APIID == 0 || c.APIHash == "" {
		return errors.New("TG_API_ID and TG_API_HASH are required")
	}
	return nil
}

// ValidateLogin checks the fields required by the phone-code `login` command.
func (c Config) ValidateLogin() error {
	if err := c.ValidateAPI(); err != nil {
		return err
	}
	if c.Phone == "" {
		return errors.New("TG_PHONE is required for login")
	}
	return nil
}

// ValidateRun checks the fields required to run the bot.
func (c Config) ValidateRun() error {
	if c.APIID == 0 || c.APIHash == "" {
		return errors.New("TG_API_ID and TG_API_HASH are required")
	}
	if c.BotToken == "" {
		return errors.New("BOT_TOKEN is required")
	}
	if c.OwnerID == 0 {
		return errors.New("OWNER_ID is required")
	}
	return nil
}

func getenv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
