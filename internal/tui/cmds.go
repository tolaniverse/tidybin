package tui

import (
	"context"
	"sync"

	tea "charm.land/bubbletea/v2"

	"github.com/tolaniverse/tidybin/internal/act"
	"github.com/tolaniverse/tidybin/internal/configs"
	"github.com/tolaniverse/tidybin/internal/priv"
	"github.com/tolaniverse/tidybin/internal/resolve"
	"github.com/tolaniverse/tidybin/internal/scan"
)

type scanDoneMsg struct {
	items []act.Item
	errs  []error
}

type configsMsg struct {
	path  string
	found []configs.Found
}

type authDoneMsg struct{ err error }

type stepDoneMsg struct{ res act.Result }

// Scan lists every directory in parallel, then resolves owners in parallel.
func Scan(dirs []string) []act.Item {
	items, _ := scanAll(dirs)
	return items
}

func scanAll(dirs []string) ([]act.Item, []error) {
	per := make([][]scan.Entry, len(dirs))
	errs := make([]error, len(dirs))
	var wg sync.WaitGroup
	for i, d := range dirs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			per[i], errs[i] = scan.Dir(d)
		}()
	}
	wg.Wait()

	var entries []scan.Entry
	for _, es := range per {
		entries = append(entries, es...)
	}
	owners := resolve.All(context.Background(), resolve.Chain(), entries)
	items := make([]act.Item, len(entries))
	for i := range entries {
		items[i] = act.Item{Entry: entries[i], Owner: owners[i]}
	}
	var real []error
	for _, e := range errs {
		if e != nil {
			real = append(real, e)
		}
	}
	return items, real
}

func scanCmd(dirs []string) tea.Cmd {
	return func() tea.Msg {
		items, errs := scanAll(dirs)
		return scanDoneMsg{items, errs}
	}
}

func configsCmd(it act.Item) tea.Cmd {
	return func() tea.Msg {
		keys := configs.Keys(it.Entry.Name, it.Owner.Pkg)
		return configsMsg{path: it.Entry.Path, found: configs.Find(configs.DefaultEnv(), keys)}
	}
}

// authCmd hands the terminal to sudo, which asks for Touch ID, a fingerprint
// or a password, whichever PAM is configured for.
func authCmd() tea.Cmd {
	return tea.ExecProcess(priv.AuthCmd(), func(err error) tea.Msg { return authDoneMsg{err} })
}

func runCmd(c act.Command) tea.Cmd {
	return func() tea.Msg { return stepDoneMsg{act.Run(context.Background(), c)} }
}
