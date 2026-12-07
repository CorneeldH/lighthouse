package cli

import (
	"bytes"
	"context"
	"io"
	"testing"
)

// A command that ends closes the forge cache it opened: Windows cannot delete forge-cache.db
// (a TempDir) while it is open.
func TestExecuteClosesForgeCache(t *testing.T) {
	state := t.TempDir()
	o := newForgeOpener(func(k string) string {
		if k == "XDG_STATE_HOME" {
			return state
		}
		return ""
	}, "")
	store := o.cache.Store()
	if store == nil {
		t.Fatal("no cache store")
	}
	root := NewRoot(bytes.NewReader(nil), io.Discard, io.Discard)
	root.SetArgs([]string{"version"})
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.Get(context.Background(), "k"); err == nil {
		t.Error("cache still open after the command ended")
	}
}
