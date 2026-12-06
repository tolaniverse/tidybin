# tidybin's decision core, in Bend.
#
# The Go code in internal/plan and internal/spin is a port of this file.
# LAWS.bend states what must hold of it, PROOF.bend proves it, and
# internal/plan/conformance_test.go checks that the Go port computes exactly
# what this file computes on every case of the finite input domain.

import Base

# Who installed a binary.
type Source is Data:
  Brew{}
  Pkgutil{}
  Dpkg{}
  Rpm{}
  Pacman{}
  Npm{}
  Cargo{}
  GoBin{}
  Pipx{}
  Manual{}

# Where a binary lives.
#   Protected:  macOS SIP territory (/usr/bin, /bin, /sbin, /usr/sbin).
#   Privileged: not writable by the current user (root-owned /usr/local/bin).
#   UserLoc:    writable by the current user.
type Loc is Data:
  Protected{}
  Privileged{}
  UserLoc{}

type Op is Data:
  Tidy{}
  Update{}

type Mode is Data:
  Dry{}
  Real{}

# Where a found config file lives: inside $HOME or elsewhere (/etc, /Library).
type Scope is Data:
  Home{}
  Outside{}

type Cfg is Data:
  Cfg{selected: Bool, scope: Scope}

# One step of a plan. `priv` means the step must run through sudo.
type Step is Data:
  Refuse{}
  Unsupported{}
  Delegate{priv: Bool}
  TrashBin{priv: Bool}
  TrashPkgFiles{}
  ForgetPkg{}
  TrashCfg{}

# -- plan ---------------------------------------------------------------------

def uninstall_steps(s: Source, p: Bool) -> List<&2, Step>:
  match s:
    case Brew{}:
      [Delegate{False{}}]
    case Pkgutil{}:
      [TrashPkgFiles{}, ForgetPkg{}]
    case Dpkg{}:
      [Delegate{True{}}]
    case Rpm{}:
      [Delegate{True{}}]
    case Pacman{}:
      [Delegate{True{}}]
    case Npm{}:
      [Delegate{p}]
    case Cargo{}:
      [Delegate{p}]
    case GoBin{}:
      [TrashBin{p}]
    case Pipx{}:
      [Delegate{p}]
    case Manual{}:
      [TrashBin{p}]

def update_steps(s: Source, p: Bool) -> List<&2, Step>:
  match s:
    case Brew{}:
      [Delegate{False{}}]
    case Pkgutil{}:
      [Unsupported{}]
    case Dpkg{}:
      [Delegate{True{}}]
    case Rpm{}:
      [Delegate{True{}}]
    case Pacman{}:
      [Delegate{True{}}]
    case Npm{}:
      [Delegate{p}]
    case Cargo{}:
      [Delegate{p}]
    case GoBin{}:
      [Delegate{p}]
    case Pipx{}:
      [Delegate{p}]
    case Manual{}:
      [Unsupported{}]

# A config is trashed only when the user selected it and it lives in $HOME.
def cfg_step(sel: Bool, sc: Scope, rest: List<&2, Step>) -> List<&2, Step>:
  match sel sc:
    case True{} Home{}:
      TrashCfg{} <> rest
    case True{} Outside{}:
      rest
    case False{} _:
      rest

def cfg_steps(cfgs: List<&2, Cfg>) -> List<&2, Step>:
  match cfgs:
    case Nil{}:
      Nil{}
    case Con{Cfg{sel, sc}, t}:
      cfg_step(sel, sc, cfg_steps(t))

def body(s: Source, p: Bool, o: Op, cfgs: List<&2, Cfg>) -> List<&2, Step>:
  match o:
    case Tidy{}:
      List.append(&2, Step, uninstall_steps(s, p), cfg_steps(cfgs))
    case Update{}:
      update_steps(s, p)

def plan(s: Source, l: Loc, o: Op, cfgs: List<&2, Cfg>) -> List<&2, Step>:
  match l:
    case Protected{}:
      [Refuse{}]
    case Privileged{}:
      body(s, True{}, o, cfgs)
    case UserLoc{}:
      body(s, False{}, o, cfgs)

# -- execution ------------------------------------------------------------------

def step_priv(st: Step) -> Bool:
  match st:
    case Refuse{}:
      False{}
    case Unsupported{}:
      False{}
    case Delegate{p}:
      p
    case TrashBin{p}:
      p
    case TrashPkgFiles{}:
      True{}
    case ForgetPkg{}:
      True{}
    case TrashCfg{}:
      False{}

def any_priv(steps: List<&2, Step>) -> Bool:
  match steps:
    case Nil{}:
      False{}
    case Con{h, t}:
      Bool.or(step_priv(h), any_priv(t))

# The steps that actually touch the system. A dry run touches nothing.
def effects(m: Mode, steps: List<&2, Step>) -> List<&2, Step>:
  match m:
    case Dry{}:
      Nil{}
    case Real{}:
      steps

# Whether tidybin must ask for sudo (Touch ID / password) before executing.
def needs_sudo(m: Mode, steps: List<&2, Step>) -> Bool:
  any_priv(effects(m, steps))

# -- braille spinner --------------------------------------------------------------

# ⣾ ⣽ ⣻ ⢿ ⡿ ⣟ ⣯ ⣷
type Frame is Data:
  F0{}
  F1{}
  F2{}
  F3{}
  F4{}
  F5{}
  F6{}
  F7{}

def next(f: Frame) -> Frame:
  match f:
    case F0{}:
      F1{}
    case F1{}:
      F2{}
    case F2{}:
      F3{}
    case F3{}:
      F4{}
    case F4{}:
      F5{}
    case F5{}:
      F6{}
    case F6{}:
      F7{}
    case F7{}:
      F0{}

def glyph(f: Frame) -> String:
  match f:
    case F0{}:
      "⣾"
    case F1{}:
      "⣽"
    case F2{}:
      "⣻"
    case F3{}:
      "⢿"
    case F4{}:
      "⡿"
    case F5{}:
      "⣟"
    case F6{}:
      "⣯"
    case F7{}:
      "⣷"

# -- rendering, for the conformance test ----------------------------------------

def show_step(st: Step) -> String:
  match st:
    case Refuse{}:
      "refuse"
    case Unsupported{}:
      "unsupported"
    case Delegate{p}:
      "delegate:" ++ Bool.show(p)
    case TrashBin{p}:
      "trash-bin:" ++ Bool.show(p)
    case TrashPkgFiles{}:
      "trash-pkg-files"
    case ForgetPkg{}:
      "forget-pkg"
    case TrashCfg{}:
      "trash-cfg"

def show_steps(steps: List<&2, Step>) -> String:
  match steps:
    case Nil{}:
      ""
    case Con{h, t}:
      show_step(h) ++ " " ++ show_steps(t)
