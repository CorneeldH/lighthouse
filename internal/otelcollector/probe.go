package otelcollector

import (
	"context"
	"net"
	"time"
)

const probeTimeout = 2 * time.Second

// Probe reports whether something accepts a TCP connection on grpcAddr (host:port), the OTLP
// receiver address of the collector. It sends nothing; the time-out is 2 seconds. When nothing
// answers it returns false and the dial error; callers treat both alike.
func Probe(ctx context.Context, grpcAddr string) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	var d net.Dialer
	conn, err := d.DialContext(ctx, "tcp", grpcAddr)
	if err != nil {
		return false, err
	}
	_ = conn.Close()
	return true, nil
}
