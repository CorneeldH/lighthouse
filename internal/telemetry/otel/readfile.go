// Package otel reads the OTLP files that a harness writes and keeps track of how far
// each file has been read.
package otel

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
)

// maxLineBytes is the longest line ReadNew accepts.
const maxLineBytes = 16 << 20

// FileState is what is stored per file in otel_files.
type FileState struct{ Inode, Size, Offset, Untranslated, Ignored int64 }

// ReadNew returns the complete new lines of the file at path since state, with NUL bytes
// removed and empty lines dropped, and the state to store once they are processed.
// It reads from the start when the file is not known, has another inode or got shorter than
// the stored offset; Untranslated and Ignored are then reset to 0.
func ReadNew(path string, state FileState, known bool) (lines [][]byte, next FileState, err error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, FileState{}, err
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return nil, FileState{}, err
	}
	next = FileState{Inode: inodeOf(info), Size: info.Size(), Untranslated: state.Untranslated, Ignored: state.Ignored}
	if !known || next.Inode != state.Inode || next.Size < state.Offset {
		state = FileState{}
		next.Untranslated, next.Ignored = 0, 0
	}
	if _, err := f.Seek(state.Offset, io.SeekStart); err != nil {
		return nil, FileState{}, err
	}
	lines, consumed, err := readLines(bufio.NewReader(f))
	next.Offset = state.Offset + consumed
	if err != nil {
		return nil, FileState{}, fmt.Errorf("%s at offset %d: %w", path, next.Offset, err)
	}
	return lines, next, nil
}

// readLines returns the lines that end in a newline, NUL bytes removed and empty lines
// dropped, and the number of bytes those lines took up.
func readLines(r *bufio.Reader) (lines [][]byte, consumed int64, err error) {
	for {
		raw, err := readLine(r)
		if errors.Is(err, io.EOF) {
			return lines, consumed, nil
		}
		if err != nil {
			return nil, consumed, err
		}
		consumed += int64(len(raw))
		line := bytes.TrimRight(bytes.ReplaceAll(raw, []byte{0}, nil), "\r\n")
		if len(line) > 0 {
			lines = append(lines, line)
		}
	}
}

// readLine returns one line including its newline; io.EOF means no complete line is left.
func readLine(r *bufio.Reader) ([]byte, error) {
	var line []byte
	for {
		chunk, err := r.ReadSlice('\n')
		line = append(line, chunk...)
		if len(line) > maxLineBytes {
			return nil, fmt.Errorf("line longer than %d bytes", maxLineBytes)
		}
		if !errors.Is(err, bufio.ErrBufferFull) {
			return line, err
		}
	}
}
