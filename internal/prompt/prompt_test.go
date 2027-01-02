package prompt

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

func TestConfirm(t *testing.T) {
	cases := []struct {
		name, in string
		want     bool
	}{
		{"y", "y\n", true},
		{"YES", "YES\n", true},
		{"padded", " y \n", true},
		{"n", "n\n", false},
		{"empty line", "\n", false},
		{"EOF", "", false},
		{"yep", "yep\n", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var out bytes.Buffer
			got := NewReader(strings.NewReader(c.in)).Confirm(&out, "Proceed? ")
			if got != c.want {
				t.Errorf("Confirm(%q) = %v, want %v", c.in, got, c.want)
			}
			if !strings.HasPrefix(out.String(), "Proceed? ") {
				t.Errorf("out = %q, want the question", out.String())
			}
			if !c.want && !strings.HasSuffix(out.String(), "\n") {
				t.Errorf("out = %q, want a trailing newline after a non-yes answer", out.String())
			}
		})
	}
}

func TestSharedReader(t *testing.T) {
	r := NewReader(strings.NewReader("y\n"))
	var out bytes.Buffer
	if !r.Confirm(&out, "a? ") {
		t.Error("first Confirm = false, want true")
	}
	if r.Confirm(&out, "b? ") {
		t.Error("second Confirm = true, want false")
	}
}

func TestLine(t *testing.T) {
	var out bytes.Buffer
	if got := NewReader(strings.NewReader("Http://X\n")).Line(&out, "url? "); got != "Http://X" {
		t.Errorf("Line = %q, want Http://X", got)
	}
	if out.String() != "url? \n" {
		t.Errorf("out = %q, want question and newline", out.String())
	}
	var eofOut bytes.Buffer
	if got := NewReader(strings.NewReader("")).Line(&eofOut, "url? "); got != "" {
		t.Errorf("Line at EOF = %q, want empty", got)
	}
	if eofOut.String() != "url? \n" {
		t.Errorf("out at EOF = %q, want question and newline", eofOut.String())
	}
}

func TestPayloadNonTerminal(t *testing.T) {
	if err := Payload(strings.NewReader("{}")); err != nil {
		t.Errorf("strings.Reader: %v", err)
	}
	null, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = null.Close() }()
	if err := Payload(null); err != nil {
		t.Errorf("devnull: %v", err)
	}
	pr, pw, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = pr.Close() }()
	defer func() { _ = pw.Close() }()
	if err := Payload(pr); err != nil {
		t.Errorf("pipe: %v", err)
	}
}

func TestPayloadTerminal(t *testing.T) {
	restore := SetTerminalCheck(func(int) bool { return true })
	defer restore()
	f, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	err = Payload(f)
	if err == nil || !strings.Contains(err.Error(), "expects a payload on stdin, not a terminal") {
		t.Errorf("err = %v", err)
	}
	if err := Payload(strings.NewReader("")); err != nil {
		t.Errorf("non-file reader: %v", err)
	}
}

func TestIsTerminalOfANonFileOnlyWhenStubbed(t *testing.T) {
	if IsTerminal(strings.NewReader("")) {
		t.Error("a non-file reader is a terminal without a stub")
	}
	restore := SetTerminalCheck(func(fd int) bool { return fd == 0 })
	if !IsTerminal(strings.NewReader("")) {
		t.Error("the stubbed check says fd 0 is a terminal")
	}
	f, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if IsTerminal(f) {
		t.Error("a file is judged by its own descriptor, not by fd 0")
	}
	restore()
	if IsTerminal(strings.NewReader("")) {
		t.Error("restore kept the stub")
	}
}

func TestAnswerTellsEOFFromAnEmptyLine(t *testing.T) {
	r := NewReader(strings.NewReader("\n f \nq"))
	var out strings.Builder
	for _, want := range []struct {
		line string
		eof  bool
	}{{"", false}, {"f", false}, {"q", false}, {"", true}} {
		line, eof := r.Answer(&out, "> ")
		if line != want.line || eof != want.eof {
			t.Errorf("Answer = %q, %v; want %q, %v", line, eof, want.line, want.eof)
		}
	}
	if got := out.String(); got != "> > > > \n" {
		t.Errorf("out = %q, want the questions and a newline after EOF only", got)
	}
}
