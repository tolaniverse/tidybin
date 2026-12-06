// Command tidybin tracks the binaries in your bin directories, who installed
// them, and what they left behind, and tidies or updates them safely.
package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"text/tabwriter"

	tea "charm.land/bubbletea/v2"

	"github.com/tolaniverse/tidybin/internal/act"
	"github.com/tolaniverse/tidybin/internal/configs"
	"github.com/tolaniverse/tidybin/internal/plan"
	"github.com/tolaniverse/tidybin/internal/priv"
	"github.com/tolaniverse/tidybin/internal/scan"
	"github.com/tolaniverse/tidybin/internal/tui"
)

var version = "dev"

type dirList []string

func (d *dirList) String() string     { return strings.Join(*d, ",") }
func (d *dirList) Set(v string) error { *d = append(*d, v); return nil }

const usage = `tidybin: see, tidy and update what's installed in your bin directories.

usage:
  tidybin [--dir D]... [--dry-run]     open the TUI
  tidybin ls [--dir D]... [--json]     list binaries and who installed them
  tidybin plan [--update] NAME         show what tidying (or updating) NAME would do
  tidybin setup-touchid                let sudo accept Touch ID (macOS)
  tidybin history                      show what tidybin has done
  tidybin version

Default directories: /usr/local/bin, /usr/bin, plus /opt/homebrew/bin,
~/.local/bin, ~/go/bin and ~/.cargo/bin when they exist.
`

func main() {
	args := os.Args[1:]
	cmd := ""
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		cmd, args = args[0], args[1:]
	}
	var err error
	switch cmd {
	case "":
		err = runTUI(args)
	case "ls":
		err = runLs(args)
	case "plan":
		err = runPlan(args)
	case "setup-touchid":
		err = setupTouchID()
	case "history":
		err = history()
	case "version":
		fmt.Println("tidybin", version)
	case "help":
		fmt.Print(usage)
	default:
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "tidybin:", err)
		os.Exit(1)
	}
}

func flags(name string) (*flag.FlagSet, *dirList) {
	fs := flag.NewFlagSet(name, flag.ExitOnError)
	fs.Usage = func() { fmt.Fprint(os.Stderr, usage) }
	var dirs dirList
	fs.Var(&dirs, "dir", "directory to scan (repeatable)")
	return fs, &dirs
}

func pickDirs(d dirList) []string {
	if len(d) > 0 {
		return d
	}
	return scan.DefaultDirs()
}

func runTUI(args []string) error {
	fs, dirs := flags("tidybin")
	dry := fs.Bool("dry-run", false, "start in dry-run mode")
	fs.Parse(args)
	_, err := tea.NewProgram(tui.New(pickDirs(*dirs), *dry)).Run()
	return err
}

func runLs(args []string) error {
	fs, dirs := flags("ls")
	asJSON := fs.Bool("json", false, "print JSON")
	fs.Parse(args)
	items := tui.Scan(pickDirs(*dirs))
	if *asJSON {
		type row struct {
			Name, Path, Dir, Target, Source, Package, Version, Location string
			Size                                                        int64
		}
		var rows []row
		for _, it := range items {
			rows = append(rows, row{it.Entry.Name, it.Entry.Path, it.Entry.Dir, it.Entry.Target,
				it.SourceLabel(), it.Owner.Pkg, it.Owner.Version, it.Entry.Loc.String(), it.Entry.Size})
		}
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(rows)
	}
	tw := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "NAME\tSOURCE\tPACKAGE\tVERSION\tLOC\tPATH")
	for _, it := range items {
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\n", it.Entry.Name, it.SourceLabel(), it.Owner.Pkg,
			it.Owner.Version, it.Entry.Loc, it.Entry.Path)
	}
	return tw.Flush()
}

func runPlan(args []string) error {
	fs, dirs := flags("plan")
	update := fs.Bool("update", false, "plan an update instead of a tidy")
	fs.Parse(args)
	if fs.NArg() != 1 {
		return fmt.Errorf("plan needs exactly one binary name")
	}
	name := fs.Arg(0)
	var found []act.Item
	for _, it := range tui.Scan(pickDirs(*dirs)) {
		if it.Entry.Name == name {
			found = append(found, it)
		}
	}
	if len(found) == 0 {
		return fmt.Errorf("%s not found", name)
	}
	op := plan.Tidy
	if *update {
		op = plan.Update
	}
	for _, it := range found {
		it.Configs = configs.Find(configs.DefaultEnv(), configs.Keys(it.Entry.Name, it.Owner.Pkg))
		for i := range it.Configs {
			it.Configs[i].Selected = it.Configs[i].Scope == plan.Home // plan shows the most it could do
		}
		steps := it.Plan(op)
		cmds, err := act.Build(it, op, steps, act.PkgFiles)
		if err != nil {
			return err
		}
		fmt.Printf("%s  (%s %s, %s)\n", it.Entry.Path, it.SourceLabel(), it.Owner.Pkg, it.Entry.Loc)
		for i, c := range cmds {
			tag := ""
			if c.Priv {
				tag = "  [sudo]"
			}
			fmt.Printf("  %d. %s%s\n", i+1, c.Desc, tag)
		}
		if plan.NeedsSudo(plan.Real, steps) {
			fmt.Printf("  needs admin rights (%s)\n", priv.Method())
		}
		fmt.Println()
	}
	return nil
}

func setupTouchID() error {
	if runtime.GOOS != "darwin" {
		fmt.Println("Touch ID is a macOS feature. On Linux, sudo asks for your password,")
		fmt.Println("or your fingerprint if fprintd and pam_fprintd are set up.")
		return nil
	}
	if priv.TouchIDEnabled() {
		fmt.Println("sudo already accepts Touch ID.")
		return nil
	}
	if _, err := os.Stat(priv.SudoLocalTemplate); err != nil {
		return fmt.Errorf("%s is missing; this needs macOS 14 (Sonoma) or newer", priv.SudoLocalTemplate)
	}
	existing, _ := os.ReadFile(priv.SudoLocal)
	reattach := ""
	for _, p := range priv.ReattachModules {
		if _, err := os.Stat(p); err == nil {
			reattach = p
			break
		}
	}
	content := priv.SudoLocalWith(string(existing), reattach)
	fmt.Printf("tidybin will write %s:\n\n%s\n", priv.SudoLocal, indent(content))
	if reattach == "" {
		fmt.Println("tip: inside tmux, Touch ID also needs pam-reattach (brew install pam-reattach).")
	}
	fmt.Print("Write it? sudo will ask for your password once. [y/N] ")
	ans, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	if strings.ToLower(strings.TrimSpace(ans)) != "y" {
		fmt.Println("nothing changed.")
		return nil
	}
	cmd := exec.Command("sudo", "tee", priv.SudoLocal)
	cmd.Stdin = strings.NewReader(content)
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return err
	}
	fmt.Println("done: sudo now accepts Touch ID. Remove", priv.SudoLocal, "to undo.")
	return nil
}

func indent(s string) string {
	return "    " + strings.ReplaceAll(strings.TrimRight(s, "\n"), "\n", "\n    ") + "\n"
}

func history() error {
	f, err := os.Open(act.JournalPath())
	if os.IsNotExist(err) {
		fmt.Println("nothing yet.")
		return nil
	}
	if err != nil {
		return err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<24)
	for sc.Scan() {
		var e act.Entry
		if json.Unmarshal(sc.Bytes(), &e) != nil {
			continue
		}
		status := "ok"
		if e.Error != "" {
			status = "failed: " + e.Error
		}
		what := strings.Join(e.Argv, " ")
		if len(e.Moved) > 0 {
			what = fmt.Sprintf("trashed %d path(s), e.g. %s -> %s", len(e.Moved), e.Moved[0].From, e.Moved[0].To)
		}
		fmt.Printf("%s  %-6s %s  %s  [%s]\n", e.Time.Format("2006-01-02 15:04"), e.Op, e.Binary, what, status)
	}
	return sc.Err()
}
