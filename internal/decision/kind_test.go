package decision

import "testing"

func TestClassifyPR(t *testing.T) {
	ids := BotIdentities{CIBot: "paia-bot[bot]", Operator: "tick-user"}
	cases := []struct {
		name     string
		author   string
		head     string
		fork     bool
		ids      BotIdentities
		wantKind PRKind
		wantOK   bool
	}{
		{"dependabot", "dependabot[bot]", "dependabot/go_modules/x", false, ids, KindDependabot, true},
		{"release", "paia-bot[bot]", "release-bot/v1.2.3", false, ids, KindRelease, true},
		{"pins", "paia-bot[bot]", "pins/pack-core-x", false, ids, KindPins, true},
		{"scheduled", "tick-user", "scheduled/nightly-20260101T0300-1", false, ids, KindScheduled, true},
		{"dependabot branch, human author", "alice", "dependabot/x", false, ids, "", false},
		{"dependabot author, other branch", "dependabot[bot]", "feature/x", false, ids, "", false},
		{"release branch, wrong author", "alice", "release-bot/v1", false, ids, "", false},
		{"release author, other branch", "paia-bot[bot]", "feature/x", false, ids, "", false},
		{"scheduled branch, ci bot author", "paia-bot[bot]", "scheduled/x-1-1", false, ids, "", false},
		{"fork with good dependabot pair", "dependabot[bot]", "dependabot/x", true, ids, "", false},
		{"fork with good release pair", "paia-bot[bot]", "release-bot/v1", true, ids, "", false},
		{"empty CIBot", "", "release-bot/v1", false, BotIdentities{Operator: "tick-user"}, "", false},
		{"empty CIBot pins", "", "pins/x", false, BotIdentities{Operator: "tick-user"}, "", false},
		{"empty Operator", "", "scheduled/x-1-1", false, BotIdentities{CIBot: "paia-bot[bot]"}, "", false},
		{"pins branch, wrong author", "alice", "pins/x", false, ids, "", false},
		{"release branch, author set, empty CIBot", "alice", "release-bot/x", false, BotIdentities{Operator: "tick-user"}, "", false},
		{"same login: release", "same-bot", "release-bot/v1", false, BotIdentities{CIBot: "same-bot", Operator: "same-bot"}, KindRelease, true},
		{"same login: pins", "same-bot", "pins/x", false, BotIdentities{CIBot: "same-bot", Operator: "same-bot"}, KindPins, true},
		{"same login: scheduled", "same-bot", "scheduled/x-1-1", false, BotIdentities{CIBot: "same-bot", Operator: "same-bot"}, KindScheduled, true},
		{"dependabot needs no identity", "dependabot[bot]", "dependabot/x", false, BotIdentities{}, KindDependabot, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			k, ok := ClassifyPR(c.author, c.head, c.fork, c.ids)
			if k != c.wantKind || ok != c.wantOK {
				t.Fatalf("ClassifyPR(%q, %q, fork=%v) = (%q, %v), want (%q, %v)",
					c.author, c.head, c.fork, k, ok, c.wantKind, c.wantOK)
			}
		})
	}
}
