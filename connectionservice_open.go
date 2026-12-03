//go:build !remarkable

package main

import (
	"context"

	"golang.org/x/crypto/ssh"

	"reManager/internal/remote"
)

// openTablet connects to the tablet over SSH.
func (s *ConnectionService) openTablet(ctx context.Context, addr string, config *ssh.ClientConfig) (remote.Client, error) {
	client, err := s.dialSSH(ctx, addr, config)
	if err != nil {
		return nil, err
	}
	return remote.NewSSH(client), nil
}
