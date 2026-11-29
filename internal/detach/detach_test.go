package detach

import (
	"slices"
	"strings"
	"testing"
)

func TestRootProcsFilesCgroupV2(t *testing.T) {
	cgroups := parseCgroups(strings.NewReader("0::/system.slice/xochitl.service\n"))
	mounts := parseMounts(strings.NewReader(
		"25 30 0:23 / /sys rw,nosuid shared:7 - sysfs sysfs rw\n" +
			"30 25 0:26 / /sys/fs/cgroup rw,nosuid,nodev,noexec shared:4 - cgroup2 cgroup2 rw,nsdelegate,memory_recursiveprot\n"))
	if got := rootProcsFiles(cgroups, mounts); !slices.Equal(got, []string{"/sys/fs/cgroup/cgroup.procs"}) {
		t.Errorf("got %v", got)
	}
}

// cgroup v1, as older kernels mount it: systemd tracks services in its named hierarchy, and controllers have their own.
func TestRootProcsFilesCgroupV1(t *testing.T) {
	cgroups := parseCgroups(strings.NewReader(
		"5:cpu,cpuacct:/system.slice/xochitl.service\n" +
			"3:memory:/\n" +
			"1:name=systemd:/system.slice/xochitl.service\n"))
	mounts := parseMounts(strings.NewReader(
		"33 32 0:28 / /sys/fs/cgroup/systemd rw,nosuid shared:9 - cgroup cgroup rw,xattr,name=systemd\n" +
			"36 32 0:31 / /sys/fs/cgroup/cpu,cpuacct rw,nosuid shared:13 - cgroup cgroup rw,cpu,cpuacct\n" +
			"37 32 0:32 / /sys/fs/cgroup/memory rw,nosuid shared:14 - cgroup cgroup rw,memory\n"))
	got := rootProcsFiles(cgroups, mounts)
	want := []string{"/sys/fs/cgroup/cpu,cpuacct/cgroup.procs", "/sys/fs/cgroup/systemd/cgroup.procs"}
	if !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestRootProcsFilesAtTheRootAlready(t *testing.T) {
	cgroups := parseCgroups(strings.NewReader("0::/\n"))
	mounts := parseMounts(strings.NewReader("30 25 0:26 / /sys/fs/cgroup rw - cgroup2 cgroup2 rw\n"))
	if got := rootProcsFiles(cgroups, mounts); len(got) != 0 {
		t.Errorf("got %v, want nothing to leave", got)
	}
}

// A bind mount of a subtree is not the hierarchy's root and must not be written to.
func TestIgnoresMountsOfASubtree(t *testing.T) {
	mounts := parseMounts(strings.NewReader("40 25 0:26 /system.slice /mnt/sub rw - cgroup2 cgroup2 rw\n"))
	if len(mounts) != 0 {
		t.Errorf("got %v", mounts)
	}
}
