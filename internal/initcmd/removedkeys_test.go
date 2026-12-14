package initcmd

import (
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/config"
)

func TestUpgradeRemovesRemovedKey(t *testing.T) {
	old := config.RemovedKeys
	t.Cleanup(func() { config.RemovedKeys = old })
	config.RemovedKeys = append(append([]config.RemovedKey{}, old...),
		config.RemovedKey{Table: "paths", Key: "legacy", Version: "v9"})
	root := newRepo(t)
	initYes(t, root)
	write(t, root, "lighthouse.toml", strings.Replace(read(t, root, "lighthouse.toml"), "[paths]\n", "[paths]\nlegacy = \"x\"\n", 1))
	r := run(t, root, "", all(upgrade, yes))
	if r.code != 0 {
		t.Fatalf("rc %d err %q", r.code, r.err)
	}
	got := read(t, root, "lighthouse.toml")
	if strings.Contains(got, "legacy") {
		t.Fatalf("key still there:\n%s", got)
	}
	if !strings.Contains(r.err, "[paths] legacy") {
		t.Fatalf("no report:\n%s", r.err)
	}
	if _, err := config.Load(root + "/lighthouse.toml"); err != nil {
		t.Fatal(err)
	}
	if r2 := run(t, root, "", upgrade); r2.code != 0 || r2.out != "No changes.\n" {
		t.Fatalf("second upgrade: rc %d out %q err %q", r2.code, r2.out, r2.err)
	}
}

func TestUpgradeRemovesPathsHistory(t *testing.T) {
	root := newRepo(t)
	initYes(t, root)
	body := read(t, root, "lighthouse.toml")
	body = strings.Replace(body, "[paths]\n", "[paths]\nhistory = \"old/history.md\"\n", 1)
	if !strings.Contains(body, "history = ") {
		t.Fatal("no [paths] table to extend")
	}
	write(t, root, "lighthouse.toml", body)
	r := run(t, root, "", all(upgrade, yes))
	if r.code != 0 {
		t.Fatalf("rc %d err %q", r.code, r.err)
	}
	got := read(t, root, "lighthouse.toml")
	if strings.Contains(got, "history") || !strings.Contains(got, "specs = ") {
		t.Fatalf("lighthouse.toml:\n%s", got)
	}
}

func TestUpgradeWarnsForDottedRemovedKey(t *testing.T) {
	root := newRepo(t)
	initYes(t, root)
	body := "paths.history = \"old/history.md\"\n" + read(t, root, "lighthouse.toml")
	write(t, root, "lighthouse.toml", body)
	r := run(t, root, "", all(upgrade, yes))
	if r.code != 0 || !strings.Contains(r.err, "paths.history") || !strings.Contains(r.err, "met de hand") {
		t.Fatalf("rc %d err %q", r.code, r.err)
	}
	if !strings.Contains(read(t, root, "lighthouse.toml"), "paths.history = ") {
		t.Fatal("the dotted key must stay")
	}
}
