package cdn

import (
	"fmt"
	"strings"

	"raidhub/lib/env"
)

// SplashThumbnailURL returns the Discord thumbnail URL for a dungeon splash slug
// (definitions.activity_definition.splash_path). It returns "" when the slug is empty or no splash CDN is
// configured (CDN_SPLASH_BASE_URL), so callers can omit the thumbnail.
func SplashThumbnailURL(slug string) string {
	return splashThumbnailURL(env.CDNSplashBaseURL, slug)
}

func splashThumbnailURL(base, slug string) string {
	base = strings.TrimRight(base, "/")
	slug = strings.Trim(slug, "/")
	if base == "" || slug == "" {
		return ""
	}
	return fmt.Sprintf("%s/%s/tiny.jpg", base, slug)
}
