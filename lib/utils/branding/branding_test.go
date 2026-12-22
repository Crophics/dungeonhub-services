package branding

import (
	"testing"

	"raidhub/lib/env"
)

func TestURLs(t *testing.T) {
	old := env.SiteBaseURL
	defer func() { env.SiteBaseURL = old }()

	env.SiteBaseURL = "https://example.test/"
	if got, want := PGCRURL(17254176541), "https://example.test/pgcr/17254176541"; got != want {
		t.Errorf("PGCRURL = %q, want %q", got, want)
	}
	if got, want := ProfileURL(4611686018467284386), "https://example.test/profile/4611686018467284386"; got != want {
		t.Errorf("ProfileURL = %q, want %q", got, want)
	}
	if got, want := SiteURL(""), "https://example.test/"; got != want {
		t.Errorf("SiteURL(\"\") = %q, want %q", got, want)
	}
}
