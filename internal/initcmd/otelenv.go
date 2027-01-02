package initcmd

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/created"
	"github.com/CorneeldH/lighthouse/internal/hostconfig"
	"github.com/CorneeldH/lighthouse/internal/localinstall"
	"github.com/CorneeldH/lighthouse/internal/orderedjson"
	"github.com/CorneeldH/lighthouse/internal/otelcollector"
	"github.com/CorneeldH/lighthouse/internal/otelenv"
	"github.com/CorneeldH/lighthouse/internal/prompt"
)

const (
	otelEnvQuestion = "Zet de OTel-omgeving voor Claude Code in de projectinstellingen? [y/n, Enter beslist niets] "
	claudeEnvKey    = "claude_env"
	forwardKey      = "forward"
	envObjectKey    = "env"
	recordSep       = "#"
	// personalSettings holds the value of the user: git must ignore it.
	personalSettings = localinstall.Settings
	otelEnvSkipped   = "note: de OTel-omgeving is niet in de projectinstellingen gezet: "
)

// offerOtelEnv writes the environment that sends Claude Code's telemetry to the local collector
// into the project settings, after offerOtelCollector. The shared part goes to the settings file
// of the run; the user's own OTEL_RESOURCE_ATTRIBUTES, merged, only to a settings.local.json git
// ignores. --upgrade only maintains what created.toml records and never asks. It reports whether
// it wrote a file.
func offerOtelEnv(o Options, in *prompt.Reader, root, repo string) (bool, error) {
	if o.WorktreeOnly {
		return false, nil
	}
	oc, ok := enabledCollector(o)
	if !ok {
		return false, nil
	}
	return offerClaudeEnv(o, in, root, repo, oc)
}

// offerClaudeEnv is the Claude Code half of offerOtelEnv.
func offerClaudeEnv(o Options, in *prompt.Reader, root, repo string, oc hostconfig.OtelCollector) (bool, error) {
	have, found, err := created.Read(root)
	if err != nil {
		return false, err
	}
	on, wrote, err := claudeEnvChosen(o, in, oc, hasClaudeRecord(have.OtelBlocks))
	if err != nil || !on {
		return wrote, err
	}
	proceed, forwarded, err := settleEndpoint(o, in, oc)
	wrote = wrote || forwarded
	if err != nil || !proceed {
		return wrote, err
	}
	envWrote, err := writeOtelEnv(o, root, repo, have, found, oc)
	return wrote || envWrote, err
}

// enabledCollector is the [otel_collector] table when it says yes. A malformed table is quiet
// here: offerOtelCollector has noted it.
func enabledCollector(o Options) (hostconfig.OtelCollector, bool) {
	if o.HostTOML == "" {
		return hostconfig.OtelCollector{}, false
	}
	oc, err := hostconfig.LoadOtelCollector(o.HostTOML)
	return oc, err == nil && oc.Enabled
}

// hasClaudeRecord reports whether created.toml records a key init wrote in a Claude settings file.
func hasClaudeRecord(records map[string]string) bool {
	for k := range records {
		if strings.HasPrefix(k, settingsPath+recordSep) || strings.HasPrefix(k, personalSettings+recordSep) {
			return true
		}
	}
	return false
}

// claudeEnvChosen settles whether the block is written: claude_env of host.toml, the record on
// --upgrade, else the one question, whose y or n goes into host.toml. wrote reports that write.
func claudeEnvChosen(o Options, in *prompt.Reader, oc hostconfig.OtelCollector, recorded bool) (on, wrote bool, err error) {
	switch {
	case oc.ClaudeEnv == hostconfig.Off:
		return false, false, nil
	case o.Upgrade:
		return recorded, false, nil
	case oc.ClaudeEnv == hostconfig.On:
		return true, false, nil
	}
	switch askAnswer(o, in, otelEnvQuestion) {
	case answerYes:
		wrote, err = setOtelHostKey(o, claudeEnvKey, claudeEnvKey+" = true\n")
		return err == nil, wrote, err
	case answerNo:
		wrote, err = setOtelHostKey(o, claudeEnvKey, claudeEnvKey+" = false\n")
		return false, wrote, err
	case answerUnknown:
		_, _ = fmt.Fprintln(o.Err, "note: antwoord niet herkend; er is niets gewijzigd")
	}
	return false, false, nil
}

// setOtelHostKey adds lines under the [otel_collector] header of host.toml when key is not in the
// table yet, checked like every offer; it reports whether it wrote.
func setOtelHostKey(o Options, key, lines string) (bool, error) {
	content, err := os.ReadFile(o.HostTOML)
	if err != nil {
		return false, err
	}
	at, has := tableSpot(content, otelTable, key)
	if at < 0 || has {
		return false, nil
	}
	if at > 0 && content[at-1] != '\n' {
		lines = "\n" + lines
	}
	merged := insertAt(content, at, lines)
	if !mergeChecked(o, content, merged) {
		return false, nil
	}
	return true, writeOtelHost(o, merged)
}

// settleEndpoint decides what the user's own OTLP endpoint allows. The project endpoint replaces
// it only when it is the collector itself or already the forward; otherwise an interactive yes
// makes it the forward first. forwarded reports the write of host.toml.
func settleEndpoint(o Options, in *prompt.Reader, oc hostconfig.OtelCollector) (proceed, forwarded bool, err error) {
	endpoint, protocol, names := readOtelEnv(o)
	switch {
	case endpoint == "" || endpoint == oc.Forward || isOwnReceiver(endpoint):
		return true, false, nil
	case oc.Forward != "":
		_, _ = fmt.Fprintln(o.Err, otelEnvSkipped+"je eigen OTLP-endpoint is niet de `forward` in "+otelTable+" van host.toml, en init overschrijft een bestaande forward nooit")
		return false, false, nil
	case o.Upgrade || otelcollector.CheckEndpoint(endpoint) != nil:
		noteEndpointLost(o)
		return false, false, nil
	}
	dir, _, err := otelDir(o)
	if err != nil {
		noteEndpointLost(o)
		return false, false, nil
	}
	fw := confirmForward(o, in, otelPlan{dir: dir, protocol: protocol}, endpoint, names)
	if fw == nil {
		noteEndpointLost(o)
		return false, false, nil
	}
	return writeForward(o, fw)
}

// writeForward puts fw in [otel_collector] of host.toml and refreshes otelcol.yaml. The endpoint
// is never printed: it may hold a token.
func writeForward(o Options, fw *otelcollector.Forward) (proceed, forwarded bool, err error) {
	forwarded, err = setOtelHostKey(o, forwardKey, forwardLines(fw))
	if err != nil || !forwarded {
		return false, forwarded, err
	}
	oc, err := hostconfig.LoadOtelCollector(o.HostTOML)
	if err != nil {
		return false, true, err
	}
	if err := refreshOtelCollector(o, oc); err != nil {
		return false, true, err
	}
	_, _ = fmt.Fprintln(o.Out, "Je eigen OTLP-endpoint is nu het doorstuurdoel (`forward`) van de lokale collector.")
	return true, true, nil
}

func noteEndpointLost(o Options) {
	_, _ = fmt.Fprintln(o.Err, otelEnvSkipped+"je eigen OTLP-endpoint ontvangt anders niets meer; zet het eerst als `forward` in "+otelTable+" van host.toml")
}

// isOwnReceiver reports whether endpoint is the local collector itself: the endpoint init writes,
// or one the generator refuses as a forward because it loops to its own receiver.
func isOwnReceiver(endpoint string) bool {
	if endpoint == otelenv.LocalEndpoint {
		return true
	}
	if otelcollector.CheckEndpoint(endpoint) != nil {
		return false
	}
	probe := otelcollector.Options{OtelDir: filepath.Join(os.TempDir(), otelSubdir), Forward: &otelcollector.Forward{Endpoint: endpoint}}
	_, err := otelcollector.Generate(probe)
	return err != nil
}

// envTarget is one settings file and the env init wants in it.
type envTarget struct {
	rel  string
	want []otelenv.Pair
	// mayAdd allows a key the file lacks and created.toml does not record.
	mayAdd bool
	// foreign marks the records of rel as not this user's: created.toml is tracked, and a record
	// of a personal file that does not exist in this checkout is a colleague's. Such a record is
	// neither dropped nor does it block a write; a write replaces it (decision 2a).
	foreign bool
}

// writeOtelEnv brings every target file to its env and created.toml to the new records.
func writeOtelEnv(o Options, root, repo string, have created.Created, found bool, oc hostconfig.OtelCollector) (bool, error) {
	if repo == "" {
		_, _ = fmt.Fprintf(o.Err, "note: de repo in [forge] is onbekend, dus %s (lighthouse.repo) is niet gezet\n", otelenv.KeyAttributes)
	}
	records := map[string]string{}
	for k, v := range have.OtelBlocks {
		records[k] = v
	}
	var added []string
	wrote := false
	for _, t := range envTargets(o, root, repo, oc, records) {
		w, made, err := applyEnvTarget(o, root, t, records)
		if err != nil {
			return wrote, err
		}
		wrote = wrote || w
		if made {
			added = append(added, t.rel)
		}
	}
	w, err := writeCreatedRecords(o, root, have, found, records, added)
	return wrote || w, err
}

// envTargets are the files of this run. A local install has one; otherwise settings.json gets the
// shared env and settings.local.json the merged attributes of the user. --upgrade handles the
// personal file only when it exists and this user chose claude_env = true: a record of it may be
// a colleague's.
func envTargets(o Options, root, repo string, oc hostconfig.OtelCollector, records map[string]string) []envTarget {
	shared := envTarget{rel: o.files.settings(), want: append(otelenv.UserEnv(), otelenv.SharedEnv(repo)...), mayAdd: !o.Upgrade || hasRecordIn(records, o.files.settings())}
	if o.files.local {
		if v := personalAttributes(o, root, repo); v != "" {
			shared.want = withPair(shared.want, otelenv.KeyAttributes, v)
		}
		return []envTarget{shared}
	}
	if o.Upgrade && (oc.ClaudeEnv != hostconfig.On || !fileExists(root, personalSettings)) {
		return []envTarget{shared}
	}
	personal := envTarget{rel: personalSettings, mayAdd: true, foreign: !fileExists(root, personalSettings)}
	if v := personalAttributes(o, root, repo); v != "" {
		personal.want = []otelenv.Pair{{Key: otelenv.KeyAttributes, Value: v}}
	}
	return []envTarget{shared, personal}
}

// personalAttributes is the merged OTEL_RESOURCE_ATTRIBUTES of the user, "" without own
// attributes, without repo, or when git does not ignore the personal file (one note).
func personalAttributes(o Options, root, repo string) string {
	read := o.ReadUserAttributes
	if read == nil {
		read = readUserAttributes
	}
	attrs, err := read()
	if err != nil {
		_, _ = fmt.Fprintf(o.Err, "note: %s van de gebruiker is niet gelezen: %v\n", otelenv.KeyAttributes, err)
		return ""
	}
	if attrs == "" || repo == "" {
		return ""
	}
	if !gitIgnoresFile(root, personalSettings) {
		_, _ = fmt.Fprintf(o.Err, "note: je eigen %s is niet gezet: git negeert het lokale instellingenbestand niet; voeg deze regel toe aan .gitignore: %s\n", otelenv.KeyAttributes, personalSettings)
		return ""
	}
	return otelenv.MergeAttributes(attrs, repo)
}

func withPair(pairs []otelenv.Pair, key, value string) []otelenv.Pair {
	out := slices.Clone(pairs)
	for i := range out {
		if out[i].Key == key {
			out[i].Value = value
		}
	}
	return out
}

func hasRecordIn(records map[string]string, rel string) bool {
	for k := range records {
		if strings.HasPrefix(k, rel+recordSep) {
			return true
		}
	}
	return false
}

func fileExists(root, rel string) bool {
	_, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel)))
	return err == nil
}

// applyEnvTarget reconciles the env of one file with t and records, and writes the file when it
// changed; made reports that init created it.
func applyEnvTarget(o Options, root string, t envTarget, records map[string]string) (wrote, made bool, err error) {
	doc, existed, ok := loadEnvDoc(o, root, t.rel)
	if !ok {
		return false, false, nil
	}
	env, fresh, ok := envObject(o, doc, t.rel)
	if !ok {
		return false, false, nil
	}
	changed := false
	for _, key := range targetKeys(t, records) {
		changed = reconcileEnvKey(o, t, env, key, records) || changed
	}
	if !changed {
		return false, false, nil
	}
	switch {
	case len(env.Keys()) == 0:
		doc.Delete(envObjectKey)
	case fresh:
		doc.Set(envObjectKey, env)
	}
	out, err := orderedjson.Marshal(doc)
	if err != nil {
		return false, false, err
	}
	if err := writeProjectFile(filepath.Join(root, filepath.FromSlash(t.rel)), out, existed); err != nil {
		return false, false, err
	}
	_, _ = fmt.Fprintf(o.Out, "Wrote %s.\n", t.rel)
	return true, !existed, nil
}

// loadEnvDoc reads rel; a missing file is an empty document, an unreadable one a note and ok false.
func loadEnvDoc(o Options, root, rel string) (doc *orderedjson.Object, existed, ok bool) {
	doc, raw, err := readSettings(root, rel)
	if err != nil {
		_, _ = fmt.Fprintf(o.Err, "note: %s is niet bijgewerkt met de OTel-omgeving: %v\n", rel, err)
		return nil, false, false
	}
	if doc == nil {
		return orderedjson.NewObject(), false, true
	}
	return doc, raw != nil, true
}

// envObject is the env object of doc; fresh when doc has none yet. An env that is no object is a note.
func envObject(o Options, doc *orderedjson.Object, rel string) (env *orderedjson.Object, fresh, ok bool) {
	v, found := doc.Get(envObjectKey)
	if !found {
		return orderedjson.NewObject(), true, true
	}
	env, isObj := v.(*orderedjson.Object)
	if !isObj {
		_, _ = fmt.Fprintf(o.Err, "note: %s heeft een `env` die geen object is; de OTel-omgeving is niet gezet\n", rel)
	}
	return env, false, isObj
}

// targetKeys are the wanted keys in their order, then the recorded keys of t.rel no longer wanted.
func targetKeys(t envTarget, records map[string]string) []string {
	var keys []string
	for _, p := range t.want {
		keys = append(keys, p.Key)
	}
	var gone []string
	for k := range records {
		name, ok := strings.CutPrefix(k, t.rel+recordSep)
		if ok && !slices.Contains(keys, name) {
			gone = append(gone, name)
		}
	}
	sort.Strings(gone)
	return append(keys, gone...)
}

// keyAction is what happens to one env key.
type keyAction int

const (
	keyLeave      keyAction = iota // nothing to do
	keyConfirm                     // the value is already the wanted one; a record follows it
	keySet                         // write the wanted value and record it
	keyDelete                      // remove init's value, no longer wanted, and its record
	keyKept                        // an own value: it stays, with a note, and is not recorded
	keyDropRecord                  // the key is gone and no longer wanted: forget the record
)

// keyState is one env key: the current value, the wanted one and the record.
type keyState struct {
	cur, want, rec          string
	present, wanted, hasRec bool
	mayAdd                  bool
}

// decideEnvKey is the decision table of one key. A value is init's when its fingerprint equals the
// record; a key the user removed stays removed.
func decideEnvKey(s keyState) keyAction {
	if !s.present {
		return decideAbsentKey(s)
	}
	if s.wanted && s.cur == s.want {
		return keyConfirm
	}
	if s.hasRec && otelenv.Fingerprint(s.cur) == s.rec {
		if s.wanted {
			return keySet
		}
		return keyDelete
	}
	if s.wanted || s.hasRec {
		return keyKept
	}
	return keyLeave
}

// decideAbsentKey adds a wanted key only when allowed and never recorded before, and forgets the
// record of a key that is gone and no longer wanted.
func decideAbsentKey(s keyState) keyAction {
	if s.wanted && !s.hasRec && s.mayAdd {
		return keySet
	}
	if !s.wanted && s.hasRec {
		return keyDropRecord
	}
	return keyLeave
}

// reconcileEnvKey applies the decision for key to env and records; it reports a change of env.
// A value that is no string is the user's.
func reconcileEnvKey(o Options, t envTarget, env *orderedjson.Object, key string, records map[string]string) bool {
	rk := t.rel + recordSep + key
	s := keyState{mayAdd: t.mayAdd}
	if !t.foreign {
		s.rec, s.hasRec = records[rk]
	}
	s.want, s.wanted = pairValue(t.want, key)
	v, present := env.Get(key)
	cur, isString := v.(string)
	s.cur, s.present = cur, present
	if present && !isString {
		noteKept(o, t.rel, key)
		return false
	}
	return applyKeyAction(o, t.rel, key, decideEnvKey(s), s, env, records)
}

// applyKeyAction carries out action on env and records; it reports a change of env.
func applyKeyAction(o Options, rel, key string, action keyAction, s keyState, env *orderedjson.Object, records map[string]string) bool {
	rk := rel + recordSep + key
	switch action {
	case keyConfirm:
		if s.hasRec {
			records[rk] = otelenv.Fingerprint(s.want)
		}
	case keySet:
		env.Set(key, s.want)
		records[rk] = otelenv.Fingerprint(s.want)
		return true
	case keyDelete:
		env.Delete(key)
		delete(records, rk)
		return true
	case keyKept:
		noteKept(o, rel, key)
	case keyDropRecord:
		delete(records, rk)
	case keyLeave:
	}
	return false
}

func pairValue(pairs []otelenv.Pair, key string) (string, bool) {
	for _, p := range pairs {
		if p.Key == key {
			return p.Value, true
		}
	}
	return "", false
}

func noteKept(o Options, rel, key string) {
	_, _ = fmt.Fprintf(o.Err, "kept: %s %s heeft een eigen waarde\n", rel, key)
}

// writeCreatedRecords writes created.toml with records as [otel_blocks] and the files init
// created; nothing when that changes nothing.
func writeCreatedRecords(o Options, root string, have created.Created, found bool, records map[string]string, added []string) (bool, error) {
	next := have.ReplaceOtelBlocks(records).Merge(created.Created{Files: added})
	if found && bytes.Equal(created.Encode(next), created.Encode(have)) {
		return false, nil
	}
	if !found && next.Empty() {
		return false, nil
	}
	if err := writeProjectFile(filepath.Join(root, filepath.FromSlash(created.Path)), created.Encode(next), found); err != nil {
		return false, err
	}
	_, _ = fmt.Fprintf(o.Out, "Wrote %s.\n", created.Path)
	return true, nil
}

// writeProjectFile replaces an existing file, or creates a missing one.
func writeProjectFile(path string, content []byte, existed bool) error {
	if existed {
		return replaceFile(path, content)
	}
	return createFile(path, content)
}

// createFile writes a new file (0644) through a temporary file in the same directory, creating the
// directory first: a reader never sees half a file.
func createFile(path string, content []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if _, err := os.Lstat(path); !errors.Is(err, fs.ErrNotExist) {
		if err == nil {
			return fmt.Errorf("%s: already exists", path)
		}
		return err
	}
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+"-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if _, err := tmp.Write(content); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
