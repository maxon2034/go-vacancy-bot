package bot

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

var usernameRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{3,31}$`)

// ParseChannelRef extracts a public channel username from "@name",
// "name", "t.me/name" or "https://t.me/name/123".
func ParseChannelRef(s string) (string, error) {
	s = strings.TrimSpace(s)
	for _, p := range []string{"https://", "http://", "www."} {
		s = strings.TrimPrefix(s, p)
	}
	for _, p := range []string{"t.me/", "telegram.me/"} {
		s = strings.TrimPrefix(s, p)
	}
	s = strings.TrimPrefix(s, "s/") // t.me/s/<name> is the web preview form
	s = strings.TrimPrefix(s, "@")
	if i := strings.IndexAny(s, "/?"); i >= 0 {
		s = s[:i]
	}
	if strings.EqualFold(s, "joinchat") || !usernameRe.MatchString(s) {
		return "", fmt.Errorf("%q is not a public channel username (invite links are not supported)", s)
	}
	return s, nil
}

var errLetterUsage = errors.New("usage")

// parseSetLetter parses "/setletter <ru|en>\n<body>".
func parseSetLetter(text string) (lang, body string, err error) {
	first, rest, _ := strings.Cut(text, "\n")
	fields := strings.Fields(first)
	if len(fields) < 2 {
		return "", "", errLetterUsage
	}
	lang, err = parseLang(fields[1])
	if err != nil {
		return "", "", err
	}
	return lang, strings.TrimSpace(rest), nil
}

func parseLang(s string) (string, error) {
	switch l := strings.ToLower(s); l {
	case "ru", "en":
		return l, nil
	default:
		return "", errLetterUsage
	}
}
