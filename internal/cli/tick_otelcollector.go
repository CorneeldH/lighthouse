package cli

import (
	"io"

	"github.com/CorneeldH/lighthouse/internal/config"
	"github.com/CorneeldH/lighthouse/internal/hostconfig"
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

// runOtelEndpoint is the OTLP/HTTP endpoint a started run exports to (#823): the local
// collector's receiver when [otel_collector] is enabled, and only for the local workplace; a
// kenn-forge target may refuse a carrier with an unknown env key. A load error gives "": the
// table never stops a tick.
func runOtelEndpoint(cfg hostconfig.Dispatch, hostToml string) string {
	if cfg.Workplace != hostconfig.WorkplaceLocal {
		return ""
	}
	oc, err := hostconfig.LoadOtelCollector(hostToml)
	if err != nil || !oc.Enabled {
		return ""
	}
	return "http://" + otelcollector.Defaults(otelcollector.Options{}).ReceiverHTTP
}
