package resolve

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/tolaniverse/tidybin/internal/plan"
	"github.com/tolaniverse/tidybin/internal/scan"
)

func entry(path, target string) scan.Entry {
	return scan.Entry{Name: filepath.Base(path), Path: path, Dir: filepath.Dir(path), Target: target, Loc: plan.UserLoc}
}

func TestPathResolvers(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		r    Resolver
		e    scan.Entry
		want Owner
	}{
		{Brew{}, entry("/opt/homebrew/bin/rg", "/opt/homebrew/Cellar/ripgrep/14.1.0/bin/rg"),
			Owner{Source: plan.Brew, Pkg: "ripgrep", Version: "14.1.0"}},
		{Brew{}, entry("/opt/homebrew/bin/code", "/opt/homebrew/Caskroom/visual-studio-code/1.90/x/code"),
			Owner{Source: plan.Brew, Pkg: "visual-studio-code", Version: "1.90", Cask: true}},
		{Npm{}, entry("/usr/local/bin/tsc", "/nonexistent/lib/node_modules/typescript/bin/tsc"),
			Owner{Source: plan.Npm, Pkg: "typescript"}},
		{Npm{}, entry("/usr/local/bin/nest", "/nonexistent/lib/node_modules/@nestjs/cli/bin/nest.js"),
			Owner{Source: plan.Npm, Pkg: "@nestjs/cli"}},
		{Pipx{}, entry("/home/u/.local/bin/black", "/home/u/.local/pipx/venvs/black/bin/black"),
			Owner{Source: plan.Pipx, Pkg: "black"}},
	}
	for _, c := range cases {
		got := c.r.Resolve(ctx, []scan.Entry{c.e})[c.e.Path]
		if got != c.want {
			t.Errorf("%s(%s) = %+v, want %+v", c.r.Name(), c.e.Target, got, c.want)
		}
	}
	// Not claimed: a plain file.
	plain := entry("/usr/local/bin/tool", "/usr/local/bin/tool")
	for _, r := range []Resolver{Brew{}, Npm{}, Pipx{}} {
		if _, ok := r.Resolve(ctx, []scan.Entry{plain})[plain.Path]; ok {
			t.Errorf("%s claimed a plain file", r.Name())
		}
	}
}

func TestCargo(t *testing.T) {
	home := t.TempDir()
	ledger := `{"installs":{"ripgrep 14.1.0 (registry+https://github.com/rust-lang/crates.io-index)":{"bins":["rg"]}}}`
	if err := os.WriteFile(filepath.Join(home, ".crates2.json"), []byte(ledger), 0o644); err != nil {
		t.Fatal(err)
	}
	rg := entry(filepath.Join(home, "bin", "rg"), filepath.Join(home, "bin", "rg"))
	other := entry(filepath.Join(home, "bin", "rustc"), filepath.Join(home, "bin", "rustc"))
	elsewhere := entry("/usr/local/bin/rg", "/usr/local/bin/rg")
	got := Cargo{Home: home}.Resolve(context.Background(), []scan.Entry{rg, other, elsewhere})
	if want := (Owner{Source: plan.Cargo, Pkg: "ripgrep", Version: "14.1.0"}); got[rg.Path] != want {
		t.Errorf("rg: %+v", got[rg.Path])
	}
	if len(got) != 1 {
		t.Errorf("only rg in cargo's bin is cargo's: %+v", got)
	}
}

type fake struct {
	name  string
	claim map[string]Owner
	saw   *[]string
}

func (f fake) Name() string { return f.name }
func (f fake) Resolve(_ context.Context, es []scan.Entry) map[string]Owner {
	for _, e := range es {
		*f.saw = append(*f.saw, e.Path)
	}
	return f.claim
}

func TestAllPriorityAndStages(t *testing.T) {
	a, b, c := entry("/b/a", "/b/a"), entry("/b/b", "/b/b"), entry("/b/c", "/b/c")
	var saw1, saw2, saw3 []string
	stages := [][]Resolver{
		{
			fake{"first", map[string]Owner{a.Path: {Source: plan.Brew}}, &saw1},
			fake{"second", map[string]Owner{a.Path: {Source: plan.Npm}, b.Path: {Source: plan.Npm}}, &saw2},
		},
		{fake{"db", map[string]Owner{a.Path: {Source: plan.Dpkg}, b.Path: {Source: plan.Dpkg}}, &saw3}},
	}
	got := All(context.Background(), stages, []scan.Entry{a, b, c})
	if got[0].Source != plan.Brew {
		t.Errorf("a: first resolver in the chain must win, got %v", got[0].Source)
	}
	if got[1].Source != plan.Npm {
		t.Errorf("b: stage one must beat stage two, got %v", got[1].Source)
	}
	if got[2].Source != plan.Manual {
		t.Errorf("c: unclaimed must be Manual, got %v", got[2].Source)
	}
	if len(saw3) != 1 || saw3[0] != c.Path {
		t.Errorf("stage two must only see unclaimed entries, saw %v", saw3)
	}
}

func TestUsrMergeAlt(t *testing.T) {
	for in, want := range map[string]string{"/usr/bin/ls": "/bin/ls", "/bin/ls": "/usr/bin/ls", "/sbin/ip": "/usr/sbin/ip"} {
		if got, ok := usrMergeAlt(in); !ok || got != want {
			t.Errorf("usrMergeAlt(%s) = %s", in, got)
		}
	}
	if _, ok := usrMergeAlt("/usr/local/bin/x"); ok {
		t.Error("/usr/local has no alias")
	}
}
