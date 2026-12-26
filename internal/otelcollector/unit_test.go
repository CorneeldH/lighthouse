package otelcollector

import (
	"strings"
	"testing"
)

const (
	testBin    = "/usr/local/bin/otelcol-contrib"
	testConfig = "/home/u/.config/lighthouse/otelcol.yaml"
	testEnv    = "/home/u/.config/lighthouse/otelcol.env"
)

func TestRenderUnit_HasExecStartAndRestart(t *testing.T) {
	got := RenderUnit(testBin, testConfig, testEnv)
	for _, want := range []string{
		"ExecStart=" + testBin + " --config=" + testConfig + "\n",
		"Restart=on-failure\n",
		"WantedBy=default.target\n",
		"[Service]\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("unit lacks %q:\n%s", want, got)
		}
	}
}

func TestRenderUnit_QuotesPathsWithSpaces(t *testing.T) {
	got := RenderUnit("/opt/my tools/otelcol-contrib", "/home/u/my dir/otel$%.yaml", "/home/u/my dir/otelcol.env")
	for _, want := range []string{
		`ExecStart="/opt/my tools/otelcol-contrib" "--config=/home/u/my dir/otel$$%%.yaml"` + "\n",
		"EnvironmentFile=-/home/u/my dir/otelcol.env\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("unit lacks %q:\n%s", want, got)
		}
	}
}

func TestRenderUnit_LoadsEnvironmentFileAndUmask(t *testing.T) {
	got := RenderUnit(testBin, testConfig, testEnv)
	for _, want := range []string{"EnvironmentFile=-" + testEnv + "\n", "UMask=0077\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("unit lacks %q:\n%s", want, got)
		}
	}
}

func TestRenderUnit_EscapesPercentInBothButDollarOnlyInExecStart(t *testing.T) {
	got := RenderUnit("/b/o$%c", "/c/a;b.yaml", "/e/$x%y.env")
	for _, want := range []string{
		`ExecStart=/b/o$$%%c "--config=/c/a;b.yaml"` + "\n",
		"EnvironmentFile=-/e/$x%%y.env\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("unit lacks %q:\n%s", want, got)
		}
	}
}
