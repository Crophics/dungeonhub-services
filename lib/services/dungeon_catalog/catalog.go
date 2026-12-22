// Package dungeon_catalog decides which Bungie activities DungeonHub ingests (CLAUDE.md, "Confirmed Manifest Rules").
//
// A PGCR is ingested when its resolved activity hash is listed in definitions.activity_version for a dungeon
// activity and either activityDetails.mode == 82 (Dungeon), or the row's legacy_mode matches the reported mode and
// the run started before legacy_mode_before (The Shattered Throne reported mode 2, Story, until Lightfall).
package dungeon_catalog

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"sync"
	"time"

	"raidhub/lib/database/postgres"
	"raidhub/lib/web/bungie"
)

// Decision is the outcome of classifying one activity.
type Decision int

const (
	// Accept: a listed dungeon hash reported with an accepted mode.
	Accept Decision = iota
	// NotDungeon: anything else that is not a mode-82 activity with an unknown hash.
	NotDungeon
	// Unlisted: reported as a dungeon (mode 82) but the hash is not seeded yet, e.g. a newly released dungeon.
	Unlisted
)

func (d Decision) String() string {
	switch d {
	case Accept:
		return "accept"
	case NotDungeon:
		return "not_dungeon"
	case Unlisted:
		return "unlisted"
	default:
		return "unknown"
	}
}

// LegacyRule accepts Mode for Hash when the run started before Before.
type LegacyRule struct {
	Hash   uint32
	Mode   int
	Before time.Time
}

// Catalog is an immutable snapshot of the listed dungeon hashes.
type Catalog struct {
	hashes map[uint32]*LegacyRule // nil value: listed, no legacy mode
}

// NewCatalog builds a catalog from listed hashes and their legacy rules (rules for unlisted hashes are ignored).
func NewCatalog(hashes []uint32, rules []LegacyRule) *Catalog {
	c := &Catalog{hashes: make(map[uint32]*LegacyRule, len(hashes))}
	for _, h := range hashes {
		c.hashes[h] = nil
	}
	for i := range rules {
		if _, ok := c.hashes[rules[i].Hash]; ok {
			r := rules[i]
			c.hashes[r.Hash] = &r
		}
	}
	return c
}

// Len returns the number of listed hashes.
func (c *Catalog) Len() int { return len(c.hashes) }

// IsListed reports whether hash is a seeded dungeon hash.
func (c *Catalog) IsListed(hash uint32) bool {
	_, ok := c.hashes[hash]
	return ok
}

// Classify applies the ingest rule to one activity.
func (c *Catalog) Classify(mode int, hash uint32, startedAt time.Time) Decision {
	rule, listed := c.hashes[hash]
	if !listed {
		if mode == bungie.ModeDungeon {
			return Unlisted
		}
		return NotDungeon
	}
	if mode == bungie.ModeDungeon {
		return Accept
	}
	if rule != nil && mode == rule.Mode && startedAt.Before(rule.Before) {
		return Accept
	}
	return NotDungeon
}

// LegacyRules returns every legacy-mode rule, ordered by hash.
func (c *Catalog) LegacyRules() []LegacyRule {
	var out []LegacyRule
	for _, r := range c.hashes {
		if r != nil {
			out = append(out, *r)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Hash < out[j].Hash })
	return out
}

// RefreshInterval bounds how stale the shared catalog may get, so newly seeded hashes are picked up without restarts.
const RefreshInterval = 5 * time.Minute

var (
	mu       sync.Mutex
	shared   *Catalog
	loadedAt time.Time
)

// Get returns the shared catalog, reloading it from Postgres when older than RefreshInterval.
// If a reload fails but an older snapshot exists, the older snapshot is returned.
func Get(ctx context.Context) (*Catalog, error) {
	mu.Lock()
	defer mu.Unlock()
	if shared != nil && time.Since(loadedAt) < RefreshInterval {
		return shared, nil
	}
	c, err := load(ctx, postgres.DB)
	if err != nil {
		if shared != nil {
			return shared, nil
		}
		return nil, err
	}
	shared, loadedAt = c, time.Now()
	return shared, nil
}

func load(ctx context.Context, db *sql.DB) (*Catalog, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT av.hash, av.legacy_mode, av.legacy_mode_before
		FROM definitions.activity_version av
		JOIN definitions.activity_definition ad ON ad.id = av.activity_id
		WHERE ad.is_dungeon`)
	if err != nil {
		return nil, fmt.Errorf("load dungeon activity hashes: %w", err)
	}
	defer rows.Close()

	var hashes []uint32
	var rules []LegacyRule
	for rows.Next() {
		var hash int64
		var mode sql.NullInt32
		var before sql.NullTime
		if err := rows.Scan(&hash, &mode, &before); err != nil {
			return nil, err
		}
		hashes = append(hashes, uint32(hash))
		if mode.Valid && before.Valid {
			rules = append(rules, LegacyRule{Hash: uint32(hash), Mode: int(mode.Int32), Before: before.Time})
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return NewCatalog(hashes, rules), nil
}
