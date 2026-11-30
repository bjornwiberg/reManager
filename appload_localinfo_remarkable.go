//go:build remarkable

package main

import (
	"fmt"
	"strings"
	"time"

	"reManager/internal/vellum"
)

// Backend.LocalPackageInfo: what Vellum knows of an installed package, for one the catalog does not list (sideloaded, as this app is
// until it is in the index, or since taken out of it), whose details would otherwise be empty. From `vellum info -a`, which prints
// sections headed "<name>-<version> <field>:".

type localPackageInfo struct {
	Name        string   `json:"name"`
	Version     string   `json:"version"`
	Description string   `json:"description"`
	Webpage     string   `json:"webpage"`
	License     string   `json:"license"`
	Size        string   `json:"size"`
	Depends     []string `json:"depends"`
}

func (b *appLoadBridge) localPackageInfo(name string) (*localPackageInfo, error) {
	if !vellum.IsValidPackageName(name) {
		return nil, fmt.Errorf("not a package name: %q", name)
	}
	if b.services == nil {
		return nil, fmt.Errorf("the backend is not ready")
	}
	out, err := b.services.os.runCommandWithTimeout(vellum.VellumBin+" info -a '"+name+"'", 20*time.Second)
	if err != nil {
		return nil, err
	}
	info := parseVellumInfo(name, out)
	if info.Version == "" {
		return nil, fmt.Errorf("%s is not installed", name)
	}
	return info, nil
}

func parseVellumInfo(name, out string) *localPackageInfo {
	info := &localPackageInfo{Name: name, Depends: []string{}}
	field := ""
	for _, line := range strings.Split(out, "\n") {
		trimmed := strings.TrimSpace(line)
		// A heading: "<name>-<version> <field>:", the version being the part after the name.
		if strings.HasPrefix(trimmed, name+"-") && strings.HasSuffix(trimmed, ":") {
			head := strings.TrimSuffix(strings.TrimPrefix(trimmed, name+"-"), ":")
			if version, rest, ok := strings.Cut(head, " "); ok {
				info.Version, field = version, rest
				continue
			}
		}
		if trimmed == "" {
			continue
		}
		switch field {
		case "description":
			info.Description = strings.TrimSpace(info.Description + " " + trimmed)
		case "webpage":
			info.Webpage = trimmed
		case "license":
			info.License = trimmed
		case "installed size":
			info.Size = trimmed
		case "depends on":
			info.Depends = append(info.Depends, trimmed)
		}
	}
	return info
}
