//go:build remarkable

package main

import "testing"

func TestAutoLimitSizesStorageFromTheMods(t *testing.T) {
	const mb = 1 << 20
	cases := []struct {
		needed, free, want int64
	}{
		{179 * mb, 45000 * mb, 537 * mb}, // the Paper Pro this was tried on: three times its mods
		{50 * mb, 45000 * mb, 500 * mb},  // few mods: the default
		{179 * mb, 3000 * mb, 300 * mb},  // little free space: a tenth of it
		{179 * mb, 0, 537 * mb},          // free space unknown: no cap
	}
	for _, c := range cases {
		if got := autoLimit(c.needed, c.free); got != c.want {
			t.Errorf("autoLimit(%d MB, %d MB free) = %d MB, want %d MB", c.needed/mb, c.free/mb, got/mb, c.want/mb)
		}
	}
}

func TestRollbackWatchesOnlyXochitl(t *testing.T) {
	for launcher, want := range map[string]bool{"": true, "none": true, "appload": true, "oxide": false} {
		if got := watchable(launcher); got != want {
			t.Errorf("watchable(%q) = %v, want %v", launcher, got, want)
		}
	}
}
