package cdn

import "testing"

func TestSplashThumbnailURL(t *testing.T) {
	const base = "https://cdn.example.test/content/splash"
	tests := []struct {
		name string
		base string
		slug string
		want string
	}{
		{"dungeon slug", base, "vespershost", base + "/vespershost/tiny.jpg"},
		{"trailing and leading slashes", base + "/", "/duality/", base + "/duality/tiny.jpg"},
		{"empty slug", base, "", ""},
		{"no CDN configured", "", "prophecy", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := splashThumbnailURL(tt.base, tt.slug); got != tt.want {
				t.Errorf("splashThumbnailURL(%q, %q) = %q, want %q", tt.base, tt.slug, got, tt.want)
			}
		})
	}
}
