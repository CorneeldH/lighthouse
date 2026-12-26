package sensitiverefs

import (
	"regexp"
	"strings"
	"testing"

	"github.com/BurntSushi/toml"
)

// ipv4Rule is the id of the IPv4 rule of SeedConfig.
const ipv4Rule = "ipv4"

// seedRule is one rule of SeedConfig as gitleaks reads it.
type seedRule struct {
	ID         string `toml:"id"`
	Regex      string `toml:"regex"`
	Allowlists []struct {
		Regexes []string `toml:"regexes"`
	} `toml:"allowlists"`
}

// seedRules decodes SeedConfig into its rules by id.
func seedRules(t *testing.T) map[string]seedRule {
	t.Helper()
	var c struct {
		Rules []seedRule `toml:"rules"`
	}
	if _, err := toml.Decode(SeedConfig, &c); err != nil {
		t.Fatal(err)
	}
	rules := map[string]seedRule{}
	for _, r := range c.Rules {
		rules[r.ID] = r
	}
	return rules
}

// allowed reports whether a regex of an allowlist of r matches value.
func allowed(t *testing.T, r seedRule, value string) bool {
	t.Helper()
	for _, a := range r.Allowlists {
		for _, re := range a.Regexes {
			if regexp.MustCompile(re).MatchString(value) {
				return true
			}
		}
	}
	return false
}

// Red when the seed extends the gitleaks defaults (a secret rule would then fire as sensitive-refs), misses a rule
// for IPv4, tailnet names or home paths, or does not allow the RFC 5737 and loopback addresses.
func TestSensitiveRefsSeed_NoUseDefault_HasIPv4TailnetHomePath_AllowsDocRanges(t *testing.T) {
	if strings.Contains(SeedConfig, "useDefault") {
		t.Error("seed holds useDefault")
	}
	rules := seedRules(t)
	for id, sample := range map[string]string{ipv4Rule: "10.1.2.3", "tailnet-name": "box.tail1234.ts.net", "home-path": "/home/alice/"} {
		r, ok := rules[id]
		if !ok {
			t.Errorf("no rule %q", id)
			continue
		}
		if !regexp.MustCompile(r.Regex).MatchString(sample) {
			t.Errorf("rule %q does not match %q", id, sample)
		}
	}
	for _, ip := range []string{"192.0.2.10", "198.51.100.7", "203.0.113.255", "127.0.0.1"} {
		if !allowed(t, rules[ipv4Rule], ip) {
			t.Errorf("ipv4 does not allow %s", ip)
		}
	}
	for _, ip := range []string{"10.1.2.3", "192.0.3.1", "203.0.114.5"} {
		if allowed(t, rules[ipv4Rule], ip) {
			t.Errorf("ipv4 allows %s", ip)
		}
	}
}
