// Package branding holds the product name and public URLs used in user-facing output (Discord embeds, links).
// The site base comes from SITE_BASE_URL (default https://localhost:3000, the Web-App dev server).
package branding

import (
	"fmt"
	"strings"

	"raidhub/lib/env"
)

const ProductName = "DungeonHub"

// SiteURL joins path onto the public site base URL.
func SiteURL(path string) string {
	return joinURL(env.SiteBaseURL, path)
}

// PGCRURL links to an instance's post-game carnage report page.
func PGCRURL(instanceID int64) string {
	return SiteURL(fmt.Sprintf("/pgcr/%d", instanceID))
}

// ProfileURL links to a player's profile page.
func ProfileURL(membershipID int64) string {
	return SiteURL(fmt.Sprintf("/profile/%d", membershipID))
}

// LogoURL is the small site logo served through the Web-App's Next.js image optimizer.
func LogoURL() string {
	return SiteURL("/_next/image?url=%2Flogo.png&w=48&q=100")
}

func joinURL(base, path string) string {
	return strings.TrimRight(base, "/") + "/" + strings.TrimLeft(path, "/")
}
