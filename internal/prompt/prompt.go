// Package prompt reads answers and payloads from a shared input stream.
package prompt

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"golang.org/x/term"
)

// isTerminal is a variable so a test can stub the terminal check.
var isTerminal = term.IsTerminal

// SetTerminalCheck replaces the terminal check and returns a function that restores it.
// Test only; not for parallel tests.
func SetTerminalCheck(f func(fd int) bool) (restore func()) {
	old := isTerminal
	isTerminal = f
	return func() { isTerminal = old }
}

// Reader reads answers line by line from one buffered stream, so several
// prompts over the same input never lose buffered bytes.
type Reader struct {
	br *bufio.Reader
}

// NewReader wraps in in a single buffered reader.
func NewReader(in io.Reader) *Reader {
	return &Reader{br: bufio.NewReader(in)}
}

func (r *Reader) readLine() string {
	// A read error other than EOF is treated like EOF: the answer is what was read so far.
	line, _ := r.br.ReadString('\n')
	return strings.TrimSpace(line)
}

// Confirm writes question to out and reads one line. Only y or yes
// (case-insensitive) is true; anything else, EOF included, is false and is
// followed by a newline on out.
func (r *Reader) Confirm(out io.Writer, question string) bool {
	// A failed prompt write is not actionable, so write errors are ignored here.
	_, _ = fmt.Fprint(out, question)
	switch strings.ToLower(r.readLine()) {
	case "y", "yes":
		return true
	}
	_, _ = fmt.Fprintln(out)
	return false
}

// Line writes question to out, reads one line, writes a newline and returns the
// trimmed line with its case intact. EOF gives "".
func (r *Reader) Line(out io.Writer, question string) string {
	_, _ = fmt.Fprint(out, question)
	answer := r.readLine()
	_, _ = fmt.Fprintln(out)
	return answer
}

// Payload fails when in is a terminal: a command that expects a payload on
// stdin would otherwise wait for the user to type it.
func Payload(in io.Reader) error {
	if f, ok := in.(*os.File); ok && isTerminal(int(f.Fd())) {
		return errors.New("expects a payload on stdin, not a terminal")
	}
	return nil
}
