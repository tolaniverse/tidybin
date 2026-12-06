// Package plan is tidybin's decision core: given who installed a binary, where
// it lives and what the user wants, it returns the steps to run.
//
// It is a line-for-line port of spec/model.bend. LAWS.bend states the rules,
// PROOF.bend proves the Bend model obeys them, and conformance_test.go checks
// that this package computes exactly what the Bend model computes on the whole
// finite input domain. Change both together, or the build fails.
package plan

import "strings"

// Source is who installed a binary.
type Source int

const (
	Brew Source = iota
	Pkgutil
	Dpkg
	Rpm
	Pacman
	Npm
	Cargo
	GoBin
	Pipx
	Manual
)

// Sources lists every Source, in declaration order.
var Sources = []Source{Brew, Pkgutil, Dpkg, Rpm, Pacman, Npm, Cargo, GoBin, Pipx, Manual}

var sourceNames = [...]string{"Brew", "Pkgutil", "Dpkg", "Rpm", "Pacman", "Npm", "Cargo", "GoBin", "Pipx", "Manual"}

func (s Source) String() string { return sourceNames[s] }

// Label is the short lowercase name shown in the UI.
func (s Source) Label() string {
	switch s {
	case GoBin:
		return "go"
	case Manual:
		return "manual"
	}
	return strings.ToLower(sourceNames[s])
}

// Loc is where a binary lives.
type Loc int

const (
	Protected  Loc = iota // macOS SIP territory: never touched
	Privileged            // not writable by the current user
	UserLoc               // writable by the current user
)

var Locs = []Loc{Protected, Privileged, UserLoc}

var locNames = [...]string{"Protected", "Privileged", "UserLoc"}

func (l Loc) String() string { return locNames[l] }

// Op is what the user asked for.
type Op int

const (
	Tidy Op = iota
	Update
)

var Ops = []Op{Tidy, Update}

func (o Op) String() string { return [...]string{"Tidy", "Update"}[o] }

// Mode is whether a plan runs for real.
type Mode int

const (
	Dry Mode = iota
	Real
)

var Modes = []Mode{Dry, Real}

func (m Mode) String() string { return [...]string{"Dry", "Real"}[m] }

// Scope is where a config file lives.
type Scope int

const (
	Home Scope = iota
	Outside
)

func (s Scope) String() string { return [...]string{"Home", "Outside"}[s] }

// Cfg is the planner's view of a found config file.
type Cfg struct {
	Selected bool
	Scope    Scope
}

// Kind is the kind of a plan step.
type Kind int

const (
	Refuse Kind = iota
	Unsupported
	Delegate
	TrashBin
	TrashPkgFiles
	ForgetPkg
	TrashCfg
)

// Step is one step of a plan. Priv is meaningful for Delegate and TrashBin;
// use NeedsPriv to ask whether a step must run through sudo.
//
// CfgIndex points back into the cfgs slice for TrashCfg steps.
type Step struct {
	Kind     Kind
	Priv     bool
	CfgIndex int
}

// NeedsPriv mirrors step_priv in spec/model.bend.
func (s Step) NeedsPriv() bool {
	switch s.Kind {
	case Delegate, TrashBin:
		return s.Priv
	case TrashPkgFiles, ForgetPkg:
		return true
	}
	return false
}

func uninstallSteps(s Source, p bool) []Step {
	switch s {
	case Brew:
		return []Step{{Kind: Delegate, Priv: false}}
	case Pkgutil:
		return []Step{{Kind: TrashPkgFiles}, {Kind: ForgetPkg}}
	case Dpkg, Rpm, Pacman:
		return []Step{{Kind: Delegate, Priv: true}}
	case Npm, Cargo, Pipx:
		return []Step{{Kind: Delegate, Priv: p}}
	default: // GoBin, Manual
		return []Step{{Kind: TrashBin, Priv: p}}
	}
}

func updateSteps(s Source, p bool) []Step {
	switch s {
	case Brew:
		return []Step{{Kind: Delegate, Priv: false}}
	case Pkgutil, Manual:
		return []Step{{Kind: Unsupported}}
	case Dpkg, Rpm, Pacman:
		return []Step{{Kind: Delegate, Priv: true}}
	default: // Npm, Cargo, GoBin, Pipx
		return []Step{{Kind: Delegate, Priv: p}}
	}
}

func cfgSteps(cfgs []Cfg) []Step {
	var out []Step
	for i, c := range cfgs {
		if c.Selected && c.Scope == Home {
			out = append(out, Step{Kind: TrashCfg, CfgIndex: i})
		}
	}
	return out
}

// Plan returns the steps for running op on a binary from source s at loc l.
func Plan(s Source, l Loc, o Op, cfgs []Cfg) []Step {
	if l == Protected {
		return []Step{{Kind: Refuse}}
	}
	p := l == Privileged
	if o == Update {
		return updateSteps(s, p)
	}
	return append(uninstallSteps(s, p), cfgSteps(cfgs)...)
}

// Effects returns the steps that actually touch the system.
func Effects(m Mode, steps []Step) []Step {
	if m == Dry {
		return nil
	}
	return steps
}

// NeedsSudo reports whether tidybin must authenticate before executing.
func NeedsSudo(m Mode, steps []Step) bool {
	for _, s := range Effects(m, steps) {
		if s.NeedsPriv() {
			return true
		}
	}
	return false
}

// Executable reports whether a plan has anything to run.
func Executable(steps []Step) bool {
	for _, s := range steps {
		if s.Kind == Refuse || s.Kind == Unsupported {
			return false
		}
	}
	return len(steps) > 0
}

func boolShow(b bool) string {
	if b {
		return "True"
	}
	return "False"
}

// Show renders a step exactly like show_step in spec/model.bend.
func (s Step) Show() string {
	switch s.Kind {
	case Refuse:
		return "refuse"
	case Unsupported:
		return "unsupported"
	case Delegate:
		return "delegate:" + boolShow(s.Priv)
	case TrashBin:
		return "trash-bin:" + boolShow(s.Priv)
	case TrashPkgFiles:
		return "trash-pkg-files"
	case ForgetPkg:
		return "forget-pkg"
	case TrashCfg:
		return "trash-cfg"
	}
	return "?"
}

// ShowSteps renders steps exactly like show_steps in spec/model.bend.
func ShowSteps(steps []Step) string {
	var b strings.Builder
	for _, s := range steps {
		b.WriteString(s.Show())
		b.WriteString(" ")
	}
	return b.String()
}
