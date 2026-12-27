package hooks

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// appendHookLog adds one `COULD NOT CHECK` line for hook to the log at path. It never fails
// loudly: a log that cannot be written is dropped, so a hook still never blocks.
func appendHookLog(path, hook, msg string) {
	if os.MkdirAll(filepath.Dir(path), 0o700) != nil {
		return
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer func() { _ = f.Close() }()
	msg = strings.ReplaceAll(strings.ReplaceAll(msg, "\r", " "), "\n", " ")
	_, _ = fmt.Fprintf(f, "%s %s: COULD NOT CHECK — %s\n", time.Now().UTC().Format(time.RFC3339), hook, msg)
}
