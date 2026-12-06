// Package scan lists the executables in bin directories and classifies where
// each one lives.
package scan

import (
	"os"
	"path/filepath"
	"runtime"
	"sort"

	"golang.org/x/sys/unix"

	"github.com/tolaniverse/tidybin/internal/plan"
)

// Entry is one executable (or symlink to one) found in a bin directory.
type Entry struct {
	Name   string
	Path   string // the path inside Dir
	Dir    string
	Target string // Path with symlinks resolved; "" when the link is broken
	Link   bool   // Path is a symlink
	Size   int64  // size of Target
	Loc    plan.Loc
}

// Broken reports a symlink pointing nowhere.
func (e Entry) Broken() bool { return e.Link && e.Target == "" }

// sipRoots are the directories macOS System Integrity Protection seals.
var sipRoots = map[string]bool{
	"/usr/bin": true, "/bin": true, "/sbin": true, "/usr/sbin": true, "/usr/libexec": true,
}

// Classify says where a binary in dir lives, for the planner. Removing or
// replacing a file needs write access to its directory, so that is what
// decides Privileged versus UserLoc.
func Classify(dir, goos string, writable func(string) bool) plan.Loc {
	if goos == "darwin" && sipRoots[filepath.Clean(dir)] {
		return plan.Protected
	}
	if writable(dir) {
		return plan.UserLoc
	}
	return plan.Privileged
}

// Writable reports whether the current user may create and delete in dir.
func Writable(dir string) bool { return unix.Access(dir, unix.W_OK) == nil }

// DefaultDirs is /usr/local/bin and /usr/bin plus the per-tool bin
// directories that exist on this machine.
func DefaultDirs() []string {
	home, _ := os.UserHomeDir()
	dirs := []string{"/usr/local/bin", "/usr/bin"}
	extra := []string{"/opt/homebrew/bin", "/home/linuxbrew/.linuxbrew/bin", filepath.Join(home, ".local", "bin")}
	extra = append(extra, GoBinDir(), CargoBinDir())
	seen := map[string]bool{}
	var out []string
	for _, d := range append(dirs, extra...) {
		if d == "" || seen[d] {
			continue
		}
		seen[d] = true
		if fi, err := os.Stat(d); err == nil && fi.IsDir() {
			out = append(out, d)
		}
	}
	return out
}

// GoBinDir is where `go install` puts binaries.
func GoBinDir() string {
	if d := os.Getenv("GOBIN"); d != "" {
		return d
	}
	if p := os.Getenv("GOPATH"); p != "" {
		return filepath.Join(filepath.SplitList(p)[0], "bin")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "go", "bin")
}

// CargoHome is cargo's home directory.
func CargoHome() string {
	if d := os.Getenv("CARGO_HOME"); d != "" {
		return d
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".cargo")
}

// CargoBinDir is where `cargo install` puts binaries.
func CargoBinDir() string { return filepath.Join(CargoHome(), "bin") }

// Dir lists the executables in one directory, sorted by name.
func Dir(dir string) ([]Entry, error) {
	des, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	loc := Classify(dir, runtime.GOOS, Writable)
	var out []Entry
	for _, de := range des {
		p := filepath.Join(dir, de.Name())
		li, err := os.Lstat(p)
		if err != nil {
			continue
		}
		e := Entry{Name: de.Name(), Path: p, Dir: dir, Loc: loc, Link: li.Mode()&os.ModeSymlink != 0}
		if e.Link {
			if t, err := filepath.EvalSymlinks(p); err == nil {
				e.Target = t
			}
		} else {
			e.Target = p
		}
		if e.Target != "" {
			fi, err := os.Stat(e.Target)
			if err != nil || fi.IsDir() || fi.Mode().Perm()&0o111 == 0 {
				continue
			}
			e.Size = fi.Size()
		}
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}
