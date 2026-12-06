// Package tui is tidybin's Bubble Tea interface.
package tui

import (
	"fmt"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/tolaniverse/tidybin/internal/act"
	"github.com/tolaniverse/tidybin/internal/plan"
	"github.com/tolaniverse/tidybin/internal/priv"
	"github.com/tolaniverse/tidybin/internal/spin"
)

type screen int

const (
	scrScanning screen = iota
	scrList
	scrDetail
	scrConfirm
	scrAuth
	scrRunning
	scrResult
)

// Model is the whole application state.
type Model struct {
	width, height int

	screen screen
	dirs   []string
	tab    int
	items  []act.Item
	errs   []error

	cursor, offset int
	filter         string
	filtering      bool

	mode   plan.Mode
	method string

	// detail
	cur        int // index into items
	cfgCursor  int
	cfgLoading bool

	// confirm / run / result
	op      plan.Op
	steps   []plan.Step
	cmds    []act.Command
	queue   []act.Command
	results []act.Result
	note    string

	spin spin.Model
}

// New builds the model; dryRun starts in dry-run mode.
func New(dirs []string, dryRun bool) Model {
	m := Model{dirs: dirs, mode: plan.Real, method: priv.Method(), screen: scrScanning}
	if dryRun {
		m.mode = plan.Dry
	}
	m.spin, _ = spin.Start() // Init can't keep state: it has a value receiver
	return m
}

func (m Model) Init() tea.Cmd {
	return tea.Batch(m.spin.Tick(), scanCmd(m.dirs))
}

// visible is the filtered list of item indexes for the current tab.
func (m Model) visible() []int {
	var out []int
	if len(m.dirs) == 0 {
		return out
	}
	dir := m.dirs[m.tab]
	f := strings.ToLower(m.filter)
	for i, it := range m.items {
		if it.Entry.Dir != dir {
			continue
		}
		if f != "" && !strings.Contains(strings.ToLower(it.Entry.Name+" "+it.Owner.Pkg+" "+it.SourceLabel()), f) {
			continue
		}
		out = append(out, i)
	}
	return out
}

func (m Model) listHeight() int { return max(1, m.height-7) }

func (m *Model) clamp() {
	n := len(m.visible())
	m.cursor = max(0, min(m.cursor, n-1))
	h := m.listHeight()
	if m.cursor < m.offset {
		m.offset = m.cursor
	}
	if m.cursor >= m.offset+h {
		m.offset = m.cursor - h + 1
	}
	m.offset = max(0, min(m.offset, max(0, n-h)))
}

func (m Model) startSpin() (Model, tea.Cmd) {
	var c tea.Cmd
	m.spin, c = spin.Start()
	return m, c
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.clamp()
		return m, nil

	case spin.TickMsg:
		var c tea.Cmd
		m.spin, c = m.spin.Update(msg)
		return m, c

	case scanDoneMsg:
		m.items, m.errs = msg.items, msg.errs
		m.spin = m.spin.Stop()
		m.screen = scrList
		m.clamp()
		return m, nil

	case configsMsg:
		m.cfgLoading = false
		m.spin = m.spin.Stop()
		if m.cur < len(m.items) && m.items[m.cur].Entry.Path == msg.path {
			m.items[m.cur].Configs = msg.found
		}
		return m, nil

	case authDoneMsg:
		if msg.err != nil {
			m.screen = scrResult
			m.note = "authentication failed or was cancelled; nothing was changed"
			return m, nil
		}
		return m.runNext()

	case stepDoneMsg:
		m.results = append(m.results, msg.res)
		_ = act.Record(m.op.String(), m.items[m.cur].Entry.Path, msg.res)
		if msg.res.Err != nil {
			m.queue = nil
		}
		return m.runNext()

	case tea.KeyPressMsg:
		if msg.String() == "ctrl+c" {
			return m, tea.Quit
		}
		switch m.screen {
		case scrList:
			return m.keyList(msg)
		case scrDetail:
			return m.keyDetail(msg)
		case scrConfirm:
			return m.keyConfirm(msg)
		case scrResult:
			return m.keyResult(msg)
		}
	}
	return m, nil
}

func (m Model) keyList(k tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if m.filtering {
		switch k.String() {
		case "enter", "esc":
			m.filtering = false
		case "backspace":
			if r := []rune(m.filter); len(r) > 0 {
				m.filter = string(r[:len(r)-1])
			}
		default:
			if k.Text != "" {
				m.filter += k.Text
			}
		}
		m.cursor = 0
		m.clamp()
		return m, nil
	}

	vis := m.visible()
	switch k.String() {
	case "q":
		return m, tea.Quit
	case "j", "down":
		m.cursor++
	case "k", "up":
		m.cursor--
	case "g", "home":
		m.cursor = 0
	case "G", "end":
		m.cursor = len(vis) - 1
	case "pgdown", "ctrl+d":
		m.cursor += m.listHeight() / 2
	case "pgup", "ctrl+u":
		m.cursor -= m.listHeight() / 2
	case "tab", "l", "right":
		m.tab = (m.tab + 1) % len(m.dirs)
		m.cursor, m.offset = 0, 0
	case "shift+tab", "h", "left":
		m.tab = (m.tab + len(m.dirs) - 1) % len(m.dirs)
		m.cursor, m.offset = 0, 0
	case "/":
		m.filtering = true
	case "esc":
		m.filter = ""
	case "n":
		m.mode = 1 - m.mode
	case "r":
		m.screen = scrScanning
		mm, c := m.startSpin()
		return mm, tea.Batch(c, scanCmd(m.dirs))
	case "enter", "t", "u":
		if len(vis) == 0 {
			return m, nil
		}
		m.cur = vis[m.cursor]
		m.cfgCursor = 0
		if k.String() == "u" {
			return m.confirm(plan.Update)
		}
		m.screen = scrDetail
		if m.items[m.cur].Configs == nil {
			m.cfgLoading = true
			mm, c := m.startSpin()
			return mm, tea.Batch(c, configsCmd(mm.items[mm.cur]))
		}
	}
	m.clamp()
	return m, nil
}

func (m Model) keyDetail(k tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	cfgs := m.items[m.cur].Configs
	switch k.String() {
	case "esc", "q", "backspace":
		m.screen = scrList
	case "j", "down":
		m.cfgCursor = min(m.cfgCursor+1, max(0, len(cfgs)-1))
	case "k", "up":
		m.cfgCursor = max(m.cfgCursor-1, 0)
	case "space", "x":
		if len(cfgs) > 0 && cfgs[m.cfgCursor].Scope == plan.Home {
			cfgs[m.cfgCursor].Selected = !cfgs[m.cfgCursor].Selected
		}
	case "a":
		all := true
		for _, c := range cfgs {
			if c.Scope == plan.Home && !c.Selected {
				all = false
			}
		}
		for i := range cfgs {
			if cfgs[i].Scope == plan.Home {
				cfgs[i].Selected = !all
			}
		}
	case "n":
		m.mode = 1 - m.mode
	case "t":
		if !m.cfgLoading {
			return m.confirm(plan.Tidy)
		}
	case "u":
		return m.confirm(plan.Update)
	}
	return m, nil
}

func (m Model) confirm(op plan.Op) (tea.Model, tea.Cmd) {
	m.op = op
	m.steps = m.items[m.cur].Plan(op)
	cmds, err := act.Build(m.items[m.cur], op, m.steps, act.PkgFiles)
	m.cmds, m.note = cmds, ""
	if err != nil {
		m.note = err.Error()
	}
	m.screen = scrConfirm
	return m, nil
}

func (m Model) keyConfirm(k tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch k.String() {
	case "esc", "q", "backspace":
		m.screen = scrDetail
		if m.op == plan.Update && m.items[m.cur].Configs == nil {
			m.screen = scrList
		}
	case "n":
		m.mode = 1 - m.mode
	case "enter", "y":
		if !plan.Executable(m.steps) || m.note != "" {
			return m, nil
		}
		m.results = nil
		m.queue = act.Effects(m.mode, m.cmds)
		if m.mode == plan.Dry {
			m.screen = scrResult
			m.note = "dry run: nothing was changed"
			return m, nil
		}
		if plan.NeedsSudo(m.mode, m.steps) {
			m.screen = scrAuth
			return m, authCmd()
		}
		return m.runNext()
	}
	return m, nil
}

// runNext starts the next queued command, or finishes.
func (m Model) runNext() (tea.Model, tea.Cmd) {
	if len(m.queue) == 0 {
		m.spin = m.spin.Stop()
		m.screen = scrResult
		m.note = ""
		return m, nil
	}
	c := m.queue[0]
	m.queue = m.queue[1:]
	var sc tea.Cmd
	if m.screen != scrRunning {
		m.screen = scrRunning
		m, sc = m.startSpin()
	}
	return m, tea.Batch(sc, runCmd(c))
}

func (m Model) keyResult(k tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch k.String() {
	case "q":
		return m, tea.Quit
	case "enter", "esc", "space":
		if m.mode == plan.Dry || len(m.results) == 0 {
			m.screen = scrDetail
			if m.op == plan.Update && m.items[m.cur].Configs == nil {
				m.screen = scrList
			}
			return m, nil
		}
		m.screen = scrScanning
		mm, c := m.startSpin()
		return mm, tea.Batch(c, scanCmd(m.dirs))
	}
	return m, nil
}

func (m Model) verb() string {
	if m.op == plan.Update {
		return "updating"
	}
	return "tidying"
}

func (m Model) progress() string {
	total := len(m.cmds)
	done := len(m.results)
	if done >= total {
		return ""
	}
	return fmt.Sprintf("%d/%d  %s", done+1, total, m.cmds[done].Desc)
}

func shortPath(p string) string {
	if home, err := filepath.Abs(homeDir()); err == nil && strings.HasPrefix(p, home+"/") {
		return "~" + strings.TrimPrefix(p, home)
	}
	return p
}
