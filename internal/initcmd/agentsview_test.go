package initcmd

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/agentsview"
	"github.com/CorneeldH/lighthouse/internal/prompt"
)

const hostBase = "# mine\n[host]\nname = \"box\"\n"

type avRun struct {
	path          string
	out, err      bytes.Buffer
	probed        []string
	reachableURLs map[string]bool
}

// newAV sets up a host.toml with content ("" means no file) and a probe that reaches only urls.
func newAV(t *testing.T, content string, urls ...string) *avRun {
	t.Helper()
	r := &avRun{path: filepath.Join(t.TempDir(), "host.toml"), reachableURLs: map[string]bool{}}
	for _, u := range urls {
		r.reachableURLs[u] = true
	}
	if content != "" {
		if err := os.WriteFile(r.path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return r
}

func (r *avRun) offer(t *testing.T, answers string, mod func(*Options)) {
	t.Helper()
	o := Options{
		HostTOML:      r.path,
		AgentsViewURL: "http://127.0.0.1:8080",
		Out:           &r.out,
		Err:           &r.err,
		ProbeAgentsView: func(_ context.Context, url string) (bool, error) {
			r.probed = append(r.probed, url)
			return r.reachableURLs[url], nil
		},
	}
	if mod != nil {
		mod(&o)
	}
	if err := offerAgentsview(o, prompt.NewReader(strings.NewReader(answers))); err != nil {
		t.Fatal(err)
	}
}

func (r *avRun) file(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(r.path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func (r *avRun) questions() int { return strings.Count(r.out.String(), "Koppel agentsview") }

func TestOfferAgentsViewYesWritesUrlAndTranscriptURL(t *testing.T) {
	r := newAV(t, hostBase, "http://127.0.0.1:8080")
	r.offer(t, "y\n", nil)
	got := r.file(t)
	for _, want := range []string{"# mine\n", "[agentsview]\nurl = \"http://127.0.0.1:8080\"\n", "[dispatch]\ntranscript_url = \"http://127.0.0.1:8080" + agentsview.SessionPath + "\"\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("host.toml lacks %q:\n%s", want, got)
		}
	}
	if r.questions() != 1 {
		t.Errorf("questions = %d, want 1:\n%s", r.questions(), r.out.String())
	}
	if !strings.Contains(r.out.String(), "+[agentsview]") {
		t.Errorf("no diff shown:\n%s", r.out.String())
	}
	if fi, _ := os.Stat(r.path); fi.Mode().Perm() != 0o600 {
		t.Errorf("mode = %v, want 0600", fi.Mode().Perm())
	}
}

func TestOfferAgentsViewUnreachablePrintsOneLine(t *testing.T) {
	r := newAV(t, hostBase)
	r.offer(t, "y\n", nil)
	if !strings.Contains(r.err.String(), agentsview.InstallLink) || !strings.Contains(r.err.String(), "optioneel") || strings.Count(r.err.String(), "\n") != 1 {
		t.Errorf("err = %q", r.err.String())
	}
	if r.file(t) != hostBase || r.questions() != 0 {
		t.Errorf("file = %q, questions = %d", r.file(t), r.questions())
	}
}

func TestOfferAgentsViewNotAgentsView(t *testing.T) {
	r := newAV(t, hostBase)
	r.offer(t, "y\n", func(o *Options) {
		o.ProbeAgentsView = func(context.Context, string) (bool, error) { return false, nil }
	})
	if r.file(t) != hostBase || !strings.Contains(r.err.String(), agentsview.InstallLink) {
		t.Errorf("file = %q, err = %q", r.file(t), r.err.String())
	}
}

func TestOfferAgentsViewNoWritesDisabledAndNeverAsksAgain(t *testing.T) {
	r := newAV(t, hostBase, "http://127.0.0.1:8080")
	r.offer(t, "nee\n", nil)
	if !strings.HasSuffix(r.file(t), "[agentsview]\nenabled = false\n") || strings.Contains(r.file(t), "transcript_url") {
		t.Fatalf("host.toml:\n%s", r.file(t))
	}
	before := r.questions()
	r.offer(t, "y\n", nil)
	if r.questions() != before {
		t.Errorf("asked again after a no")
	}
	r2 := newAV(t, hostBase+"[agentsview]\nurl = \"http://127.0.0.1:8080\"\n", "http://127.0.0.1:8080")
	r2.offer(t, "y\n", nil)
	if r2.questions() != 0 || len(r2.probed) != 0 {
		t.Errorf("asked or probed with a decision present")
	}
}

func TestOfferAgentsViewKeepsExistingDispatchTable(t *testing.T) {
	base := "[dispatch]\nslots = 2\n# keep\n[host]\nname = \"box\"\n"
	r := newAV(t, base, "http://127.0.0.1:8080")
	r.offer(t, "y\n", nil)
	got := r.file(t)
	if strings.Count(got, "[dispatch]") != 1 || !strings.HasPrefix(got, "[dispatch]\ntranscript_url = ") || !strings.Contains(got, "slots = 2\n# keep\n") {
		t.Errorf("host.toml:\n%s", got)
	}
	keep := "[dispatch]\ntranscript_url = \"https://x/{session}\"\n"
	r = newAV(t, keep, "http://127.0.0.1:8080")
	r.offer(t, "y\n", nil)
	if strings.Count(r.file(t), "transcript_url") != 1 || !strings.Contains(r.file(t), "https://x/{session}") {
		t.Errorf("host.toml:\n%s", r.file(t))
	}
}

func TestOfferAgentsViewUpgradeAsksNothing(t *testing.T) {
	r := newAV(t, hostBase, "http://127.0.0.1:8080")
	r.offer(t, "y\n", func(o *Options) { o.Upgrade = true })
	if r.file(t) != hostBase || r.questions() != 0 || r.out.Len() != 0 {
		t.Errorf("file = %q, out = %q", r.file(t), r.out.String())
	}
	if want := "note: agentsview bereikbaar op http://127.0.0.1:8080; zet in host.toml `[agentsview] url = \"http://127.0.0.1:8080\"` en `[dispatch] transcript_url = \"http://127.0.0.1:8080/sessions/{session}\"`\n"; r.err.String() != want {
		t.Errorf("err = %q", r.err.String())
	}
	r = newAV(t, hostBase)
	r.offer(t, "", func(o *Options) { o.Upgrade = true })
	if r.err.Len() != 0 {
		t.Errorf("err = %q", r.err.String())
	}
	r = newAV(t, hostBase+"[agentsview]\nenabled = false\n", "http://127.0.0.1:8080")
	r.offer(t, "", func(o *Options) { o.Upgrade = true })
	if r.err.Len() != 0 {
		t.Errorf("err = %q", r.err.String())
	}
}

func TestOfferAgentsViewAnswerURL(t *testing.T) {
	r := newAV(t, hostBase, "http://127.0.0.1:8080", "http://127.0.0.1:9000")
	r.offer(t, "http://127.0.0.1:9000/\n", nil)
	if !strings.Contains(r.file(t), "url = \"http://127.0.0.1:9000\"\n") || r.probed[len(r.probed)-1] != "http://127.0.0.1:9000" {
		t.Errorf("probed %v\n%s", r.probed, r.file(t))
	}
	r = newAV(t, hostBase, "http://127.0.0.1:8080")
	r.offer(t, "http://127.0.0.1:9000\n", nil)
	if r.file(t) != hostBase || !strings.Contains(r.err.String(), agentsview.InstallLink) {
		t.Errorf("unreachable answer: file %q err %q", r.file(t), r.err.String())
	}
	for _, a := range []string{"\n", "nee\n", "n\n"} {
		r = newAV(t, hostBase, "http://127.0.0.1:8080")
		r.offer(t, a, nil)
		if !strings.HasSuffix(r.file(t), "[agentsview]\nenabled = false\n") {
			t.Errorf("answer %q:\n%s", a, r.file(t))
		}
	}
}

func TestOfferAgentsViewYesFlagAndMissingFile(t *testing.T) {
	r := newAV(t, hostBase, "http://127.0.0.1:8080")
	r.offer(t, "", func(o *Options) { o.Yes = true })
	if !strings.Contains(r.file(t), "url = \"http://127.0.0.1:8080\"") || r.questions() != 0 {
		t.Errorf("host.toml:\n%s", r.file(t))
	}
	r = newAV(t, "", "http://127.0.0.1:8080")
	r.offer(t, "y\n", nil)
	if _, err := os.Stat(r.path); err == nil || len(r.probed) != 0 || r.err.Len() != 0 {
		t.Errorf("a missing host.toml must stay silent and untouched")
	}
	r.offer(t, "y\n", func(o *Options) { o.HostTOML = "" })
	if len(r.probed) != 0 || r.out.Len() != 0 {
		t.Errorf("an empty HostTOML must stay silent: probed %v, out %q", r.probed, r.out.String())
	}
}

func TestOfferAgentsViewUnusableAnswerChangesNothing(t *testing.T) {
	for _, a := range []string{"http://h with space\n", "maybe\n", "ftp://x\n"} {
		r := newAV(t, hostBase, "http://127.0.0.1:8080")
		r.offer(t, a, nil)
		if r.file(t) != hostBase || !strings.Contains(r.err.String(), "niet herkend") || strings.Count(r.err.String(), "\n") != 1 {
			t.Errorf("answer %q: file %q err %q", a, r.file(t), r.err.String())
		}
	}
}

func TestOfferAgentsViewDispatchHeaderWithComment(t *testing.T) {
	r := newAV(t, "[dispatch] # slots\nslots = 2\n", "http://127.0.0.1:8080")
	r.offer(t, "y\n", nil)
	got := r.file(t)
	if strings.Count(got, "[dispatch]") != 1 || !strings.HasPrefix(got, "[dispatch] # slots\ntranscript_url = ") {
		t.Errorf("host.toml:\n%s", got)
	}
}

func TestOfferAgentsViewSimilarKeyIsNotTranscriptURL(t *testing.T) {
	r := newAV(t, "[dispatch]\ntranscript_url_x = \"a\"\n", "http://127.0.0.1:8080")
	r.offer(t, "y\n", nil)
	if !strings.HasPrefix(r.file(t), "[dispatch]\ntranscript_url = \"http://127.0.0.1:8080") {
		t.Errorf("host.toml:\n%s", r.file(t))
	}
}

func TestOfferAgentsViewUnsafeShapesWriteNothing(t *testing.T) {
	for name, base := range map[string]string{
		"quoted header": "[\"dispatch\"]\nslots = 2\n",
		"spaced header": "[ dispatch ]\nslots = 2\n",
		"dotted key":    "dispatch.slots = 2\n",
		"inline table":  "dispatch = { slots = 2 }\n",
	} {
		r := newAV(t, base, "http://127.0.0.1:8080")
		r.offer(t, "y\n", nil)
		if r.file(t) != base || !strings.Contains(r.err.String(), "niet veilig") || r.questions() != 0 {
			t.Errorf("%s: file %q err %q questions %d", name, r.file(t), r.err.String(), r.questions())
		}
	}
}

func TestOfferAgentsViewKeepsSymlink(t *testing.T) {
	r := newAV(t, hostBase, "http://127.0.0.1:8080")
	link := filepath.Join(t.TempDir(), "link.toml")
	if err := os.Symlink(r.path, link); err != nil {
		t.Skip("no symlinks")
	}
	r.offer(t, "y\n", func(o *Options) { o.HostTOML = link })
	if fi, err := os.Lstat(link); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Errorf("the link was replaced: %v", err)
	}
	if !strings.Contains(r.file(t), "[agentsview]") {
		t.Errorf("target not written:\n%s", r.file(t))
	}
}

func TestRunTrimsAgentsViewURLSlash(t *testing.T) {
	root := newRepo(t)
	host := hostTOMLFor(t)
	if err := os.WriteFile(host, []byte(hostBase), 0o600); err != nil {
		t.Fatal(err)
	}
	var probed []string
	r := run(t, root, "", func(o *Options) {
		o.Yes = true
		o.AgentsViewURL = "http://h:8080//"
		o.ProbeAgentsView = func(_ context.Context, url string) (bool, error) { probed = append(probed, url); return true, nil }
	})
	b, _ := os.ReadFile(host)
	if r.code != 0 || strings.Contains(string(b), "//sessions") || !strings.Contains(string(b), "transcript_url = \"http://h:8080/sessions/{session}\"") {
		t.Errorf("rc %d host.toml:\n%s\n%s", r.code, b, r.err)
	}
}

func TestOfferAgentsViewMultilineStringWithHeaderLineWritesNothing(t *testing.T) {
	base := "[host]\nnotes = \"\"\"\n[dispatch]\nx\n\"\"\"\n"
	r := newAV(t, base, "http://127.0.0.1:8080")
	r.offer(t, "y\n", nil)
	if r.file(t) != base || !strings.Contains(r.err.String(), "niet veilig") {
		t.Errorf("file %q err %q", r.file(t), r.err.String())
	}
}

func TestOfferAgentsViewBadTableGivesOneNote(t *testing.T) {
	base := hostBase + "[agentsview]\nbogus = 1\n"
	r := newAV(t, base, "http://127.0.0.1:8080")
	r.offer(t, "y\n", nil)
	if r.file(t) != base || r.questions() != 0 || !strings.Contains(r.err.String(), "wordt genegeerd") || strings.Count(r.err.String(), "\n") != 1 {
		t.Errorf("file %q err %q", r.file(t), r.err.String())
	}
}
