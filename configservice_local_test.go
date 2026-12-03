//go:build linux || darwin

package main

import (
	"os"
	"path/filepath"
	"testing"

	"reManager/internal/remote"
)

// On the tablet the config service writes xochitl.conf through plain file calls (remote.Local): replaced in one rename, keeping its
// permissions, and through a symlink to the file it points at, as over SFTP.
func TestXochitlConfIsReplacedThroughLocalFiles(t *testing.T) {
	dir := t.TempDir()
	real := filepath.Join(dir, "real.conf")
	link := filepath.Join(dir, "xochitl.conf")
	os.WriteFile(real, []byte("[General]\nold=1\n"), 0o600)
	os.Symlink(real, link)
	fs, err := remote.Local().Files()
	if err != nil {
		t.Fatal(err)
	}
	if err := replaceXochitlConf(fs, link, []byte("[General]\nnew=1\n")); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(real)
	info, _ := os.Stat(real)
	if string(data) != "[General]\nnew=1\n" || info.Mode().Perm() != 0o600 {
		t.Errorf("real file %q mode %v", data, info.Mode().Perm())
	}
	if target, err := os.Readlink(link); err != nil || target != real {
		t.Errorf("the symlink was replaced: %q %v", target, err)
	}
	if _, err := os.Stat(remoteTempPath(real)); !os.IsNotExist(err) {
		t.Errorf("temp file left behind: %v", err)
	}
}
