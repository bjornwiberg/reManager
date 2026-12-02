package snapshot

import (
	"path"
	"strconv"
	"strings"
)

// installedPackage is one entry of apk's installed database (lib/apk/db/installed): a block of "X:value" lines per package, with F:
// (a directory) and R: (a file in the last directory) for its files.
type installedPackage struct {
	name, version, arch string
	installedSize       int64
	fields              map[byte]string
	dirs, files         []string
}

func parseInstalled(text string) []installedPackage {
	var pkgs []installedPackage
	var cur *installedPackage
	dir := ""
	flush := func() {
		if cur != nil && cur.name != "" {
			pkgs = append(pkgs, *cur)
		}
		cur, dir = nil, ""
	}
	for _, line := range strings.Split(text, "\n") {
		if strings.TrimSpace(line) == "" {
			flush()
			continue
		}
		if len(line) < 2 || line[1] != ':' {
			continue
		}
		if cur == nil {
			cur = &installedPackage{fields: map[byte]string{}}
		}
		key, value := line[0], line[2:]
		switch key {
		case 'P':
			cur.name = value
		case 'V':
			cur.version = value
		case 'A':
			cur.arch = value
		case 'I':
			cur.installedSize, _ = strconv.ParseInt(value, 10, 64)
		case 'F':
			dir = value
			cur.dirs = append(cur.dirs, value)
		case 'R':
			cur.files = append(cur.files, path.Join("/", dir, value))
		}
		if _, seen := cur.fields[key]; !seen {
			cur.fields[key] = value
		}
	}
	flush()
	for i := range pkgs {
		for j, d := range pkgs[i].dirs {
			pkgs[i].dirs[j] = path.Join("/", d)
		}
	}
	return pkgs
}

// info is the package's metadata as apk mkpkg --info arguments, from the database fields that have a package field.
func (p installedPackage) info() []string {
	names := []struct {
		key  byte
		name string
	}{
		{'P', "name"}, {'V', "version"}, {'T', "description"}, {'A', "arch"}, {'L', "license"}, {'o', "origin"}, {'m', "maintainer"},
		{'U', "url"}, {'t', "build-time"}, {'D', "depends"}, {'p', "provides"}, {'r', "replaces"}, {'i', "install-if"}, {'k', "provider-priority"},
	}
	var out []string
	for _, n := range names {
		if v, ok := p.fields[n.key]; ok && v != "" {
			out = append(out, n.name+":"+v)
		}
	}
	return out
}
