//go:build remarkable

package main

import (
	"slices"
	"testing"
)

// As `vellum info -a remanager-appload` printed it on a Paper Pro (OS 3.28), sideloaded and so not in the catalog.
const vellumInfoSample = `remanager-appload-0.1.0-r11 description:
Browse, install, remove and upgrade mods on the tablet itself, without a computer

remanager-appload-0.1.0-r11 webpage:
https://github.com/bjornwiberg/reManager

remanager-appload-0.1.0-r11 installed size:
16 MiB

remanager-appload-0.1.0-r11 depends on:
appload

remanager-appload-0.1.0-r11 provides:

remanager-appload-0.1.0-r11 contains:
home/root/xovi/exthome/appload/remanager/icon.png
home/root/xovi/exthome/appload/remanager/backend/entry

remanager-appload-0.1.0-r11 license:
GPL-3.0
`

func TestParseVellumInfo(t *testing.T) {
	info := parseVellumInfo("remanager-appload", vellumInfoSample)
	if info.Version != "0.1.0-r11" || info.Webpage != "https://github.com/bjornwiberg/reManager" || info.License != "GPL-3.0" || info.Size != "16 MiB" {
		t.Errorf("parsed %+v", info)
	}
	if info.Description != "Browse, install, remove and upgrade mods on the tablet itself, without a computer" {
		t.Errorf("description %q", info.Description)
	}
	if !slices.Equal(info.Depends, []string{"appload"}) {
		t.Errorf("depends %v (the contained files are not dependencies)", info.Depends)
	}
	if got := parseVellumInfo("remanager-appload", ""); got.Version != "" {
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
