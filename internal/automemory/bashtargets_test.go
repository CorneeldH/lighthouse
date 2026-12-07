package automemory

import (
	"reflect"
	"testing"
)

func TestWriteTargets(t *testing.T) {
	const m = "/h/.claude/projects/p/memory/a.md"
	tests := []struct {
		name string
		cmd  string
		want []string
	}{
		{"redirect", "echo x > " + m, []string{m}},
		{"append", "echo x >> " + m, []string{m}},
		{"glued redirect", "echo x >" + m, []string{m}},
		{"quoted redirect", `echo x > "` + m + `"`, []string{m}},
		{"tee", "printf x | tee -a " + m, []string{m}},
		{"cp", "cp a.md " + m, []string{m}},
		{"mv", "mv a " + m, []string{"a", m}},
		{"mv from memory", "mv " + m + " out/a.md", []string{m, "out/a.md"}},
		{"rm", "rm -f " + m, []string{m}},
		{"touch", "touch " + m, []string{m}},
		{"mkdir", "mkdir -p /h/.claude/projects/p/memory", []string{"/h/.claude/projects/p/memory"}},
		{"sed -i", "sed -i 's/a/b/' " + m, []string{m}},
		{"heredoc", "cat > " + m + " <<'EOF'\nx\nEOF", []string{m}},
		{"dev null", "cat " + m + " 2>/dev/null", nil},
		{"fd dup", "ls /h/.claude/projects/p/memory 2>&1", nil},
		{"other redirect", "grep foo " + m + " > /tmp/out", []string{"/tmp/out"}},
		{"cp from memory", "cp " + m + " out/a.md", []string{"out/a.md"}},
		{"and chain", "cd x && echo y > " + m, []string{m}},
		{"git status", "git status", nil},
		{"home unexpanded", "echo x > $HOME/.claude/projects/p/memory/a.md", []string{"$HOME/.claude/projects/p/memory/a.md"}},
		{"tilde unexpanded", "touch ~/.claude/projects/p/memory/a.md", []string{"~/.claude/projects/p/memory/a.md"}},
		{"semicolon glued", "echo a;rm " + m, []string{m}},
		{"or glued", "false||touch " + m, []string{m}},
		{"pipe glued", "echo a|tee " + m, []string{m}},
		{"sudo prefix", "sudo tee " + m, []string{m}},
		{"command prefix", "command rm " + m, []string{m}},
		{"assignment prefix", "X=1 touch " + m, []string{m}},
		{"tee quoted path", `tee "/h/my dir/a.md"`, []string{"/h/my dir/a.md"}},
		{"sed without -i", "sed 's/a/b/' " + m, nil},
		{"stderr append", "cmd 2>> " + m, []string{m}},
		{"both redirect", "cmd &> " + m, []string{m}},
		{"background not redirect", "sleep 1 & touch " + m, []string{m}},
		{"quoted separator", `echo "a;b" > ` + m, []string{m}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := WriteTargets(tt.cmd)
			if len(got) == 0 && len(tt.want) == 0 {
				return
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("WriteTargets(%q) = %q, want %q", tt.cmd, got, tt.want)
			}
		})
	}
}

func TestTokenize(t *testing.T) {
	w := func(s string) token { return token{tokWord, s} }
	sep := func(s string) token { return token{tokSep, s} }
	rd := func(s string) token { return token{tokRedirect, s} }
	tests := []struct {
		name string
		in   string
		want []token
	}{
		{"empty", "", nil},
		{"only blanks", " \t\r ", nil},
		{"empty quotes are a word", `''`, []token{w("")}},
		{"empty double quotes between words", `a "" b`, []token{w("a"), w(""), w("b")}},
		{"unterminated single quote", `echo 'abc`, []token{w("echo"), w("abc")}},
		{"unterminated double quote", `echo "a b`, []token{w("echo"), w("a b")}},
		{"lone quote", `'`, []token{w("")}},
		{"quote glued to word", `a"b c"d`, []token{w("ab cd")}},
		{"other quote inside quote", `"it's"`, []token{w("it's")}},
		{"quoted separators and redirect", `'a;b|c&d>e'`, []token{w("a;b|c&d>e")}},
		{"newline separator", "a\nb", []token{w("a"), sep("\n"), w("b")}},
		{"semicolon", "a;b", []token{w("a"), sep(";"), w("b")}},
		{"single pipe", "a|b", []token{w("a"), sep("|"), w("b")}},
		{"double pipe is one separator", "a||b", []token{w("a"), sep("|"), w("b")}},
		{"semicolon before pipe stays two separators", "a;|b", []token{w("a"), sep(";"), sep("|"), w("b")}},
		{"pipe at end", "a|", []token{w("a"), sep("|")}},
		{"and and", "a&&b", []token{w("a"), sep("&"), w("b")}},
		{"single ampersand", "a & b", []token{w("a"), sep("&"), w("b")}},
		{"ampersand at end", "a&", []token{w("a"), sep("&")}},
		{"ampersand alone", "&", []token{sep("&")}},
		{"both redirect", "&>f", []token{rd("&>"), w("f")}},
		{"both redirect append", "&>>f", []token{rd("&>>"), w("f")}},
		{"both redirect after word is background", "a&>f", []token{w("a"), sep("&"), rd(">"), w("f")}},
		{"both redirect after quoted empty word", `''&>f`, []token{w(""), sep("&"), rd(">"), w("f")}},
		{"both redirect after blank", "a &>f", []token{w("a"), rd("&>"), w("f")}},
		{"redirect", "a>f", []token{w("a"), rd(">"), w("f")}},
		{"append", "a>>f", []token{w("a"), rd(">>"), w("f")}},
		{"redirect at end", "a>", []token{w("a"), rd(">")}},
		{"stderr redirect", "a 2>f", []token{w("a"), rd("2>"), w("f")}},
		{"stderr append", "a 2>>f", []token{w("a"), rd("2>>"), w("f")}},
		{"stderr redirect glued to word", "a2>f", []token{w("a2"), rd(">"), w("f")}},
		{"quoted two is not a descriptor", `"2">f`, []token{w("2"), rd(">"), w("f")}},
		{"two glued to other digit", "22>f", []token{w("22"), rd(">"), w("f")}},
		{"descriptor duplication", "a 2>&1", []token{w("a"), rd("2>"), w("&1")}},
		{"redirect then ampersand word", "a >&2", []token{w("a"), rd(">"), w("&2")}},
		{"append then ampersand word", "a >>&2", []token{w("a"), rd(">>"), w("&2")}},
		{"carriage return separates words", "a\rb", []token{w("a"), w("b")}},
		{"trailing word is flushed", "a b", []token{w("a"), w("b")}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tokenize(tt.in)
			if len(got) == 0 && len(tt.want) == 0 {
				return
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("tokenize(%q) = %v, want %v", tt.in, got, tt.want)
			}
		})
	}
}
