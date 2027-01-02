package policy

import "testing"

func TestParseSource(t *testing.T) {
	cases := []struct {
		in   string
		want Source
	}{
		{"github:o/r/orgs/x", Source{"https://github.com/o/r.git", "orgs/x"}},
		{"github:o/r", Source{"https://github.com/o/r.git", ""}},
		{"/tmp/r#a/b", Source{"/tmp/r", "a/b"}},
		{"file:///tmp/r", Source{"/tmp/r", ""}},
		{"/tmp/r#.", Source{"/tmp/r", ""}},
		{"https://example.com/r.git#a", Source{"https://example.com/r.git", "a"}},
		{"git@example.com:o/r.git", Source{"git@example.com:o/r.git", ""}},
	}
	for _, c := range cases {
		got, err := ParseSource(c.in)
		if err != nil || got != c.want {
			t.Errorf("ParseSource(%q) = %+v, %v; want %+v", c.in, got, err, c.want)
		}
	}
	for _, bad := range []string{"", "github:o", "/tmp/r#../x", "/tmp/r#/abs", "github:o/r/a/../../b",
		"--upload-pack=touch x;", "-c", "file://--upload-pack=x", "file://rel/dir",
		"rel/dir", "./r#a", "../r", "r", "ext::sh -c touch% x"} {
		if _, err := ParseSource(bad); err == nil {
			t.Errorf("ParseSource(%q): want error", bad)
		}
	}
}

func TestValidRef(t *testing.T) {
	ok := "0123456789abcdef0123456789abcdef01234567"
	if !ValidRef(ok) {
		t.Error("40 lowercase hex must be valid")
	}
	for _, bad := range []string{"", ok[:39], ok + "a", "0123456789ABCDEF0123456789abcdef01234567"} {
		if ValidRef(bad) {
			t.Errorf("ValidRef(%q) = true", bad)
		}
	}
}

func TestSourceKey(t *testing.T) {
	s := Source{"/tmp/r", "a"}
	ref := "0123456789abcdef0123456789abcdef01234567"
	k := s.Key(ref)
	if len(k) != len(ref)+1+8 || k[:41] != ref+"-" {
		t.Errorf("Key = %q", k)
	}
	if want := ref + "-903a1a48"; k != want {
		t.Errorf("Key = %q, want %q", k, want)
	}
	if k == (Source{"/tmp/r", "b"}).Key(ref) {
		t.Error("key must depend on path")
	}
}
