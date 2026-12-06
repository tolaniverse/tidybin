// Package configs finds the files a tool leaves behind: config, data, cache,
// state, logs and launch agents.
//
// Matching is by name, so it can find things that aren't the tool's. Every
// finding starts unselected; the user ticks what goes.
package configs

import (
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"github.com/tolaniverse/tidybin/internal/plan"
)

// Found is one leftover file or directory.
type Found struct {
	Path     string
	Kind     string // "config", "data", "cache", "state", "logs", "prefs", "agent", "service"
	Scope    plan.Scope
	Size     int64
	Selected bool
}

// Env is where to look; tests point it at a fake tree.
type Env struct {
	Home string
	GOOS string
	Root string // prefix for system paths ("" in production)
}

// DefaultEnv is the real machine.
func DefaultEnv() Env {
	home, _ := os.UserHomeDir()
	return Env{Home: home, GOOS: runtime.GOOS}
}

// Keys are the names to search for: the binary and its package, normalized.
func Keys(binary, pkg string) []string {
	var keys []string
	seen := map[string]bool{}
	add := func(k string) {
		k = strings.ToLower(strings.TrimSpace(k))
		k = strings.TrimSuffix(k, ".sh")
		if len(k) < 2 || k == "." || k == ".." || strings.ContainsAny(k, "/*?[") || seen[k] {
			return
		}
		seen[k] = true
		keys = append(keys, k)
	}
	add(binary)
	if pkg != "" && !strings.Contains(pkg, ".") { // skip pkg ids and module paths
		add(pkg)
	}
	if i := strings.LastIndex(pkg, "/"); i >= 0 { // go module: last element
		add(pkg[i+1:])
	}
	return keys
}

// Find returns the leftovers for keys that exist on disk, sorted by path.
func Find(env Env, keys []string) []Found {
	h := func(p ...string) string { return filepath.Join(append([]string{env.Home}, p...)...) }
	s := func(p ...string) string { return filepath.Join(append([]string{env.Root, "/"}, p...)...) }

	seen := map[string]bool{}
	var out []Found
	add := func(p, kind string, scope plan.Scope) {
		if seen[p] || p == env.Home || p == "" {
			return
		}
		fi, err := os.Lstat(p)
		if err != nil {
			return
		}
		seen[p] = true
		out = append(out, Found{Path: p, Kind: kind, Scope: scope, Size: size(p, fi)})
	}

	for _, k := range keys {
		add(h(".config", k), "config", plan.Home)
		add(h("."+k), "config", plan.Home)
		add(h("."+k+"rc"), "config", plan.Home)
		add(h(".local", "share", k), "data", plan.Home)
		add(h(".local", "state", k), "state", plan.Home)
		add(h(".cache", k), "cache", plan.Home)
		add(s("etc", k), "config", plan.Outside)

		switch env.GOOS {
		case "darwin":
			add(h("Library", "Application Support", k), "data", plan.Home)
			add(h("Library", "Caches", k), "cache", plan.Home)
			add(h("Library", "Logs", k), "logs", plan.Home)
			add(s("Library", "Application Support", k), "data", plan.Outside)
			if len(k) >= 3 { // segment matching only for names that aren't noise
				for _, p := range containing(h("Library", "Preferences"), k, ".plist") {
					add(p, "prefs", plan.Home)
				}
				for _, p := range containing(h("Library", "LaunchAgents"), k, ".plist") {
					add(p, "agent", plan.Home)
				}
				for _, p := range containing(s("Library", "LaunchAgents"), k, ".plist") {
					add(p, "agent", plan.Outside)
				}
				for _, p := range containing(s("Library", "LaunchDaemons"), k, ".plist") {
					add(p, "agent", plan.Outside)
				}
			}
		case "linux":
			for _, p := range containing(h(".config", "systemd", "user"), k, ".service") {
				add(p, "service", plan.Home)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

// containing lists entries of dir whose lowercased name ends in suffix and
// has key as one of its '.', '-' or '_' separated segments, so key "zed"
// matches dev.zed.Zed.plist but not ozedit.plist.
func containing(dir, key, suffix string) []string {
	des, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, de := range des {
		n := strings.ToLower(de.Name())
		if !strings.HasSuffix(n, suffix) {
			continue
		}
		for _, seg := range strings.FieldsFunc(strings.TrimSuffix(n, suffix), func(r rune) bool { return r == '.' || r == '-' || r == '_' }) {
			if seg == key {
				out = append(out, filepath.Join(dir, de.Name()))
				break
			}
		}
	}
	return out
}

// size of a file, or of a directory tree (bounded, best effort).
func size(p string, fi fs.FileInfo) int64 {
	if !fi.IsDir() {
		return fi.Size()
	}
	var total int64
	n := 0
	_ = filepath.WalkDir(p, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if n++; n > 20000 {
			return filepath.SkipAll
		}
		if info, err := d.Info(); err == nil && !d.IsDir() {
			total += info.Size()
		}
		return nil
	})
	return total
}

// PlanCfgs is the planner's view of found configs, index-aligned.
func PlanCfgs(fs []Found) []plan.Cfg {
	out := make([]plan.Cfg, len(fs))
	for i, f := range fs {
		out[i] = plan.Cfg{Selected: f.Selected, Scope: f.Scope}
	}
	return out
}
