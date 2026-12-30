package bot

import "testing"

func TestParseChannelRef(t *testing.T) {
	ok := map[string]string{
		"@golang_jobs":                  "golang_jobs",
		"golang_jobs":                   "golang_jobs",
		"t.me/golang_jobs":              "golang_jobs",
		"https://t.me/golang_jobs/123":  "golang_jobs",
		"https://t.me/s/golang_jobs":    "golang_jobs",
		"  @golang_jobs  ":              "golang_jobs",
		"http://telegram.me/Go_Jobs?x=1": "Go_Jobs",
	}
	for in, want := range ok {
		got, err := ParseChannelRef(in)
		if err != nil || got != want {
			t.Errorf("ParseChannelRef(%q) = %q, %v; want %q", in, got, err, want)
		}
	}

	for _, in := range []string{"", "@", "ab", "t.me/+AbCdEf", "https://t.me/joinchat/XYZ", "not a channel"} {
		if got, err := ParseChannelRef(in); err == nil {
			t.Errorf("ParseChannelRef(%q) = %q, want error", in, got)
		}
	}
}

func TestParseSetLetter(t *testing.T) {
	lang, body, err := parseSetLetter("/setletter RU\nЗдравствуйте!\n\nС уважением")
	if err != nil || lang != "ru" || body != "Здравствуйте!\n\nС уважением" {
		t.Fatalf("got %q %q %v", lang, body, err)
	}
	if _, _, err := parseSetLetter("/setletter"); err == nil {
		t.Fatal("expected usage error")
	}
	if _, _, err := parseSetLetter("/setletter de\nx"); err == nil {
		t.Fatal("expected error for unsupported language")
	}
}
