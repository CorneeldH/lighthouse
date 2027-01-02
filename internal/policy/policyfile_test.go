package policy

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRead(t *testing.T) {
	tests := []struct {
		name    string
		content *string
		want    File
		wantErr bool
	}{
		{"format 1", ptr("format = 1\n"), File{Format: 1}, false},
		{"unknown keys and tables ignored", ptr("format = 1\nfoo = \"bar\"\n[extra]\nx = 2\n"), File{Format: 1}, false},
		{"missing file", nil, File{}, true},
		{"missing format", ptr("foo = 1\n"), File{}, true},
		{"format 2", ptr("format = 2\n"), File{}, true},
		{"invalid toml", ptr("format = \n"), File{}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := writePolicy(t, tt.content)
			got, err := Read(dir)
			if tt.wantErr {
				requireNamesPolicyToml(t, err)
				return
			}
			if err != nil || got != tt.want {
				t.Fatalf("Read = %v, %v; want %v", got, err, tt.want)
			}
		})
	}
}

func writePolicy(t *testing.T, content *string) string {
	t.Helper()
	dir := t.TempDir()
	if content == nil {
		return dir
	}
	if err := os.WriteFile(filepath.Join(dir, "policy.toml"), []byte(*content), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func requireNamesPolicyToml(t *testing.T, err error) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), "policy.toml") {
		t.Fatalf("err = %v, want one naming policy.toml", err)
	}
}

func ptr(s string) *string { return &s }
