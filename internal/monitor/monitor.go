// Package monitor reads public channels through MTProto (a "userbot")
// and hands matching vacancy posts to a Notifier.
package monitor

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/gotd/td/session"
	"github.com/gotd/td/telegram"
	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"

	"github.com/maxdachevsky/go-vacancy-bot/internal/config"
	"github.com/maxdachevsky/go-vacancy-bot/internal/domain"
	"github.com/maxdachevsky/go-vacancy-bot/internal/storage"
)

var (
	// ErrNotAuthorized means the session file has no logged-in account.
	ErrNotAuthorized = errors.New("userbot is not authorized: run the `login` command first")
	// ErrNotReady means the MTProto connection is not established yet.
	ErrNotReady = errors.New("userbot is not connected yet, try again in a few seconds")
	// ErrChannelNotFound means the username does not resolve to a channel.
	ErrChannelNotFound = errors.New("channel not found")
)

// Notifier delivers a matching post to the owner.
type Notifier interface {
	Notify(ctx context.Context, p domain.Post) error
}

// Monitor polls the monitored channels on a fixed interval.
type Monitor struct {
	cfg      config.Config
	store    *storage.Store
	notifier Notifier
	match    func(string) bool
	log      *slog.Logger

	mu  sync.RWMutex
	api *tg.Client
}

// New creates a Monitor. match decides which posts are vacancies of interest.
func New(cfg config.Config, store *storage.Store, n Notifier, match func(string) bool, log *slog.Logger) *Monitor {
	return &Monitor{cfg: cfg, store: store, notifier: n, match: match, log: log}
}

func newClient(cfg config.Config) *telegram.Client {
	return telegram.NewClient(cfg.APIID, cfg.APIHash, telegram.Options{
		SessionStorage: &session.FileStorage{Path: filepath.Join(cfg.DataDir, "session.json")},
	})
}

// Run keeps the userbot connected until ctx is cancelled.
func (m *Monitor) Run(ctx context.Context) error {
	for {
		err := m.runSession(ctx)
		switch {
		case ctx.Err() != nil:
			return nil
		case errors.Is(err, ErrNotAuthorized):
			return err
		}
		m.log.Error("userbot session ended, reconnecting", "err", err)
		if !sleep(ctx, 10*time.Second) {
			return nil
		}
	}
}

func (m *Monitor) runSession(ctx context.Context) error {
	client := newClient(m.cfg)
	return client.Run(ctx, func(ctx context.Context) error {
		status, err := client.Auth().Status(ctx)
		if err != nil {
			return fmt.Errorf("auth status: %w", err)
		}
		if !status.Authorized {
			return ErrNotAuthorized
		}

		m.setAPI(client.API())
		defer m.setAPI(nil)
		m.log.Info("userbot connected", "poll_interval", m.cfg.PollInterval)

		ticker := time.NewTicker(m.cfg.PollInterval)
		defer ticker.Stop()
		for {
			m.pollAll(ctx)
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-ticker.C:
			}
		}
	})
}

func (m *Monitor) pollAll(ctx context.Context) {
	api := m.getAPI()
	if api == nil {
		return
	}
	channels, err := m.store.ListChannels(ctx)
	if err != nil {
		m.log.Error("list channels", "err", err)
		return
	}
	for _, c := range channels {
		if err := m.pollChannel(ctx, api, c); err != nil {
			if waited, _ := tgerr.FloodWait(ctx, err); waited {
				m.log.Warn("flood wait, will retry next cycle", "channel", c.Username)
			} else {
				m.log.Error("poll channel", "channel", c.Username, "err", err)
			}
		}
		// Be gentle with Telegram: pause between channels.
		if !sleep(ctx, time.Second) {
			return
		}
	}
}

// pollChannel fetches messages newer than the stored cursor, notifies about
// matches and advances the cursor. If a notification fails the cursor stops
// before that message, so it is retried on the next cycle (nothing is lost).
func (m *Monitor) pollChannel(ctx context.Context, api *tg.Client, c domain.Channel) error {
	res, err := api.MessagesGetHistory(ctx, &tg.MessagesGetHistoryRequest{
		Peer:  &tg.InputPeerChannel{ChannelID: c.ID, AccessHash: c.AccessHash},
		MinID: c.LastMsgID,
		Limit: 100,
	})
	if err != nil {
		return err
	}

	msgs := extractMessages(res)
	sort.Slice(msgs, func(i, j int) bool { return msgs[i].GetID() < msgs[j].GetID() })

	last := c.LastMsgID
	var notifyErr error
	for _, raw := range msgs {
		id := raw.GetID()
		if id <= last {
			continue
		}
		if msg, ok := raw.(*tg.Message); ok && msg.Message != "" && m.match(msg.Message) {
			post := domain.Post{
				ChannelTitle:    c.Title,
				ChannelUsername: c.Username,
				MessageID:       id,
				Text:            msg.Message,
			}
			if err := m.notifier.Notify(ctx, post); err != nil {
				notifyErr = fmt.Errorf("notify: %w", err)
				break
			}
			m.log.Info("vacancy forwarded", "channel", c.Username, "msg_id", id)
		}
		last = id
	}

	if last != c.LastMsgID {
		if err := m.store.UpdateLastMsgID(ctx, c.ID, last); err != nil {
			return err
		}
	}
	return notifyErr
}

// Resolve looks up a public channel by username and sets its cursor to the
// latest message, so only posts published after /add are reported.
func (m *Monitor) Resolve(ctx context.Context, username string) (domain.Channel, error) {
	api := m.getAPI()
	if api == nil {
		return domain.Channel{}, ErrNotReady
	}

	res, err := api.ContactsResolveUsername(ctx, &tg.ContactsResolveUsernameRequest{Username: username})
	if err != nil {
		if tgerr.Is(err, "USERNAME_NOT_OCCUPIED", "USERNAME_INVALID") {
			return domain.Channel{}, ErrChannelNotFound
		}
		return domain.Channel{}, fmt.Errorf("resolve username: %w", err)
	}

	for _, chat := range res.Chats {
		ch, ok := chat.(*tg.Channel)
		if !ok || !strings.EqualFold(ch.Username, username) {
			continue
		}
		out := domain.Channel{
			ID:         ch.ID,
			AccessHash: ch.AccessHash,
			Username:   ch.Username,
			Title:      ch.Title,
		}

		hist, err := api.MessagesGetHistory(ctx, &tg.MessagesGetHistoryRequest{
			Peer:  &tg.InputPeerChannel{ChannelID: ch.ID, AccessHash: ch.AccessHash},
			Limit: 1,
		})
		if err != nil {
			return domain.Channel{}, fmt.Errorf("get latest message: %w", err)
		}
		for _, msg := range extractMessages(hist) {
			if id := msg.GetID(); id > out.LastMsgID {
				out.LastMsgID = id
			}
		}
		return out, nil
	}
	return domain.Channel{}, ErrChannelNotFound
}

func extractMessages(res tg.MessagesMessagesClass) []tg.MessageClass {
	switch r := res.(type) {
	case *tg.MessagesMessages:
		return r.Messages
	case *tg.MessagesMessagesSlice:
		return r.Messages
	case *tg.MessagesChannelMessages:
		return r.Messages
	default:
		return nil
	}
}

func (m *Monitor) setAPI(api *tg.Client) {
	m.mu.Lock()
	m.api = api
	m.mu.Unlock()
}

func (m *Monitor) getAPI() *tg.Client {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.api
}

// sleep waits for d or until ctx is done; it returns false if ctx was cancelled.
func sleep(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}
