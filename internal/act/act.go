// Package act turns a plan (pure policy, proven in Bend) into concrete
// commands, and runs them.
//
// Every step is a Command value first, so the same list drives the preview,
// the dry run, the execution and the journal.
package act

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/tolaniverse/tidybin/internal/configs"
	"github.com/tolaniverse/tidybin/internal/plan"
	"github.com/tolaniverse/tidybin/internal/priv"
	"github.com/tolaniverse/tidybin/internal/resolve"
	"github.com/tolaniverse/tidybin/internal/scan"
)

// Item is one binary with everything known about it.
type Item struct {
	Entry   scan.Entry
	Owner   resolve.Owner
	Configs []configs.Found
}

// SourceLabel is the source as shown to people: binaries in SIP territory
// belong to macOS whatever the resolvers say.
func (it Item) SourceLabel() string {
	if it.Entry.Loc == plan.Protected {
		return "system"
	}
	return it.Owner.Source.Label()
}

// Plan asks the proven planner what to do with it.
func (it Item) Plan(op plan.Op) []plan.Step {
	return plan.Plan(it.Owner.Source, it.Entry.Loc, op, configs.PlanCfgs(it.Configs))
}

// Command is one runnable step.
type Command struct {
	Step  plan.Step
	Desc  string
	Argv  []string // exec steps, already sudo-wrapped when Priv
	Env   []string // extra environment for Argv
	Trash []string // paths to move to the trash
	Prune []string // directories to remove if they end up empty (pkg installs)
	Priv  bool
}

// Effects mirrors plan.Effects: a dry run executes nothing.
func Effects(m plan.Mode, cmds []Command) []Command {
	if m == plan.Dry {
		return nil
	}
	return cmds
}

// PkgFilesFunc lists a pkgutil package's files and directories, absolute.
type PkgFilesFunc func(o resolve.Owner) (files, dirs []string, err error)

// Build makes the commands for steps. It does no I/O apart from pkgFiles.
func Build(it Item, op plan.Op, steps []plan.Step, pkgFiles PkgFilesFunc) ([]Command, error) {
	var out []Command
	o := it.Owner
	for _, st := range steps {
		c := Command{Step: st, Priv: st.NeedsPriv()}
		switch st.Kind {
		case plan.Refuse:
			c.Desc = "refused: " + it.Entry.Dir + " is protected by macOS System Integrity Protection"
		case plan.Unsupported:
			c.Desc = fmt.Sprintf("%s has no updater; reinstall it from where it came from", o.Source.Label())
		case plan.Delegate:
			argv, env, err := delegate(it, op)
			if err != nil {
				return nil, err
			}
			c.Argv, c.Env = priv.Argv(c.Priv, argv...), env
			c.Desc = strings.Join(argv, " ")
		case plan.TrashBin:
			c.Trash = []string{it.Entry.Path}
			c.Desc = "move " + it.Entry.Path + " to the trash"
		case plan.TrashPkgFiles:
			files, dirs, err := pkgFiles(o)
			if err != nil {
				return nil, fmt.Errorf("listing files of %s: %w", o.Pkg, err)
			}
			c.Trash = append(files, it.Entry.Path)
			c.Prune = dirs
			if o.Root != "" && safeToTouch(o.Root) {
				c.Prune = append(c.Prune, o.Root)
			}
			c.Desc = fmt.Sprintf("move %d files of %s to the trash", len(c.Trash), o.Pkg)
		case plan.ForgetPkg:
			c.Argv = priv.Argv(true, "pkgutil", "--forget", o.Pkg)
			c.Desc = "pkgutil --forget " + o.Pkg
		case plan.TrashCfg:
			f := it.Configs[st.CfgIndex]
			c.Trash = []string{f.Path}
			c.Desc = "move " + f.Path + " to the trash"
		}
		out = append(out, c)
	}
	return out, nil
}

func delegate(it Item, op plan.Op) (argv, env []string, err error) {
	o, up := it.Owner, op == plan.Update
	pick := func(tidy, update []string) []string {
		if up {
			return update
		}
		return tidy
	}
	switch o.Source {
	case plan.Brew:
		cask := []string{}
		if o.Cask {
			cask = []string{"--cask"}
		}
		argv = append(pick([]string{"brew", "uninstall"}, []string{"brew", "upgrade"}), append(cask, o.Pkg)...)
	case plan.Dpkg:
		argv = pick([]string{"apt-get", "remove", "-y", o.Pkg}, []string{"apt-get", "install", "--only-upgrade", "-y", o.Pkg})
	case plan.Rpm:
		mgr := "dnf"
		if _, err := exec.LookPath("dnf"); err != nil {
			mgr = "yum"
		}
		argv = pick([]string{mgr, "remove", "-y", o.Pkg}, []string{mgr, "upgrade", "-y", o.Pkg})
	case plan.Pacman:
		argv = pick([]string{"pacman", "-R", "--noconfirm", o.Pkg}, []string{"pacman", "-S", "--needed", "--noconfirm", o.Pkg})
	case plan.Npm:
		argv = pick([]string{"npm", "uninstall", "-g", o.Pkg}, []string{"npm", "install", "-g", o.Pkg + "@latest"})
	case plan.Cargo:
		argv = pick([]string{"cargo", "uninstall", o.Pkg}, []string{"cargo", "install", o.Pkg})
	case plan.Pipx:
		argv = pick([]string{"pipx", "uninstall", o.Pkg}, []string{"pipx", "upgrade", o.Pkg})
	case plan.GoBin:
		if !up {
			return nil, nil, errors.New("go binaries have no uninstaller")
		}
		argv = []string{"go", "install", o.Pkg + "@latest"}
		env = []string{"GOBIN=" + it.Entry.Dir}
	default:
		return nil, nil, fmt.Errorf("%s has no package manager to delegate to", o.Source.Label())
	}
	// sudo's secure_path may not include /opt/homebrew/bin and friends.
	if p, err := exec.LookPath(argv[0]); err == nil {
		argv[0] = p
	}
	return argv, env, nil
}

// PkgFiles lists a pkgutil package's installed files using pkgutil itself.
// Anything under a system root is dropped: a third-party pkg may list
// shared directories like /usr/local/bin, and those are never pruned.
func PkgFiles(o resolve.Owner) (files, dirs []string, err error) {
	b, err := exec.Command("pkgutil", "--files", o.Pkg).Output()
	if err != nil {
		return nil, nil, err
	}
	for _, rel := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		if rel == "" {
			continue
		}
		p := filepath.Join(o.Root, rel)
		if !safeToTouch(p) {
			continue
		}
		fi, err := os.Lstat(p)
		if err != nil {
			continue
		}
		if fi.IsDir() {
			dirs = append(dirs, p)
		} else {
			files = append(files, p)
		}
	}
	return files, dirs, nil
}

var neverTouch = []string{"/System", "/usr/bin", "/usr/sbin", "/usr/lib", "/usr/libexec", "/bin", "/sbin", "/private/etc", "/etc"}

// sharedDirs may hold an installed file, but are never pruned themselves.
var sharedDirs = map[string]bool{
	"/": true, "/opt": true, "/usr": true, "/usr/local": true, "/usr/local/bin": true, "/usr/local/lib": true,
	"/usr/local/share": true, "/Applications": true, "/Library": true, "/Library/Application Support": true,
	"/Library/LaunchAgents": true, "/Library/LaunchDaemons": true, "/Library/Preferences": true,
	"/Library/Frameworks": true, "/Users": true, "/private": true, "/var": true, "/tmp": true,
}

func safeToTouch(p string) bool {
	p = filepath.Clean(p)
	if sharedDirs[p] {
		return false
	}
	for _, root := range neverTouch {
		if p == root || strings.HasPrefix(p, root+"/") {
			return false
		}
	}
	return true
}
