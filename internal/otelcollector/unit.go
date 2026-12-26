package otelcollector

import (
	"context"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

const (
	systemdRunDir    = "/run/systemd/system"
	systemctlProbe   = 3 * time.Second
	unitQuoteTrigger = " \t\"'\\;"
)

// RenderUnit renders the systemd user unit that runs the collector. The service does not inherit
// the shell environment, so the header values come from the optional (leading "-") envFile.
func RenderUnit(binPath, configPath, envFile string) string {
	var b strings.Builder
	b.WriteString("[Unit]\nDescription=Lighthouse local OpenTelemetry collector\n\n")
	b.WriteString("[Service]\n")
	b.WriteString("ExecStart=" + unitWord(binPath) + " " + unitWord("--config="+configPath) + "\n")
	b.WriteString("EnvironmentFile=-" + unitSpecifiers(envFile) + "\n")
	b.WriteString("UMask=0077\nRestart=on-failure\n\n")
	b.WriteString("[Install]\nWantedBy=default.target\n")
	return b.String()
}

// unitSpecifiers escapes "%", the one thing systemd expands in an EnvironmentFile= path. That
// setting takes the rest of the line as the path (spaces need no quoting; a quote would end up
// in the path and make it relative), and has no $-expansion.
func unitSpecifiers(s string) string {
	return strings.ReplaceAll(s, "%", "%%")
}

// unitWord is a word of ExecStart=: it escapes "%" and "$" (variable expansion) and
// double-quotes the word when it holds a space, a quote, a backslash or a semicolon.
func unitWord(s string) string {
	s = unitSpecifiers(s)
	s = strings.ReplaceAll(s, "$", "$$")
	if strings.ContainsAny(s, unitQuoteTrigger) {
		return strconv.Quote(s)
	}
	return s
}

// HasSystemd reports whether systemd runs as init and `systemctl --user` answers.
func HasSystemd() bool {
	if _, err := os.Stat(systemdRunDir); err != nil {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), systemctlProbe)
	defer cancel()
	return exec.CommandContext(ctx, "systemctl", "--user", "show-environment").Run() == nil
}
