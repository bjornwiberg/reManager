//go:build remarkable

package main

import (
	"slices"
	"testing"
)

// As `vellum info -a vemanager` printed it on a Paper Pro (OS 3.28), sideloaded and so not in the catalog.
const vellumInfoSample = `vemanager-0.1.0-r11 description:
Browse, install, remove and upgrade mods on the tablet itself, without a computer

vemanager-0.1.0-r11 webpage:
https://github.com/bjornwiberg/reManager

vemanager-0.1.0-r11 installed size:
16 MiB

vemanager-0.1.0-r11 depends on:
appload

vemanager-0.1.0-r11 provides:

vemanager-0.1.0-r11 contains:
home/root/xovi/exthome/appload/vemanager/icon.png
home/root/xovi/exthome/appload/vemanager/backend/entry

vemanager-0.1.0-r11 license:
GPL-3.0
`

func TestParseVellumInfo(t *testing.T) {
	info := parseVellumInfo("vemanager", vellumInfoSample)
	if info.Version != "0.1.0-r11" || info.Webpage != "https://github.com/bjornwiberg/reManager" || info.License != "GPL-3.0" || info.Size != "16 MiB" {
		t.Errorf("parsed %+v", info)
	}
	if info.Description != "Browse, install, remove and upgrade mods on the tablet itself, without a computer" {
		t.Errorf("description %q", info.Description)
	}
	if !slices.Equal(info.Depends, []string{"appload"}) {
		t.Errorf("depends %v (the contained files are not dependencies)", info.Depends)
	}
	if got := parseVellumInfo("vemanager", ""); got.Version != "" {
		t.Errorf("nothing installed parsed as %+v", got)
	}
}

func TestLocalPackageInfoRefusesWhatIsNotAName(t *testing.T) {
	b, _ := newDemoBridge(t)
	for _, name := range []string{"", "a b", "x; reboot", "$(id)"} {
		if _, err := b.localPackageInfo(name); err == nil {
			t.Errorf("%q was accepted", name)
		}
	}
}
