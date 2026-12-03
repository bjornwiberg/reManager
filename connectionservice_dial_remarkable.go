//go:build remarkable && !android && !windows

package main

import (
	"context"
	"errors"
	"net"
	"time"

	"golang.org/x/crypto/ssh"

	"reManager/internal/remote"
)

// On the reMarkable itself, veManager runs its commands and reaches its files directly (remote.Local): no SSH, nothing listening,
// nothing dialled. The address and password are ignored: whatever the caller connects to is this tablet.
func (s *ConnectionService) openTablet(ctx context.Context, _ string, _ *ssh.ClientConfig) (remote.Client, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return remote.Local(), nil
}

// dialTablet is the network dial behind SSH, which the reMarkable build never makes.
func dialTablet(context.Context, string, time.Duration) (net.Conn, error) {
	return nil, errors.New("the tablet build does not dial over the network")
}

func (s *ConnectionService) logUSBNetworkDiagnostics(string) {}
