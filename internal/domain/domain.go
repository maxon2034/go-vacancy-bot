// Package domain holds the types shared between layers.
package domain

import "fmt"

// Channel is a monitored Telegram channel.
type Channel struct {
	ID         int64
	AccessHash int64
	Username   string
	Title      string
	LastMsgID  int
}

// Post is a channel message that passed the vacancy filter.
type Post struct {
	ChannelTitle    string
	ChannelUsername string
	MessageID       int
	Text            string
}

// Link returns the public t.me link to the post.
func (p Post) Link() string {
	return fmt.Sprintf("https://t.me/%s/%d", p.ChannelUsername, p.MessageID)
}
