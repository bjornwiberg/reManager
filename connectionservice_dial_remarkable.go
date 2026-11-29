//go:build remarkable && !android && !windows

package main

import (
	"context"
	"net"
	"time"

	"reManager/internal/localssh"
)

// On the reMarkable itself, reManager connects to an in-process SSH server that runs commands locally, so the services run unchanged.
// The address and password are ignored: whatever the caller connects to is this tablet.
var localTablet = &localssh.Server{}

func dialTablet(ctx context.Context, _ string, _ time.Duration) (net.Conn, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return localTablet.Dial()
}

func (s *ConnectionService) logUSBNetworkDiagnostics(string) {}
