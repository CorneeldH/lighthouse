package otelenv

import (
	"strings"
	"testing"
)

func TestMergeAttributes_keepsUserPairsVerbatim(t *testing.T) {
	got := MergeAttributes("team=a%2Cb,env=dev", "o/r")
	want := "team=a%2Cb,env=dev,lighthouse.repo=o/r"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestMergeAttributes_replacesOwnKey(t *testing.T) {
	got := MergeAttributes("lighthouse.repo=old,x=1", "o/r")
	want := "lighthouse.repo=o/r,x=1"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestMergeAttributes_emptyUser(t *testing.T) {
	if got := MergeAttributes("", "o/r"); got != "lighthouse.repo=o/r" {
		t.Fatalf("got %q", got)
	}
}

func TestSharedEnv_noUserValue(t *testing.T) {
	seen := map[string]string{}
	for _, p := range SharedEnv("o/r") {
		seen[p.Key] = p.Value
		if p.Key == KeyEndpoint {
			if p.Value != LocalEndpoint {
				t.Errorf("endpoint %q, want %q", p.Value, LocalEndpoint)
			}
			continue
		}
		if strings.Contains(p.Value, "@") || strings.Contains(p.Value, "://") {
			t.Errorf("%s carries %q", p.Key, p.Value)
		}
	}
	if seen[KeyAttributes] != "lighthouse.repo=o/r" {
		t.Errorf("attributes %q", seen[KeyAttributes])
	}
	if seen[KeyEnable] != "1" || seen[KeyProtocol] != "http/protobuf" {
		t.Errorf("unexpected env %v", seen)
	}
}

func TestSharedEnv_noRepo(t *testing.T) {
	for _, p := range SharedEnv("") {
		if p.Key == KeyAttributes {
			t.Fatalf("%s present without repo", KeyAttributes)
		}
	}
}

func TestFingerprint_stable(t *testing.T) {
	a, b := Fingerprint("x"), Fingerprint("x")
	if a != b {
		t.Fatal("not stable")
	}
	if !strings.HasPrefix(a, "sha256:") {
		t.Fatalf("prefix: %q", a)
	}
	if a == Fingerprint("y") {
		t.Fatal("different input, same output")
	}
}
