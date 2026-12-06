package resolve

import (
	"context"
	"debug/buildinfo"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/tolaniverse/tidybin/internal/plan"
	"github.com/tolaniverse/tidybin/internal/scan"
)

// Brew claims binaries that resolve into a Homebrew Cellar or Caskroom.
type Brew struct{}

var brewRe = regexp.MustCompile(`/(Cellar|Caskroom)/([^/]+)/([^/]+)/`)

func (Brew) Name() string { return "brew" }

func (Brew) Resolve(_ context.Context, es []scan.Entry) map[string]Owner {
	out := map[string]Owner{}
	for _, e := range es {
		if m := brewRe.FindStringSubmatch(e.Target); m != nil {
			out[e.Path] = Owner{Source: plan.Brew, Pkg: m[2], Version: m[3], Cask: m[1] == "Caskroom"}
		}
	}
	return out
}

// Npm claims binaries that resolve into a global node_modules.
type Npm struct{}

var npmRe = regexp.MustCompile(`^(.*/lib/node_modules/((?:@[^/]+/)?[^/]+))/`)

func (Npm) Name() string { return "npm" }

func (Npm) Resolve(_ context.Context, es []scan.Entry) map[string]Owner {
	out := map[string]Owner{}
	for _, e := range es {
		m := npmRe.FindStringSubmatch(e.Target)
		if m == nil {
			continue
		}
		o := Owner{Source: plan.Npm, Pkg: m[2]}
		if b, err := os.ReadFile(filepath.Join(m[1], "package.json")); err == nil {
			var pj struct{ Version string }
			if json.Unmarshal(b, &pj) == nil {
				o.Version = pj.Version
			}
		}
		out[e.Path] = o
	}
	return out
}

// Pipx claims binaries that resolve into a pipx venv.
type Pipx struct{}

var pipxRe = regexp.MustCompile(`/pipx/venvs/([^/]+)/`)

func (Pipx) Name() string { return "pipx" }

func (Pipx) Resolve(_ context.Context, es []scan.Entry) map[string]Owner {
	out := map[string]Owner{}
	for _, e := range es {
		if m := pipxRe.FindStringSubmatch(e.Target); m != nil {
			out[e.Path] = Owner{Source: plan.Pipx, Pkg: m[1]}
		}
	}
	return out
}

// Cargo claims binaries in cargo's bin dir that cargo's ledger lists.
type Cargo struct {
	Home string // defaults to scan.CargoHome()
}

func (Cargo) Name() string { return "cargo" }

func (c Cargo) Resolve(_ context.Context, es []scan.Entry) map[string]Owner {
	home := c.Home
	if home == "" {
		home = scan.CargoHome()
	}
	b, err := os.ReadFile(filepath.Join(home, ".crates2.json"))
	if err != nil {
		return nil
	}
	var ledger struct {
		Installs map[string]struct {
			Bins []string `json:"bins"`
		} `json:"installs"`
	}
	if json.Unmarshal(b, &ledger) != nil {
		return nil
	}
	byBin := map[string]Owner{}
	for key, inst := range ledger.Installs {
		// key: "ripgrep 14.1.0 (registry+https://...)"
		f := strings.Fields(key)
		if len(f) < 2 {
			continue
		}
		for _, bin := range inst.Bins {
			byBin[bin] = Owner{Source: plan.Cargo, Pkg: f[0], Version: f[1]}
		}
	}
	bin := filepath.Join(home, "bin")
	out := map[string]Owner{}
	for _, e := range es {
		if filepath.Clean(e.Dir) != bin {
			continue
		}
		if o, ok := byBin[e.Name]; ok {
			out[e.Path] = o
		}
	}
	return out
}

// GoInstall claims Go binaries in the `go install` directory, reading the
// module path from the binary's embedded build info.
type GoInstall struct {
	Dir string // defaults to scan.GoBinDir()
}

func (GoInstall) Name() string { return "go" }

func (g GoInstall) Resolve(_ context.Context, es []scan.Entry) map[string]Owner {
	dir := g.Dir
	if dir == "" {
		dir = scan.GoBinDir()
	}
	out := map[string]Owner{}
	for _, e := range es {
		if filepath.Clean(e.Dir) != filepath.Clean(dir) || e.Target == "" {
			continue
		}
		bi, err := buildinfo.ReadFile(e.Target)
		if err != nil || bi.Path == "" {
			continue
		}
		out[e.Path] = Owner{Source: plan.GoBin, Pkg: bi.Path, Version: bi.Main.Version}
	}
	return out
}
