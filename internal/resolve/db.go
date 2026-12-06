package resolve

import (
	"bufio"
	"bytes"
	"context"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"

	"github.com/tolaniverse/tidybin/internal/plan"
	"github.com/tolaniverse/tidybin/internal/scan"
)

// Pkgutil claims binaries installed by macOS .pkg installers.
type Pkgutil struct{}

func (Pkgutil) Name() string { return "pkgutil" }

// Resolve indexes the files of every third-party receipt, in parallel, and
// matches entries (or their symlink targets) against it. `pkgutil
// --file-info` is not used: it misses files under a receipt's location.
func (Pkgutil) Resolve(ctx context.Context, es []scan.Entry) map[string]Owner {
	if !have("pkgutil") {
		return nil
	}
	want := map[string][]string{} // file path -> entry paths
	for _, e := range es {
		if e.Loc == plan.Protected { // Apple's own; never touched anyway
			continue
		}
		want[e.Path] = append(want[e.Path], e.Path)
		if e.Target != "" && e.Target != e.Path {
			want[e.Target] = append(want[e.Target], e.Path)
		}
	}
	if len(want) == 0 {
		return nil
	}
	b, err := exec.CommandContext(ctx, "pkgutil", "--pkgs").Output()
	if err != nil {
		return nil
	}
	var ids []string
	for _, id := range strings.Fields(string(b)) {
		if !strings.HasPrefix(id, "com.apple.") {
			ids = append(ids, id)
		}
	}

	var mu sync.Mutex
	out := map[string]Owner{}
	sem := make(chan struct{}, 8)
	var wg sync.WaitGroup
	for _, id := range ids {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			info, err := exec.CommandContext(ctx, "pkgutil", "--pkg-info", id).Output()
			if err != nil {
				return
			}
			kv := parseKV(info)
			o := Owner{Source: plan.Pkgutil, Pkg: id, Version: kv["version"],
				Root: filepath.Join("/", kv["volume"], kv["location"])}
			files, err := exec.CommandContext(ctx, "pkgutil", "--files", id).Output()
			if err != nil {
				return
			}
			sc := bufio.NewScanner(bytes.NewReader(files))
			for sc.Scan() {
				for _, entry := range want[filepath.Join(o.Root, sc.Text())] {
					mu.Lock()
					out[entry] = o
					mu.Unlock()
				}
			}
		}()
	}
	wg.Wait()
	return out
}

func parseKV(b []byte) map[string]string {
	kv := map[string]string{}
	sc := bufio.NewScanner(bytes.NewReader(b))
	for sc.Scan() {
		k, v, ok := strings.Cut(sc.Text(), ": ")
		if ok {
			if _, dup := kv[k]; !dup {
				kv[k] = strings.TrimSpace(v)
			}
		}
	}
	return kv
}

// Dpkg claims binaries owned by Debian packages.
type Dpkg struct{}

func (Dpkg) Name() string { return "dpkg" }

func (Dpkg) Resolve(ctx context.Context, es []scan.Entry) map[string]Owner {
	if !have("dpkg-query") {
		return nil
	}
	// Merged /usr: dpkg may record /bin/x for /usr/bin/x and vice versa.
	alias := map[string]string{}
	var paths []string
	for _, e := range es {
		paths = append(paths, e.Path)
		alias[e.Path] = e.Path
		if alt, ok := usrMergeAlt(e.Path); ok {
			paths = append(paths, alt)
			alias[alt] = e.Path
		}
	}
	out := map[string]Owner{}
	for _, batch := range chunks(paths, 400) {
		b, _ := exec.CommandContext(ctx, "dpkg-query", append([]string{"-S", "--"}, batch...)...).Output()
		sc := bufio.NewScanner(bytes.NewReader(b))
		for sc.Scan() {
			line := sc.Text()
			if strings.HasPrefix(line, "diversion ") {
				continue
			}
			pkgs, path, ok := strings.Cut(line, ": ")
			if !ok {
				continue
			}
			if orig, ok := alias[path]; ok {
				pkg := strings.Split(pkgs, ", ")[0]
				pkg, _, _ = strings.Cut(pkg, ":") // drop :arch
				out[orig] = Owner{Source: plan.Dpkg, Pkg: pkg}
			}
		}
	}
	return out
}

func usrMergeAlt(p string) (string, bool) {
	switch {
	case strings.HasPrefix(p, "/usr/bin/"), strings.HasPrefix(p, "/usr/sbin/"):
		return strings.TrimPrefix(p, "/usr"), true
	case strings.HasPrefix(p, "/bin/"), strings.HasPrefix(p, "/sbin/"):
		return "/usr" + p, true
	}
	return "", false
}

// Rpm claims binaries owned by RPM packages.
type Rpm struct{}

func (Rpm) Name() string { return "rpm" }

func (Rpm) Resolve(ctx context.Context, es []scan.Entry) map[string]Owner {
	if !have("rpm") || have("dpkg-query") {
		return nil
	}
	out := map[string]Owner{}
	for _, batch := range chunks(es, 400) {
		args := []string{"-qf", "--qf", "%{NAME}\t%{VERSION}\n", "--"}
		for _, e := range batch {
			args = append(args, e.Path)
		}
		b, _ := exec.CommandContext(ctx, "rpm", args...).Output()
		lines := strings.Split(strings.TrimRight(string(b), "\n"), "\n")
		if len(lines) != len(batch) {
			continue // rpm output doesn't line up; don't guess
		}
		for i, line := range lines {
			name, ver, ok := strings.Cut(line, "\t")
			if !ok || strings.Contains(line, "not owned") {
				continue
			}
			out[batch[i].Path] = Owner{Source: plan.Rpm, Pkg: name, Version: ver}
		}
	}
	return out
}

// Pacman claims binaries owned by Arch packages.
type Pacman struct{}

func (Pacman) Name() string { return "pacman" }

func (Pacman) Resolve(ctx context.Context, es []scan.Entry) map[string]Owner {
	if !have("pacman") {
		return nil
	}
	out := map[string]Owner{}
	for _, batch := range chunks(es, 400) {
		args := []string{"-Qo", "--"}
		for _, e := range batch {
			args = append(args, e.Path)
		}
		b, _ := exec.CommandContext(ctx, "pacman", args...).Output()
		sc := bufio.NewScanner(bytes.NewReader(b))
		for sc.Scan() {
			// "/usr/bin/ls is owned by coreutils 9.4-3"
			path, rest, ok := strings.Cut(sc.Text(), " is owned by ")
			if !ok {
				continue
			}
			f := strings.Fields(rest)
			if len(f) == 0 {
				continue
			}
			o := Owner{Source: plan.Pacman, Pkg: f[0]}
			if len(f) > 1 {
				o.Version = f[1]
			}
			out[path] = o
		}
	}
	return out
}
