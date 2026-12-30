package storage

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/maxdachevsky/go-vacancy-bot/internal/domain"
)

func newStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func TestChannels(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	ch := domain.Channel{ID: 1, AccessHash: 2, Username: "golang_jobs", Title: "Go Jobs", LastMsgID: 10}

	if err := s.AddChannel(ctx, ch); err != nil {
		t.Fatal(err)
	}
	if err := s.AddChannel(ctx, ch); !errors.Is(err, ErrExists) {
		t.Fatalf("want ErrExists, got %v", err)
	}

	if err := s.UpdateLastMsgID(ctx, 1, 42); err != nil {
		t.Fatal(err)
	}
	list, err := s.ListChannels(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].LastMsgID != 42 {
		t.Fatalf("unexpected list: %+v", list)
	}

	ok, err := s.RemoveChannel(ctx, "GOLANG_JOBS") // usernames are case-insensitive
	if err != nil || !ok {
		t.Fatalf("remove: ok=%v err=%v", ok, err)
	}
	ok, _ = s.RemoveChannel(ctx, "golang_jobs")
	if ok {
		t.Fatal("second remove should report false")
	}
}

func TestSettings(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)

	if _, ok, _ := s.GetSetting(ctx, "k"); ok {
		t.Fatal("unexpected value")
	}
	if err := s.SetSetting(ctx, "k", "v1"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetSetting(ctx, "k", "v2"); err != nil {
		t.Fatal(err)
	}
	v, ok, err := s.GetSetting(ctx, "k")
	if err != nil || !ok || v != "v2" {
		t.Fatalf("got %q ok=%v err=%v", v, ok, err)
	}
}
