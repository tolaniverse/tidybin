# PROOF.bend: proofs that spec/model.bend obeys LAWS.bend.
#
# Run `bend PROOF.bend` (or `make verify`). The pre-commit hook blocks every
# commit until this prints ALL PROOFS CHECK.

import Base
import ./spec/model.bend as M
import ./LAWS.bend as Laws

# -- lemmas about the config steps ------------------------------------------------

def cfg_no_raw(cfgs: List<&2, M.Cfg>) -> {Laws.deletes_binary_raw(M.cfg_steps(cfgs)) == False{} : Bool}:
  match cfgs:
    case Nil{}:
      {==}
    case Con{M.Cfg{sel, sc}, t}:
      match sel sc:
        case True{} M.Home{}:
          cfg_no_raw(t)
        case True{} M.Outside{}:
          cfg_no_raw(t)
        case False{} M.Home{}:
          cfg_no_raw(t)
        case False{} M.Outside{}:
          cfg_no_raw(t)

def cfg_no_priv(cfgs: List<&2, M.Cfg>) -> {M.any_priv(M.cfg_steps(cfgs)) == False{} : Bool}:
  match cfgs:
    case Nil{}:
      {==}
    case Con{M.Cfg{sel, sc}, t}:
      match sel sc:
        case True{} M.Home{}:
          cfg_no_priv(t)
        case True{} M.Outside{}:
          cfg_no_priv(t)
        case False{} M.Home{}:
          cfg_no_priv(t)
        case False{} M.Outside{}:
          cfg_no_priv(t)

def cfg_count(cfgs: List<&2, M.Cfg>) -> {Laws.count_cfg_trash(M.cfg_steps(cfgs)) == Laws.selected_in_home(cfgs) : Nat}:
  match cfgs:
    case Nil{}:
      {==}
    case Con{M.Cfg{sel, sc}, t}:
      match sel sc:
        case True{} M.Home{}:
          %cfg_count(t) : {1n+Laws.count_cfg_trash(M.cfg_steps(t)) == 1n+_ : Nat}
          {==}
        case True{} M.Outside{}:
          cfg_count(t)
        case False{} M.Home{}:
          cfg_count(t)
        case False{} M.Outside{}:
          cfg_count(t)

# -- lemmas about body, for an arbitrary privilege bit p --------------------------

def managed_body(s: M.Source, -p: Bool, o: M.Op, cfgs: List<&2, M.Cfg>) -> {Bool.and(Laws.is_managed(s), Laws.deletes_binary_raw(M.body(s, p, o, cfgs))) == False{} : Bool}:
  match s:
    case M.Brew{}:
      match o:
        case M.Tidy{}:
          cfg_no_raw(cfgs)
        case M.Update{}:
          {==}
    case M.Pkgutil{}:
      match o:
        case M.Tidy{}:
          cfg_no_raw(cfgs)
        case M.Update{}:
          {==}
    case M.Dpkg{}:
      match o:
        case M.Tidy{}:
          cfg_no_raw(cfgs)
        case M.Update{}:
          {==}
    case M.Rpm{}:
      match o:
        case M.Tidy{}:
          cfg_no_raw(cfgs)
        case M.Update{}:
          {==}
    case M.Pacman{}:
      match o:
        case M.Tidy{}:
          cfg_no_raw(cfgs)
        case M.Update{}:
          {==}
    case M.Npm{}:
      match o:
        case M.Tidy{}:
          cfg_no_raw(cfgs)
        case M.Update{}:
          {==}
    case M.Cargo{}:
      match o:
        case M.Tidy{}:
          cfg_no_raw(cfgs)
        case M.Update{}:
          {==}
    case M.GoBin{}:
      {==}
    case M.Pipx{}:
      match o:
        case M.Tidy{}:
          cfg_no_raw(cfgs)
        case M.Update{}:
          {==}
    case M.Manual{}:
      {==}

def and_false(b: Bool) -> {Bool.and(b, False{}) == False{} : Bool}:
  match b:
    case False{}:
      {==}
    case True{}:
      {==}

def update_body(s: M.Source, -p: Bool) -> {Laws.trashes_anything(M.update_steps(s, p)) == False{} : Bool}:
  match s:
    case M.Brew{}:
      {==}
    case M.Pkgutil{}:
      {==}
    case M.Dpkg{}:
      {==}
    case M.Rpm{}:
      {==}
    case M.Pacman{}:
      {==}
    case M.Npm{}:
      {==}
    case M.Cargo{}:
      {==}
    case M.GoBin{}:
      {==}
    case M.Pipx{}:
      {==}
    case M.Manual{}:
      {==}

def tidy_count(s: M.Source, -p: Bool, cfgs: List<&2, M.Cfg>) -> {Laws.count_cfg_trash(M.body(s, p, M.Tidy{}, cfgs)) == Laws.selected_in_home(cfgs) : Nat}:
  match s:
    case M.Brew{}:
      cfg_count(cfgs)
    case M.Pkgutil{}:
      cfg_count(cfgs)
    case M.Dpkg{}:
      cfg_count(cfgs)
    case M.Rpm{}:
      cfg_count(cfgs)
    case M.Pacman{}:
      cfg_count(cfgs)
    case M.Npm{}:
      cfg_count(cfgs)
    case M.Cargo{}:
      cfg_count(cfgs)
    case M.GoBin{}:
      cfg_count(cfgs)
    case M.Pipx{}:
      cfg_count(cfgs)
    case M.Manual{}:
      cfg_count(cfgs)

def tidy_removes(s: M.Source, -p: Bool, -cfgs: List<&2, M.Cfg>) -> {Laws.removes_binary(M.body(s, p, M.Tidy{}, cfgs)) == True{} : Bool}:
  match s:
    case M.Brew{}:
      {==}
    case M.Pkgutil{}:
      {==}
    case M.Dpkg{}:
      {==}
    case M.Rpm{}:
      {==}
    case M.Pacman{}:
      {==}
    case M.Npm{}:
      {==}
    case M.Cargo{}:
      {==}
    case M.GoBin{}:
      {==}
    case M.Pipx{}:
      {==}
    case M.Manual{}:
      {==}

def user_body(s: M.Source, o: M.Op, cfgs: List<&2, M.Cfg>) -> {Bool.and(Bool.not(Laws.is_system_pm(s)), M.any_priv(M.body(s, False{}, o, cfgs))) == False{} : Bool}:
  match s:
    case M.Brew{}:
      match o:
        case M.Tidy{}:
          cfg_no_priv(cfgs)
        case M.Update{}:
          {==}
    case M.Pkgutil{}:
      {==}
    case M.Dpkg{}:
      {==}
    case M.Rpm{}:
      {==}
    case M.Pacman{}:
      {==}
    case M.Npm{}:
      match o:
        case M.Tidy{}:
          cfg_no_priv(cfgs)
        case M.Update{}:
          {==}
    case M.Cargo{}:
      match o:
        case M.Tidy{}:
          cfg_no_priv(cfgs)
        case M.Update{}:
          {==}
    case M.GoBin{}:
      match o:
        case M.Tidy{}:
          cfg_no_priv(cfgs)
        case M.Update{}:
          {==}
    case M.Pipx{}:
      match o:
        case M.Tidy{}:
          cfg_no_priv(cfgs)
        case M.Update{}:
          {==}
    case M.Manual{}:
      match o:
        case M.Tidy{}:
          cfg_no_priv(cfgs)
        case M.Update{}:
          {==}

def brew_body(-p: Bool, o: M.Op, cfgs: List<&2, M.Cfg>) -> {M.any_priv(M.body(M.Brew{}, p, o, cfgs)) == False{} : Bool}:
  match o:
    case M.Tidy{}:
      cfg_no_priv(cfgs)
    case M.Update{}:
      {==}

# -- the laws -----------------------------------------------------------------------

def Laws.protected_refused(s, o, cfgs):
  {==}

def Laws.managed_never_raw_deleted(s, l, o, cfgs):
  match l:
    case M.Protected{}:
      and_false(Laws.is_managed(s))
    case M.Privileged{}:
      managed_body(s, True{}, o, cfgs)
    case M.UserLoc{}:
      managed_body(s, False{}, o, cfgs)

def Laws.update_never_trashes(s, l, cfgs):
  match l:
    case M.Protected{}:
      {==}
    case M.Privileged{}:
      update_body(s, True{})
    case M.UserLoc{}:
      update_body(s, False{})

def Laws.only_selected_home_configs(s, l, cfgs):
  match l:
    case M.Protected{}:
      {==}
    case M.Privileged{}:
      tidy_count(s, True{}, cfgs)
    case M.UserLoc{}:
      tidy_count(s, False{}, cfgs)

def Laws.tidy_removes_binary(s, l, cfgs):
  match l:
    case M.Protected{}:
      {==}
    case M.Privileged{}:
      tidy_removes(s, True{}, cfgs)
    case M.UserLoc{}:
      tidy_removes(s, False{}, cfgs)

def Laws.dry_run_inert(steps):
  {==}

def Laws.dry_run_never_sudo(steps):
  {==}

def Laws.brew_never_sudo(l, o, cfgs):
  match l:
    case M.Protected{}:
      {==}
    case M.Privileged{}:
      brew_body(True{}, o, cfgs)
    case M.UserLoc{}:
      brew_body(False{}, o, cfgs)

def Laws.user_space_no_sudo(s, o, cfgs):
  user_body(s, o, cfgs)

def Laws.root_owned_manual_escalates(cfgs):
  {==}

def Laws.spinner_cycles(f):
  match f:
    case M.F0{}:
      {==}
    case M.F1{}:
      {==}
    case M.F2{}:
      {==}
    case M.F3{}:
      {==}
    case M.F4{}:
      {==}
    case M.F5{}:
      {==}
    case M.F6{}:
      {==}
    case M.F7{}:
      {==}
