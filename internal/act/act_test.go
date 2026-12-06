package act

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/tolaniverse/tidybin/internal/configs"
	"github.com/tolaniverse/tidybin/internal/plan"
	"github.com/tolaniverse/tidybin/internal/resolve"
	"github.com/tolaniverse/tidybin/internal/scan"
)

func fakePkgFiles(resolve.Owner) ([]string, []string, error) {
	return []string{"/opt/x/bin/x", "/opt/x/lib/libx.dylib"}, []string{"/opt/x/bin", "/opt/x/lib"}, nil
}

func item(s plan.Source, l plan.Loc) Item {
	return Item{
		Entry: scan.Entry{Name: "x", Path: "/somewhere/bin/x", Dir: "/somewhere/bin", Target: "/somewhere/bin/x", Loc: l},
		Owner: resolve.Owner{Source: s, Pkg: "xpkg", Root: "/opt/x"},
		Configs: []configs.Found{
			{Path: "/home/u/.config/x", Scope: plan.Home, Selected: true},
			{Path: "/home/u/.x", Scope: plan.Home, Selected: false},
			{Path: "/etc/x", Scope: plan.Outside, Selected: true},
		},
	}
}

// The commands must carry out the proven plan faithfully: one command per
// step, privilege exactly as the plan says, sudo exactly where privileged.
func TestBuildFollowsPlan(t *testing.T) {
	for _, s := range plan.Sources {
		for _, l := range plan.Locs {
			for _, op := range plan.Ops {
				it := item(s, l)
				steps := it.Plan(op)
				cmds, err := Build(it, op, steps, fakePkgFiles)
				if err != nil {
					t.Fatalf("%v %v %v: %v", s, l, op, err)
				}
				if len(cmds) != len(steps) {
					t.Fatalf("%v %v %v: %d commands for %d steps", s, l, op, len(cmds), len(steps))
				}
				for i, c := range cmds {
					if c.Priv != steps[i].NeedsPriv() {
						t.Errorf("%v %v %v step %d: Priv %v, plan says %v", s, l, op, i, c.Priv, steps[i].NeedsPriv())
					}
					if len(c.Argv) > 0 && (c.Argv[0] == "sudo") != c.Priv {
						t.Errorf("%v %v %v: argv %v vs Priv %v", s, l, op, c.Argv, c.Priv)
					}
					if s == plan.Brew && len(c.Argv) > 0 && c.Argv[0] == "sudo" {
						t.Errorf("brew must never run as root: %v", c.Argv)
					}
					for _, p := range c.Trash {
						if p == "/etc/x" || p == "/home/u/.x" {
							t.Errorf("%v %v %v: trashes %s, which is unselected or outside $HOME", s, l, op, p)
						}
					}
				}
			}
		}
	}
}

func TestBuildDelegates(t *testing.T) {
	cases := []struct {
		s    plan.Source
		op   plan.Op
		want string
	}{
		{plan.Brew, plan.Tidy, "brew uninstall xpkg"},
		{plan.Brew, plan.Update, "brew upgrade xpkg"},
		{plan.Npm, plan.Update, "npm install -g xpkg@latest"},
		{plan.Cargo, plan.Tidy, "cargo uninstall xpkg"},
		{plan.Pipx, plan.Update, "pipx upgrade xpkg"},
		{plan.GoBin, plan.Update, "go install xpkg@latest"},
		{plan.Dpkg, plan.Tidy, "apt-get remove -y xpkg"},
		{plan.Pacman, plan.Tidy, "pacman -R --noconfirm xpkg"},
	}
	for _, c := range cases {
		it := item(c.s, plan.UserLoc)
		cmds, err := Build(it, c.op, it.Plan(c.op), fakePkgFiles)
		if err != nil {
			t.Fatal(err)
		}
		args := cmds[0].Argv
		if args[0] == "sudo" {
			args = args[3:]
		}
		got := filepath.Base(args[0]) + " " + strings.Join(args[1:], " ")
		if got != c.want {
			t.Errorf("%v %v: %q, want %q", c.s, c.op, got, c.want)
		}
	}
}

func TestEffectsDryRunsNothing(t *testing.T) {
	it := item(plan.Manual, plan.UserLoc)
	cmds, _ := Build(it, plan.Tidy, it.Plan(plan.Tidy), fakePkgFiles)
	if len(Effects(plan.Dry, cmds)) != 0 {
		t.Fatal("dry run must execute nothing")
	}
	if len(Effects(plan.Real, cmds)) != len(cmds) {
		t.Fatal("real run must execute everything")
	}
}

func TestSafeToTouch(t *testing.T) {
	for _, p := range []string{"/", "/usr/local/bin", "/opt", "/System/Library/x", "/usr/bin/ls", "/etc/hosts", "/Applications"} {
		if safeToTouch(p) {
			t.Errorf("%s must be off limits", p)
		}
	}
	for _, p := range []string{"/opt/vagrant", "/opt/vagrant/bin/vagrant", "/usr/local/bin/vagrant", "/Applications/Foo.app"} {
		if !safeToTouch(p) {
			t.Errorf("%s should be allowed", p)
		}
	}
}

func TestTrashAndJournal(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, ".local", "share"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(home, ".local", "state"))

	bin := filepath.Join(home, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	tool := filepath.Join(bin, "tool")
	if err := os.WriteFile(tool, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	// Something with the same name already in the trash.
	if err := os.MkdirAll(TrashDir(), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(TrashDir(), "tool"), nil, 0o644); err != nil {
		t.Fatal(err)
	}

	r := Run(context.Background(), Command{Step: plan.Step{Kind: plan.TrashBin}, Trash: []string{tool}})
	if r.Err != nil {
		t.Fatal(r.Err)
	}
	if _, err := os.Stat(tool); !os.IsNotExist(err) {
		t.Fatal("tool still in place")
	}
	if len(r.Moved) != 1 || filepath.Base(r.Moved[0].To) != "tool (bin)" {
		t.Fatalf("moved: %+v", r.Moved)
	}
	if _, err := os.Stat(r.Moved[0].To); err != nil {
		t.Fatal("not in the trash:", err)
	}
	if runtime.GOOS == "linux" {
		if _, err := os.Stat(filepath.Join(filepath.Dir(TrashDir()), "info", "tool (bin).trashinfo")); err != nil {
			t.Error("missing .trashinfo:", err)
		}
	}

	if err := Record("Tidy", tool, r); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(JournalPath())
	if err != nil || !strings.Contains(string(b), `"from":"`+tool+`"`) {
		t.Fatalf("journal: %s %v", b, err)
	}
}
