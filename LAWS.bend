# LAWS.bend: the rules tidybin may never break.
#
# Humans own this file. Each law is proven in PROOF.bend, and the pre-commit
# hook refuses any commit while `bend PROOF.bend` reports SOME PROOFS FAIL.
# The spec helpers below are written independently of spec/model.bend on
# purpose: they say what we want, the model says how it is done.

import Base
import ./spec/model.bend as M

# -- spec helpers -----------------------------------------------------------------

# Sources that ship their own uninstaller. tidybin must delegate to it.
def is_managed(s: M.Source) -> Bool:
  match s:
    case M.Brew{}:
      True{}
    case M.Pkgutil{}:
      True{}
    case M.Dpkg{}:
      True{}
    case M.Rpm{}:
      True{}
    case M.Pacman{}:
      True{}
    case M.Npm{}:
      True{}
    case M.Cargo{}:
      True{}
    case M.GoBin{}:
      False{}
    case M.Pipx{}:
      True{}
    case M.Manual{}:
      False{}

# System package managers always need root.
def is_system_pm(s: M.Source) -> Bool:
  match s:
    case M.Brew{}:
      False{}
    case M.Pkgutil{}:
      True{}
    case M.Dpkg{}:
      True{}
    case M.Rpm{}:
      True{}
    case M.Pacman{}:
      True{}
    case M.Npm{}:
      False{}
    case M.Cargo{}:
      False{}
    case M.GoBin{}:
      False{}
    case M.Pipx{}:
      False{}
    case M.Manual{}:
      False{}

def is_open(l: M.Loc) -> Bool:
  match l:
    case M.Protected{}:
      False{}
    case M.Privileged{}:
      True{}
    case M.UserLoc{}:
      True{}

def deletes_binary_raw(steps: List<&2, M.Step>) -> Bool:
  match steps:
    case Nil{}:
      False{}
    case Con{M.TrashBin{p}, t}:
      True{}
    case Con{h, t}:
      deletes_binary_raw(t)

def trashes_anything(steps: List<&2, M.Step>) -> Bool:
  match steps:
    case Nil{}:
      False{}
    case Con{M.TrashBin{p}, t}:
      True{}
    case Con{M.TrashPkgFiles{}, t}:
      True{}
    case Con{M.TrashCfg{}, t}:
      True{}
    case Con{h, t}:
      trashes_anything(t)

def removes_binary(steps: List<&2, M.Step>) -> Bool:
  match steps:
    case Nil{}:
      False{}
    case Con{M.Delegate{p}, t}:
      True{}
    case Con{M.TrashBin{p}, t}:
      True{}
    case Con{M.TrashPkgFiles{}, t}:
      True{}
    case Con{h, t}:
      removes_binary(t)

def count_cfg_trash(steps: List<&2, M.Step>) -> Nat:
  match steps:
    case Nil{}:
      0n
    case Con{M.TrashCfg{}, t}:
      1n+count_cfg_trash(t)
    case Con{h, t}:
      count_cfg_trash(t)

def selected_in_home(cfgs: List<&2, M.Cfg>) -> Nat:
  match cfgs:
    case Nil{}:
      0n
    case Con{M.Cfg{True{}, M.Home{}}, t}:
      1n+selected_in_home(t)
    case Con{h, t}:
      selected_in_home(t)

def cfg_quota(l: M.Loc, cfgs: List<&2, M.Cfg>) -> Nat:
  match l:
    case M.Protected{}:
      0n
    case M.Privileged{}:
      selected_in_home(cfgs)
    case M.UserLoc{}:
      selected_in_home(cfgs)

def spin8(f: M.Frame) -> M.Frame:
  M.next(M.next(M.next(M.next(M.next(M.next(M.next(M.next(f))))))))

# -- laws -------------------------------------------------------------------------

# LAW (SIP): a binary in macOS-protected territory is never touched, whatever
# its source, the operation, or the configs the user ticked.
law protected_refused:
  for s: M.Source
  for o: M.Op
  for cfgs: List<&2, M.Cfg>
  {M.plan(s, M.Protected{}, o, cfgs) == [M.Refuse{}] : List<&2, M.Step>}

# LAW (delegation): a binary owned by a package manager is never deleted by
# hand; its manager uninstalls it, so the manager's database stays true.
law managed_never_raw_deleted:
  for s: M.Source
  for l: M.Loc
  for o: M.Op
  for cfgs: List<&2, M.Cfg>
  {Bool.and(is_managed(s), deletes_binary_raw(M.plan(s, l, o, cfgs))) == False{} : Bool}

# LAW (update is safe): updating never trashes a binary, a package or a config.
law update_never_trashes:
  for s: M.Source
  for l: M.Loc
  for cfgs: List<&2, M.Cfg>
  {trashes_anything(M.plan(s, l, M.Update{}, cfgs)) == False{} : Bool}

# LAW (configs): tidying trashes exactly the configs the user selected that
# live inside $HOME: nothing unselected, nothing in /etc or /Library.
law only_selected_home_configs:
  for s: M.Source
  for l: M.Loc
  for cfgs: List<&2, M.Cfg>
  {count_cfg_trash(M.plan(s, l, M.Tidy{}, cfgs)) == cfg_quota(l, cfgs) : Nat}

# LAW (tidy works): tidying a binary outside SIP territory always removes it.
law tidy_removes_binary:
  for s: M.Source
  for l: M.Loc
  for cfgs: List<&2, M.Cfg>
  {removes_binary(M.plan(s, l, M.Tidy{}, cfgs)) == is_open(l) : Bool}

# LAW (dry run): a dry run has no effects and never asks for sudo.
law dry_run_inert:
  for steps: List<&2, M.Step>
  {M.effects(M.Dry{}, steps) == [] : List<&2, M.Step>}

law dry_run_never_sudo:
  for steps: List<&2, M.Step>
  {M.needs_sudo(M.Dry{}, steps) == False{} : Bool}

# LAW (brew): Homebrew refuses to run as root, so tidybin never sudo's it.
law brew_never_sudo:
  for l: M.Loc
  for o: M.Op
  for cfgs: List<&2, M.Cfg>
  {M.needs_sudo(M.Real{}, M.plan(M.Brew{}, l, o, cfgs)) == False{} : Bool}

# LAW (least privilege): user-level tools in user-writable dirs never trigger
# a Touch ID / password prompt.
law user_space_no_sudo:
  for s: M.Source
  for o: M.Op
  for cfgs: List<&2, M.Cfg>
  {Bool.and(Bool.not(is_system_pm(s)), M.needs_sudo(M.Real{}, M.plan(s, M.UserLoc{}, o, cfgs))) == False{} : Bool}

# LAW (escalation): tidying a hand-installed binary from a root-owned dir
# does ask for sudo, instead of failing halfway.
law root_owned_manual_escalates:
  for cfgs: List<&2, M.Cfg>
  {M.needs_sudo(M.Real{}, M.plan(M.Manual{}, M.Privileged{}, M.Tidy{}, cfgs)) == True{} : Bool}

# LAW (spinner): the braille spinner is a cycle of exactly eight frames.
law spinner_cycles:
  for f: M.Frame
  {spin8(f) == f : M.Frame}
