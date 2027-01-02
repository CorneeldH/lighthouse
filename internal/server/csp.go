package server

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"io/fs"
	"regexp"
	"strings"
)

var (
	scriptElement = regexp.MustCompile(`(?is)<script\b([^>]*)>(.*?)</script>`)
	srcAttribute  = regexp.MustCompile(`(?i)(^|\s)src\s*=`)
)

// inlineScriptHashes returns a CSP source token ('sha256-<base64>') for every
// inline <script> of html, in document order. Scripts with a src attribute or
// an empty body are skipped; the body is hashed byte for byte.
func inlineScriptHashes(html []byte) []string {
	var tokens []string
	for _, m := range scriptElement.FindAllSubmatch(html, -1) {
		if srcAttribute.Match(m[1]) || len(m[2]) == 0 {
			continue
		}
		// Browsers normalise CR and CRLF to LF while parsing; hash what the script engine sees.
		body := bytes.ReplaceAll(bytes.ReplaceAll(m[2], []byte("\r\n"), []byte("\n")), []byte("\r"), []byte("\n"))
		sum := sha256.Sum256(body)
		tokens = append(tokens, "'sha256-"+base64.StdEncoding.EncodeToString(sum[:])+"'")
	}
	return tokens
}

// contentSecurityPolicy is the policy of the index page: only own files and
// the inline scripts of html (by hash) may run.
func contentSecurityPolicy(html []byte) string {
	script := strings.Join(append([]string{"'self'"}, inlineScriptHashes(html)...), " ")
	return strings.Join([]string{
		"default-src 'self'",
		"script-src " + script,
		"style-src 'self'",
		"object-src 'none'",
		"base-uri 'none'",
		"form-action 'self'",
		"frame-ancestors 'none'",
	}, "; ")
}

// indexPolicy is the policy for the index.html of site; empty when there is none.
func indexPolicy(site fs.FS) string {
	index, err := fs.ReadFile(site, "index.html")
	if err != nil {
		return ""
	}
	return contentSecurityPolicy(index)
}
