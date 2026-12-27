package cli

import (
	"io"

	"github.com/CorneeldH/lighthouse/internal/config"
	"github.com/CorneeldH/lighthouse/internal/otelcollector"
)

// probeCollector is a variable so the tick tests never touch the network.
var probeCollector = otelcollector.Probe

// warnOtelCollector says once per tick on errOut that the local OTel collector is enabled in
// host.toml but not listening. It is a warning only: it returns nothing, so it cannot fail a tick.
func warnOtelCollector(env tickEnv, errOut io.Writer) {
	if env.HostToml == "" {
		return
	}
	config.WarnOtelCollector(env.HostToml, errOut, probeCollector)
}
