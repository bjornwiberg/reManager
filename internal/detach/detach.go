// Package detach starts the on-device backend so that it outlives xochitl.
//
// AppLoad runs inside xochitl and starts a backend as xochitl's child, so the backend lands in xochitl.service's cgroup. systemd stops a
// service by killing its whole cgroup (KillMode=control-group, the default), and a new session or a double fork does not leave a cgroup,
// so every xochitl restart would kill the backend, including the one an install ends with. The daemon therefore moves itself to the root
// of each cgroup hierarchy, which systemd's stop of xochitl.service does not reach.
package detach

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// cgroupEntry is one line of /proc/self/cgroup: hierarchy ID, controllers (empty for cgroup v2), and the path within the hierarchy.
type cgroupEntry struct {
	controllers string
	path        string
}

func parseCgroups(r io.Reader) []cgroupEntry {
	var entries []cgroupEntry
	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		parts := strings.SplitN(scanner.Text(), ":", 3)
		if len(parts) != 3 {
			continue
		}
		entries = append(entries, cgroupEntry{controllers: parts[1], path: parts[2]})
	}
	return entries
}

// cgroupMount is a mounted cgroup hierarchy: where, and which controllers (or name=) it carries; v2 has none.
type cgroupMount struct {
	dir     string
	v2      bool
	options []string
}

// parseMounts reads /proc/self/mountinfo for cgroup and cgroup2 mounts whose root is the hierarchy's root.
func parseMounts(r io.Reader) []cgroupMount {
	var mounts []cgroupMount
	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		// 30 25 0:26 / /sys/fs/cgroup rw,nosuid shared:4 - cgroup2 cgroup2 rw,nsdelegate
		fields := strings.Fields(scanner.Text())
		sep := -1
		for i, f := range fields {
			if f == "-" {
				sep = i
				break
			}
		}
		if sep < 0 || len(fields) < sep+4 || len(fields) < 5 || fields[3] != "/" {
			continue
		}
		switch fields[sep+1] {
		case "cgroup2":
			mounts = append(mounts, cgroupMount{dir: fields[4], v2: true})
		case "cgroup":
			mounts = append(mounts, cgroupMount{dir: fields[4], options: strings.Split(fields[sep+3], ",")})
		}
	}
	return mounts
}

// rootProcsFiles returns, for each hierarchy the process sits below the root of, the cgroup.procs file of that hierarchy's root.
func rootProcsFiles(cgroups []cgroupEntry, mounts []cgroupMount) []string {
	var files []string
	for _, entry := range cgroups {
		if entry.path == "/" {
			continue
		}
		for _, mount := range mounts {
			if entry.controllers == "" && mount.v2 || entry.controllers != "" && !mount.v2 && carries(mount, entry.controllers) {
				files = append(files, filepath.Join(mount.dir, "cgroup.procs"))
				break
			}
		}
	}
	return files
}

func carries(mount cgroupMount, controllers string) bool {
	for _, want := range strings.Split(controllers, ",") {
		found := false
		for _, option := range mount.options {
			if option == want {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

// LeaveServiceCgroup moves the calling process to the root cgroup of every hierarchy it is below the root of. It returns how many
// hierarchies it left; an error means at least one move failed and the process may still die with its service.
func LeaveServiceCgroup() (int, error) {
	cgroupFile, err := os.Open("/proc/self/cgroup")
	if err != nil {
		return 0, err
	}
	defer cgroupFile.Close()
	mountFile, err := os.Open("/proc/self/mountinfo")
	if err != nil {
		return 0, err
	}
	defer mountFile.Close()
	files := rootProcsFiles(parseCgroups(cgroupFile), parseMounts(mountFile))
	pid := fmt.Sprint(os.Getpid())
	var errs []string
	for _, file := range files {
		if err := os.WriteFile(file, []byte(pid), 0); err != nil {
			errs = append(errs, err.Error())
		}
	}
	if len(errs) > 0 {
		return len(files) - len(errs), fmt.Errorf("leave cgroup: %s", strings.Join(errs, "; "))
	}
	return len(files), nil
}
