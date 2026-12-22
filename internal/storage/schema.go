package storage

import "github.com/keshon/melodix/pkg/music/cache"

// Persisted record types. Each satisfies datastore.Entity via Key(), which is
// what addresses the record in the write-ahead log.

// GuildSettings holds per-guild configuration (currently disabled command
// groups).
type GuildSettings struct {
	GuildID          string   `json:"guild_id"`
	CommandsDisabled []string `json:"commands_disabled"`
}

func (g *GuildSettings) Key() string { return g.GuildID }

// CacheEntry persists one track-cache index row. It embeds the cache package's
// own record so the two never drift; cache.Entry names its content key ID
// precisely so this Key() method can exist.
type CacheEntry struct {
	cache.Entry
}

func (c *CacheEntry) Key() string { return c.ID }
