package main

import (
	"errors"
	"fmt"

	"github.com/pkg/sftp"
	rmexecutor "github.com/rmitchellscott/remarkable-go/executor"
	rmfilesystem "github.com/rmitchellscott/remarkable-go/filesystem"
	"golang.org/x/crypto/ssh"

	"reManager/internal/debug"
	"reManager/internal/remote"
)

// errNeedsSSH is a feature that only exists when another machine drives the tablet over SSH (file transfer, the terminal, OS images,
// the download proxy). On the tablet itself, where everything runs locally, it is never offered.
var errNeedsSSH = errors.New("not available on the tablet itself")

// getSSH is the SSH connection under the client, or nil when not connected or running on the tablet itself (remote.Local).
func (c *core) getSSH() *ssh.Client {
	client := c.getClient()
	if client == nil {
		return nil
	}
	return remote.SSHClient(client)
}

// deviceExecutorFor runs remarkable-go's commands over the client: over SSH, or locally on the tablet.
func deviceExecutorFor(client remote.Client) rmexecutor.Executor {
	if sc := remote.SSHClient(client); sc != nil {
		return rmexecutor.NewSSH(sc, rmexecutor.WithLogger(debug.SlogLogger()))
	}
	return rmexecutor.NewLocal()
}

// deviceFSFor is remarkable-go's file access over the client, and how to let go of it.
func deviceFSFor(client remote.Client) (rmfilesystem.MountableFS, func(), error) {
	if sc := remote.SSHClient(client); sc != nil {
		fs, err := rmfilesystem.NewSSH(sc)
		if err != nil {
			return nil, nil, err
		}
		return fs, func() { fs.Close() }, nil
	}
	return rmfilesystem.NewLocal(), func() {}, nil
}

// newSFTP opens SFTP over the client's SSH connection, for the features that need SSH (errNeedsSSH on the tablet itself).
func newSFTP(client remote.Client) (*sftp.Client, error) {
	sc := remote.SSHClient(client)
	if sc == nil {
		return nil, errNeedsSSH
	}
	return sftp.NewClient(sc)
}

// getFiles is the tablet's files: over SFTP from another machine, or directly on the tablet itself.
func (c *core) getFiles() (remote.FS, error) {
	if c.inDemoMode() {
		return nil, errDemoUnavailable
	}
	client := c.getClient()
	if client == nil {
		return nil, fmt.Errorf("not connected")
	}
	fs, err := client.Files()
	if err != nil {
		return nil, fmt.Errorf("failed to open the tablet's files: %w", err)
	}
	return fs, nil
}
