package hostconfig

import (
	"reflect"
	"strings"
	"testing"
)

func TestLoadHub(t *testing.T) {
	tests := []struct {
		name    string
		body    string // "" with noFile: empty path
		noFile  bool
		want    Hub
		wantErr string
	}{
		{name: "empty path", noFile: true},
		{name: "no hub table", body: "[telemetry]\nproposals_repo = \"a/b\"\n"},
		{
			name: "work machine",
			body: "[hub]\nurl = \"https://hub.example\"\ntoken_file = \"/t\"\nmachine = \"laptop\"\n",
			want: Hub{URL: "https://hub.example", TokenFile: "/t", Machine: "laptop"},
		},
		{
			name:    "http to a remote host",
			body:    "[hub]\nurl = \"http://hub.example\"\ntoken_file = \"/t\"\nmachine = \"laptop\"\n",
			wantErr: "hub.url",
		},
		{
			name: "http to loopback",
			body: "[hub]\nurl = \"http://127.0.0.1:8080\"\ntoken_file = \"/t\"\nmachine = \"laptop\"\n",
			want: Hub{URL: "http://127.0.0.1:8080", TokenFile: "/t", Machine: "laptop"},
		},
		{name: "unknown key", body: "[hub]\nbogus = 1\n", wantErr: "hub.bogus"},
		{
			name: "hub with machines",
			body: "[hub]\nmachine = \"hub\"\n[hub.machines.laptop]\ntoken_file = \"/t\"\n",
			want: Hub{Machine: "hub", Machines: map[string]HubMachine{"laptop": {TokenFile: "/t"}}},
		},
		{
			name:    "machine name equals own machine",
			body:    "[hub]\nmachine = \"hub\"\n[hub.machines.hub]\ntoken_file = \"/t\"\n",
			wantErr: "hub.machines.hub",
		},
		{
			name:    "entry named like the default hub name",
			body:    "[hub.machines.hub]\ntoken_file = \"/t\"\n",
			wantErr: "hub.machines.hub",
		},
		{
			name:    "two entries share a token file",
			body:    "[hub.machines.desk]\ntoken_file = \"/t\"\n[hub.machines.laptop]\ntoken_file = \"/t/../t\"\n",
			wantErr: "hub.machines.laptop.token_file",
		},
		{
			name:    "machine entry without token_file",
			body:    "[hub]\nmachine = \"hub\"\n[hub.machines.laptop]\n",
			wantErr: "hub.machines.laptop.token_file",
		},
		{
			name:    "bad machine name",
			body:    "[hub]\nmachine = \"Lap Top\"\n",
			wantErr: "hub.machine",
		},
		{
			name:    "work machine without machine",
			body:    "[hub]\nurl = \"https://hub.example\"\ntoken_file = \"/t\"\n",
			wantErr: "hub.machine",
		},
		{
			name:    "work machine without token_file",
			body:    "[hub]\nurl = \"https://hub.example\"\nmachine = \"laptop\"\n",
			wantErr: "hub.token_file",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			path := ""
			if !tc.noFile {
				path = writeHost(t, tc.body)
			}
			got, err := LoadHub(path)
			checkHubResult(t, got, err, tc.want, tc.wantErr)
		})
	}
}

// checkHubResult compares the outcome of LoadHub with a wanted Hub or a wanted error text.
func checkHubResult(t *testing.T, got Hub, err error, want Hub, wantErr string) {
	t.Helper()
	if wantErr != "" {
		if err == nil || !strings.Contains(err.Error(), wantErr) {
			t.Fatalf("LoadHub error = %v, want it to contain %q", err, wantErr)
		}
		return
	}
	if err != nil {
		t.Fatalf("LoadHub: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("LoadHub = %+v, want %+v", got, want)
	}
}

func TestLoadHubMissingFile(t *testing.T) {
	got, err := LoadHub(t.TempDir() + "/absent.toml")
	if err != nil || !reflect.DeepEqual(got, Hub{}) {
		t.Errorf("LoadHub(missing) = %+v, %v; want zero, nil", got, err)
	}
}

func TestBrokenHubLeavesTelemetry(t *testing.T) {
	path := writeHost(t, "[telemetry]\nproposals_repo = \"a/b\"\n[hub]\nbogus = 1\n")
	if _, err := LoadHub(path); err == nil {
		t.Fatal("LoadHub accepted a broken [hub]")
	}
	got, err := LoadTelemetry(path)
	if err != nil || got.ProposalsRepo != "a/b" {
		t.Errorf("LoadTelemetry = %+v, %v; want proposals_repo a/b", got, err)
	}
	if _, err := LoadDispatch(path); err != nil {
		t.Errorf("LoadDispatch: %v", err)
	}
}
