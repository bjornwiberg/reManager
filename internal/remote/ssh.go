package remote

import (
	"io"
	"os"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

// NewSSH is a Client over an SSH connection to the tablet.
func NewSSH(client *ssh.Client) Client { return &sshClient{client} }

// SSHClient is the SSH connection under c, or nil when c does not use SSH (Local). Features that only exist when another machine
// drives the tablet (file transfer, the terminal, the download proxy) use it directly.
func SSHClient(c Client) *ssh.Client {
	if s, ok := c.(*sshClient); ok {
		return s.client
	}
	return nil
}

type sshClient struct{ client *ssh.Client }

func (c *sshClient) NewSession() (Session, error) {
	s, err := c.client.NewSession()
	if err != nil {
		return nil, err
	}
	return &sshSession{s}, nil
}

func (c *sshClient) Files() (FS, error) {
	s, err := sftp.NewClient(c.client)
	if err != nil {
		return nil, err
	}
	return SFTP(s), nil
}

func (c *sshClient) Keepalive() error {
	_, _, err := c.client.SendRequest("keepalive@openssh.com", true, nil)
	return err
}

func (c *sshClient) Close() error { return c.client.Close() }

type sshSession struct{ s *ssh.Session }

func (s *sshSession) StdinPipe() (io.WriteCloser, error) { return s.s.StdinPipe() }
func (s *sshSession) StdoutPipe() (io.Reader, error)     { return s.s.StdoutPipe() }
func (s *sshSession) StderrPipe() (io.Reader, error)     { return s.s.StderrPipe() }
func (s *sshSession) RequestPty(term string, rows, cols int) error {
	return s.s.RequestPty(term, rows, cols, ssh.TerminalModes{ssh.ECHO: 1, ssh.TTY_OP_ISPEED: 14400, ssh.TTY_OP_OSPEED: 14400})
}
func (s *sshSession) Start(cmd string) error                    { return s.s.Start(cmd) }
func (s *sshSession) Wait() error                               { return s.s.Wait() }
func (s *sshSession) Run(cmd string) error                      { return s.s.Run(cmd) }
func (s *sshSession) Output(cmd string) ([]byte, error)         { return s.s.Output(cmd) }
func (s *sshSession) CombinedOutput(cmd string) ([]byte, error) { return s.s.CombinedOutput(cmd) }
func (s *sshSession) Signal(sig Signal) error                   { return s.s.Signal(ssh.Signal(sig)) }
func (s *sshSession) Close() error                              { return s.s.Close() }

// SFTP is an FS over an SFTP client.
func SFTP(c *sftp.Client) FS { return sftpFS{c} }

type sftpFS struct{ c *sftp.Client }

func (f sftpFS) Open(path string) (File, error) {
	file, err := f.c.Open(path)
	if err != nil {
		return nil, err
	}
	return file, nil
}

func (f sftpFS) Create(path string) (File, error) {
	file, err := f.c.Create(path)
	if err != nil {
		return nil, err
	}
	return file, nil
}

func (f sftpFS) ReadDir(path string) ([]os.FileInfo, error) { return f.c.ReadDir(path) }
func (f sftpFS) Stat(path string) (os.FileInfo, error)      { return f.c.Stat(path) }
func (f sftpFS) Lstat(path string) (os.FileInfo, error)     { return f.c.Lstat(path) }
func (f sftpFS) RealPath(path string) (string, error)       { return f.c.RealPath(path) }
func (f sftpFS) Remove(path string) error                   { return f.c.Remove(path) }
func (f sftpFS) Chmod(path string, mode os.FileMode) error  { return f.c.Chmod(path, mode) }
func (f sftpFS) PosixRename(oldpath, newpath string) error  { return f.c.PosixRename(oldpath, newpath) }
func (f sftpFS) MkdirAll(path string) error                 { return f.c.MkdirAll(path) }
func (f sftpFS) Close() error                               { return f.c.Close() }
