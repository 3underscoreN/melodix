package middleware

import (
	"context"
	"testing"

	"github.com/keshon/command"
	"github.com/rs/zerolog"

	"github.com/keshon/melodix/internal/discord/adapter"
	"github.com/keshon/melodix/internal/storage"
)

// fakeCommand is the minimum an adapter.Handler needs.
type fakeCommand struct{}

func (fakeCommand) Name() string                               { return "fake" }
func (fakeCommand) Description() string                        { return "a stand-in command" }
func (fakeCommand) Group() string                              { return "test" }
func (fakeCommand) Category() string                           { return "test" }
func (fakeCommand) UserPermissions() []int64                   { return nil }
func (fakeCommand) Run(*adapter.SlashInteractionContext) error { return nil }

// buttonCommand is a command with a component handler, like /search.
type buttonCommand struct {
	fakeCommand
	clicks *int
}

func (b buttonCommand) Group() string { return "music" }

func (b buttonCommand) Component(*adapter.ComponentInteractionContext) error {
	*b.clicks++
	return nil
}

func fullChain() []command.Middleware {
	return []command.Middleware{
		WithGroupAccessCheck(),
		WithGuildOnly(),
		WithUserPermissionCheck(),
	}
}

func clickThroughChain(t *testing.T, stor *storage.Storage) int {
	t.Helper()
	clicks := 0
	c := command.Apply(&adapter.Adapter{Cmd: buttonCommand{clicks: &clicks}}, fullChain()...)
	inv := &command.Invocation{Data: &adapter.ComponentInteractionContext{
		Invoker:     adapter.Invoker{GuildID: "g1", ChannelID: "c1", UserID: "u1"},
		ComponentID: "fake:1",
		Storage:     stor,
		AppLog:      zerolog.Nop(),
	}}
	if err := c.Run(context.Background(), inv); err != nil {
		t.Fatalf("run: %v", err)
	}
	return clicks
}

func newStorage(t *testing.T) *storage.Storage {
	t.Helper()
	stor, err := storage.NewStorage(t.TempDir(), zerolog.Nop())
	if err != nil {
		t.Fatalf("storage: %v", err)
	}
	t.Cleanup(func() { _ = stor.Close() })
	return stor
}

// A button goes through the same middleware as the command that posted it.
// Disabling a group has to disable its buttons too: a chooser posted before
// the admin switched music off would otherwise go on starting playback.
func TestAClickInADisabledGroupIsRefused(t *testing.T) {
	stor := newStorage(t)
	if err := stor.DisableGroup("g1", "music"); err != nil {
		t.Fatalf("disable: %v", err)
	}
	if got := clickThroughChain(t, stor); got != 0 {
		t.Fatalf("handler ran %d times in a disabled group, want 0", got)
	}
}
