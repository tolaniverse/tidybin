// Package resolve answers "who installed this binary?".
//
// Each Resolver knows one installer. They form a chain of responsibility in
// priority order: all of them run concurrently over every entry, then for
// each entry the first resolver in the chain that claimed it wins. Entries
// nobody claims are Manual.
package resolve

import (
	"context"
	"os/exec"
	"runtime"
	"sync"

	"github.com/tolaniverse/tidybin/internal/plan"
	"github.com/tolaniverse/tidybin/internal/scan"
)

// Owner is who installed a binary, and under which package name.
type Owner struct {
	Source  plan.Source
	Pkg     string // formula, package, crate or module path; "" for Manual
	Version string
	Cask    bool   // Homebrew cask rather than formula
	Root    string // pkgutil: install root (volume + location)
}

// Resolver claims the entries its installer owns, keyed by Entry.Path.
type Resolver interface {
	Name() string
	Resolve(ctx context.Context, entries []scan.Entry) map[string]Owner
}

// Chain is the default resolver chain for this OS: stages in priority order.
// Stage one reads cheap path-shaped evidence (a symlink into a Cellar); stage
// two asks package databases about whatever stage one left unclaimed.
func Chain() [][]Resolver {
	stages := [][]Resolver{{Brew{}, Npm{}, Pipx{}, Cargo{}, GoInstall{}}}
	switch runtime.GOOS {
	case "darwin":
		stages = append(stages, []Resolver{Pkgutil{}})
	case "linux":
		stages = append(stages, []Resolver{Dpkg{}, Rpm{}, Pacman{}})
	}
	return stages
}

// All resolves every entry. Resolvers within a stage run concurrently; the
// first resolver (in order) to claim an entry wins. Unclaimed is Manual.
func All(ctx context.Context, stages [][]Resolver, entries []scan.Entry) []Owner {
	out := make([]Owner, len(entries))
	claimed := make([]bool, len(entries))
	for _, stage := range stages {
		var todo []scan.Entry
		for i, e := range entries {
			if !claimed[i] {
				todo = append(todo, e)
			}
		}
		if len(todo) == 0 {
			break
		}
		claims := make([]map[string]Owner, len(stage))
		var wg sync.WaitGroup
		for i, r := range stage {
			wg.Add(1)
			go func() {
				defer wg.Done()
				claims[i] = r.Resolve(ctx, todo)
			}()
		}
		wg.Wait()
		for i, e := range entries {
			if claimed[i] {
				continue
			}
			for _, c := range claims {
				if o, ok := c[e.Path]; ok {
					out[i], claimed[i] = o, true
					break
				}
			}
		}
	}
	for i := range out {
		if !claimed[i] {
			out[i] = Owner{Source: plan.Manual}
		}
	}
	return out
}

func have(bin string) bool {
	_, err := exec.LookPath(bin)
	return err == nil
}

// chunks splits xs into slices of at most n, for argv-length safety.
func chunks[T any](xs []T, n int) [][]T {
	var out [][]T
	for len(xs) > n {
		out = append(out, xs[:n])
		xs = xs[n:]
	}
	if len(xs) > 0 {
		out = append(out, xs)
	}
	return out
}
