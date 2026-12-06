package plan

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	spinner "github.com/tolaniverse/tidybin/internal/spin"
)

// The conformance test is the bridge between the proofs and the binary.
//
// PROOF.bend proves that spec/model.bend obeys LAWS.bend. This test makes the
// Bend model compute the plan for every input in the domain (every source,
// location, operation, mode, and every list of up to maxCfgs configs), makes
// this Go package compute the same, and requires the two outputs to be
// identical. Together: the shipped Go planner obeys the laws on its whole
// input domain.

const maxCfgs = 3

var cfgValues = []Cfg{
	{Selected: true, Scope: Home},
	{Selected: true, Scope: Outside},
	{Selected: false, Scope: Home},
	{Selected: false, Scope: Outside},
}

func cfgLists(n int) [][]Cfg {
	out := [][]Cfg{{}}
	frontier := [][]Cfg{{}}
	for i := 0; i < n; i++ {
		var next [][]Cfg
		for _, prefix := range frontier {
			for _, c := range cfgValues {
				l := append(append([]Cfg{}, prefix...), c)
				next = append(next, l)
			}
		}
		out = append(out, next...)
		frontier = next
	}
	return out
}

type tcase struct {
	label string
	s     Source
	l     Loc
	o     Op
	m     Mode
	cfgs  []Cfg
}

func allCases() []tcase {
	var cs []tcase
	for _, s := range Sources {
		for _, l := range Locs {
			for _, o := range Ops {
				for _, m := range Modes {
					for _, cfgs := range cfgLists(maxCfgs) {
						var parts []string
						for _, c := range cfgs {
							parts = append(parts, fmt.Sprintf("%s/%s", boolShow(c.Selected), c.Scope))
						}
						label := fmt.Sprintf("%s %s %s %s [%s]", s, l, o, m, strings.Join(parts, ","))
						cs = append(cs, tcase{label, s, l, o, m, cfgs})
					}
				}
			}
		}
	}
	return cs
}

func goLine(c tcase) string {
	p := Plan(c.s, c.l, c.o, c.cfgs)
	return c.label + " => " + ShowSteps(Effects(c.m, p)) + "| sudo=" + boolShow(NeedsSudo(c.m, p))
}

func bendCase(c tcase) string {
	var cfgs []string
	for _, x := range c.cfgs {
		cfgs = append(cfgs, fmt.Sprintf("M.Cfg{%s{}, M.%s{}}", boolShow(x.Selected), x.Scope))
	}
	return fmt.Sprintf("Leaf{Case{%q, M.%s{}, M.%s{}, M.%s{}, M.%s{}, [%s]}}",
		c.label, c.s, c.l, c.o, c.m, strings.Join(cfgs, ", "))
}

// bendTree emits the cases as a balanced tree, so the Bend side renders them
// with parallel calls.
func bendTree(cs []tcase, indent string) string {
	if len(cs) == 1 {
		return indent + bendCase(cs[0])
	}
	mid := len(cs) / 2
	return indent + "Node{\n" + bendTree(cs[:mid], indent+" ") + ",\n" + bendTree(cs[mid:], indent+" ") + "}"
}

const bendHarness = `import Base
import ./model.bend as M

type Case is Data:
  Case{label: String, s: M.Source, l: M.Loc, o: M.Op, m: M.Mode, cfgs: List<&2, M.Cfg>}

type Tree is Data:
  Leaf{c: Case}
  Node{l: Tree, r: Tree}

def render_case(c: Case) -> String:
  match c:
    case Case{label, s, l, o, +m, cfgs}:
      +p = M.plan(s, l, o, cfgs)
      label ++ " => " ++ M.show_steps(M.effects(m, p)) ++ "| sudo=" ++ Bool.show(M.needs_sudo(m, p)) ++ "\n"

def render(t: Tree) -> String:
  match t:
    case Leaf{c}:
      render_case(c)
    case Node{l, r}:
      a b = render(l) render(r)
      a ++ b

def spin(n: Nat, f: M.Frame) -> String:
  match n:
    case 0n:
      ""
    case 1n+k:
      +g = f
      M.glyph(g) ++ spin(k, M.next(g))

def cases() -> Tree:
%s

def main() -> IO(Unit):
  do IO<Unit>:
    IO.print(render(cases()))
    IO.print("spinner " ++ spin(16n, M.F0{}))
`

func bendBin(t *testing.T) string {
	if p, err := exec.LookPath("bend"); err == nil {
		return p
	}
	home, _ := os.UserHomeDir()
	p := filepath.Join(home, ".bend", "bin", "bend")
	if _, err := os.Stat(p); err == nil {
		return p
	}
	t.Fatal("bend is required to verify tidybin: curl -fsSL https://bend-lang.com/install.sh | sh")
	return ""
}

func TestConformsToBendModel(t *testing.T) {
	bend := bendBin(t)
	cs := allCases()

	dir := t.TempDir()
	model, err := os.ReadFile(filepath.Join("..", "..", "spec", "model.bend"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "model.bend"), model, 0o644); err != nil {
		t.Fatal(err)
	}
	src := fmt.Sprintf(bendHarness, bendTree(cs, "  "))
	harness := filepath.Join(dir, "conformance.bend")
	if err := os.WriteFile(harness, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command(bend, harness)
	cmd.Env = append(os.Environ(), "BEND_NO_TELEMETRY=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("bend failed: %v\n%s", err, out)
	}

	var got []string
	for _, line := range strings.Split(string(out), "\n") {
		if line != "" {
			got = append(got, line)
		}
	}
	var want []string
	for _, c := range cs {
		want = append(want, goLine(c))
	}
	var spin strings.Builder
	for i, f := 0, 0; i < 16; i, f = i+1, spinner.Next(f) {
		spin.WriteString(spinner.Frames[f])
	}
	want = append(want, "spinner "+spin.String())

	if len(got) != len(want) {
		t.Fatalf("bend printed %d lines, go computed %d\nlast bend lines:\n%s",
			len(got), len(want), strings.Join(got[max(0, len(got)-5):], "\n"))
	}
	bad := 0
	for i := range want {
		if got[i] != want[i] {
			bad++
			if bad <= 10 {
				t.Errorf("divergence from spec/model.bend\n bend: %s\n   go: %s", got[i], want[i])
			}
		}
	}
	if bad > 0 {
		t.Fatalf("%d of %d cases diverge from the proven model", bad, len(want))
	}
	t.Logf("%d cases agree with the proven Bend model", len(want))
}
