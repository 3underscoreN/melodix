// Package storage persists guild settings and the track-cache index in an
// embedded write-ahead-logged datastore.
package storage

import (
	"github.com/keshon/datastore"
	"github.com/rs/zerolog"
)

// Storage owns the database and the collections declared on it. Every
// collection and index must be registered before Open, so construction is the
// only place the schema is described.
type Storage struct {
	db  *datastore.DB
	log zerolog.Logger

	settings *datastore.Collection[*GuildSettings]
	cacheIdx *datastore.Collection[*CacheEntry]
}

// NewStorage opens the database in dir, creating it if needed. The directory is
// locked for the lifetime of the process: a second process opening the same dir
// fails with datastore.ErrLocked.
func NewStorage(dir string, log zerolog.Logger) (*Storage, error) {
	db := datastore.New(datastore.Options{Dir: dir, Logger: &log})
	s := &Storage{db: db, log: log}

	s.settings = datastore.Register[*GuildSettings](db, "guild_settings")
	s.cacheIdx = datastore.Register[*CacheEntry](db, "cache_entries")

	if err := db.Open(); err != nil {
		return nil, err
	}
	return s, nil
}

// Close compacts and releases the directory lock. Safe to call twice.
func (s *Storage) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

// guildSettings returns the guild's settings, or a blank set for an unknown
// guild. The returned value is a private copy: mutate it and Put it back.
func (s *Storage) guildSettings(guildID string) *GuildSettings {
	if g, ok := s.settings.Get(guildID); ok {
		return g
	}
	return &GuildSettings{GuildID: guildID}
}
