package tui

import (
	"fmt"
	"os"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/tolaniverse/tidybin/internal/act"
	"github.com/tolaniverse/tidybin/internal/plan"
)

var (
	accent  = lipgloss.Color("#7AA2F7")
	green   = lipgloss.Color("#9ECE6A")
	red     = lipgloss.Color("#F7768E")
	yellow  = lipgloss.Color("#E0AF68")
	dim     = lipgloss.Color("#737AA2")
	sTitle  = lipgloss.NewStyle().Bold(true).Foreground(accent)
	sDim    = lipgloss.NewStyle().Foreground(dim)
	sTab    = lipgloss.NewStyle().Padding(0, 1).Foreground(dim)
	sTabOn  = lipgloss.NewStyle().Padding(0, 1).Bold(true).Foreground(lipgloss.Color("#1A1B26")).Background(accent)
	sSel    = lipgloss.NewStyle().Bold(true).Foreground(accent)
	sOK     = lipgloss.NewStyle().Foreground(green)
	sErr    = lipgloss.NewStyle().Foreground(red)
	sWarn   = lipgloss.NewStyle().Foreground(yellow)
	sDryOn  = lipgloss.NewStyle().Padding(0, 1).Bold(true).Foreground(lipgloss.Color("#1A1B26")).Background(yellow)
	sRealOn = lipgloss.NewStyle().Padding(0, 1).Bold(true).Foreground(lipgloss.Color("#1A1B26")).Background(green)
	sSpin   = lipgloss.NewStyle().Foreground(accent)
)

func homeDir() string { h, _ := os.UserHomeDir(); return h }

func (m Model) View() tea.View {
	var body string
	if m.width == 0 {
		body = "starting tidybin…"
	} else {
		switch m.screen {
		case scrScanning:
			body = m.center(sSpin.Render(m.spin.View()) + "  scanning " + strings.Join(m.dirs, ", "))
		case scrList:
			body = m.viewList()
		case scrDetail:
			body = m.viewDetail()
		case scrConfirm:
			body = m.viewConfirm()
		case scrAuth:
			body = m.center("waiting for " + m.method + "…")
		case scrRunning:
			body = m.viewRunning()
		case scrResult:
			body = m.viewResult()
		}
	}
	v := tea.NewView(body)
	v.AltScreen = true
	v.WindowTitle = "tidybin"
	return v
}

func (m Model) center(s string) string {
	return lipgloss.NewStyle().Width(m.width).Height(m.height).Align(lipgloss.Center, lipgloss.Center).Render(s)
}

func (m Model) header() string {
	mode := sRealOn.Render("REAL")
	if m.mode == plan.Dry {
		mode = sDryOn.Render("DRY RUN")
	}
	left := sTitle.Render("tidybin") + "  " + mode
	right := sDim.Render("sudo via " + m.method)
	gap := max(1, m.width-lipgloss.Width(left)-lipgloss.Width(right))
	return left + strings.Repeat(" ", gap) + right
}

func (m Model) footer(keys string) string {
	return sDim.Render(truncate(keys, m.width))
}

func truncate(s string, w int) string {
	r := []rune(s)
	if w <= 1 || len(r) <= w {
		return s
	}
	return string(r[:w-1]) + "…"
}

// squeeze shortens home to ~ and cuts the middle, keeping both the start of
// the line and the file name at its end.
func squeeze(s string, w int) string {
	if h := homeDir(); h != "" {
		s = strings.ReplaceAll(s, h+"/", "~/")
	}
	r := []rune(s)
	if w <= 3 || len(r) <= w {
		return s
	}
	head := (w - 1) / 3
	tail := w - 1 - head
	return string(r[:head]) + "…" + string(r[len(r)-tail:])
}

func pad(s string, w int) string {
	s = truncate(s, w)
	return s + strings.Repeat(" ", max(0, w-lipgloss.Width(s)))
}

func human(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1fG", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.1fM", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.0fK", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%dB", n)
}

func locLabel(l plan.Loc) string {
	switch l {
	case plan.Protected:
		return "sip"
	case plan.Privileged:
		return "root"
	}
	return "user"
}

func (m Model) viewList() string {
	var b strings.Builder
	b.WriteString(m.header() + "\n")

	var tabs []string
	share := max(8, m.width/max(1, len(m.dirs))-3)
	for i, d := range m.dirs {
		n := 0
		for _, it := range m.items {
			if it.Entry.Dir == d {
				n++
			}
		}
		count := fmt.Sprintf(" %d", n)
		label := squeeze(d, share-len(count)) + count
		if i == m.tab {
			tabs = append(tabs, sTabOn.Render(label))
		} else {
			tabs = append(tabs, sTab.Render(label))
		}
	}
	b.WriteString(truncate(lipgloss.JoinHorizontal(lipgloss.Top, tabs...), m.width*4) + "\n")

	f := ""
	if m.filtering || m.filter != "" {
		f = "/" + m.filter
		if m.filtering {
			f += "▏"
		}
	}
	b.WriteString(sDim.Render(f) + "\n")

	wSrc, wVer, wLoc, wSize := 8, 14, 5, 7
	wName := max(10, (m.width-wSrc-wVer-wLoc-wSize-8)/2)
	wPkg := max(6, m.width-wName-wSrc-wVer-wLoc-wSize-8)
	b.WriteString(sDim.Render("  "+pad("NAME", wName)+" "+pad("SOURCE", wSrc)+" "+pad("PACKAGE", wPkg)+" "+pad("VERSION", wVer)+" "+pad("LOC", wLoc)+" "+pad("SIZE", wSize)) + "\n")

	vis := m.visible()
	h := m.listHeight()
	for row := 0; row < h; row++ {
		i := m.offset + row
		if i >= len(vis) {
			b.WriteString("\n")
			continue
		}
		it := m.items[vis[i]]
		name := it.Entry.Name
		if it.Entry.Broken() {
			name += " (broken link)"
		}
		size := human(it.Entry.Size)
		if it.Entry.Broken() {
			size = "-"
		}
		line := pad(name, wName) + " " + pad(it.SourceLabel(), wSrc) + " " + pad(it.Owner.Pkg, wPkg) + " " +
			pad(it.Owner.Version, wVer) + " " + pad(locLabel(it.Entry.Loc), wLoc) + " " + pad(size, wSize)
		if i == m.cursor {
			b.WriteString(sSel.Render("› "+line) + "\n")
		} else if it.Entry.Loc == plan.Protected {
			b.WriteString(sDim.Render("  "+line) + "\n")
		} else {
			b.WriteString("  " + line + "\n")
		}
	}
	b.WriteString(m.footer("↑↓ move · ←→ dir · / filter · enter details · u update · n dry-run · r rescan · q quit"))
	return b.String()
}

func (m Model) viewDetail() string {
	it := m.items[m.cur]
	var b strings.Builder
	b.WriteString(m.header() + "\n\n")
	b.WriteString(sTitle.Render(it.Entry.Name) + "\n")
	row := func(k, v string) { b.WriteString(sDim.Render(pad(k, 10)) + squeeze(v, m.width-11) + "\n") }
	row("path", it.Entry.Path)
	if it.Entry.Link {
		t := it.Entry.Target
		if t == "" {
			t = sErr.Render("broken link")
		}
		row("target", t)
	}
	row("source", it.SourceLabel())
	if it.Owner.Pkg != "" {
		row("package", it.Owner.Pkg)
	}
	if it.Owner.Version != "" {
		row("version", it.Owner.Version)
	}
	switch it.Entry.Loc {
	case plan.Protected:
		row("location", sWarn.Render("protected by macOS SIP: read only"))
	case plan.Privileged:
		row("location", "root-owned: changes ask for "+m.method)
	default:
		row("location", "user-writable")
	}

	b.WriteString("\n" + sTitle.Render("leftovers") + sDim.Render("  (space to select, a for all)") + "\n")
	switch {
	case m.cfgLoading:
		b.WriteString(sSpin.Render(m.spin.View()) + " looking for config, cache and data…\n")
	case len(it.Configs) == 0:
		b.WriteString(sDim.Render("none found") + "\n")
	default:
		room := max(1, m.height-16)
		start := max(0, min(m.cfgCursor-room/2, len(it.Configs)-room))
		for i := start; i < len(it.Configs) && i < start+room; i++ {
			c := it.Configs[i]
			box := "[ ]"
			if c.Selected {
				box = sOK.Render("[x]")
			}
			if c.Scope == plan.Outside {
				box = sDim.Render(" - ")
			}
			line := fmt.Sprintf("%s %-7s %7s  %s", box, c.Kind, human(c.Size), shortPath(c.Path))
			if c.Scope == plan.Outside {
				line += sDim.Render("  (system; listed only)")
			}
			cur := "  "
			if i == m.cfgCursor {
				cur = sSel.Render("› ")
			}
			b.WriteString(cur + truncate(line, m.width-2) + "\n")
		}
	}
	b.WriteString("\n" + m.footer("t tidy · u update · n dry-run · esc back"))
	return b.String()
}

func (m Model) viewConfirm() string {
	it := m.items[m.cur]
	var b strings.Builder
	b.WriteString(m.header() + "\n\n")
	verb := "Tidy"
	if m.op == plan.Update {
		verb = "Update"
	}
	b.WriteString(sTitle.Render(verb+" "+it.Entry.Name) + "\n\n")
	if m.note != "" {
		b.WriteString(sErr.Render(m.note) + "\n")
	}
	for i, c := range m.cmds {
		mark := sDim.Render(fmt.Sprintf("%2d.", i+1))
		desc := squeeze(c.Desc, m.width-14)
		switch c.Step.Kind {
		case plan.Refuse, plan.Unsupported:
			desc = sWarn.Render(desc)
		}
		tag := ""
		if c.Priv {
			tag = sWarn.Render("  [sudo]")
		}
		b.WriteString(mark + " " + desc + tag + "\n")
	}
	b.WriteString("\n")
	switch {
	case !plan.Executable(m.steps) || m.note != "":
		b.WriteString(m.footer("esc back"))
	case m.mode == plan.Dry:
		b.WriteString(sWarn.Render("dry run: enter shows what would happen; nothing changes") + "\n" + m.footer("enter run · n real mode · esc back"))
	default:
		auth := ""
		if plan.NeedsSudo(m.mode, m.steps) {
			auth = sWarn.Render("needs admin rights: you'll be asked for "+m.method) + "\n"
		}
		b.WriteString(auth + "files go to the trash, not oblivion; see " + shortPath(act.JournalPath()) + "\n" +
			m.footer("enter run · n dry-run · esc back"))
	}
	return b.String()
}

func (m Model) viewRunning() string {
	it := m.items[m.cur]
	msg := sSpin.Render(m.spin.View()) + "  " + m.verb() + " " + sTitle.Render(it.Entry.Name)
	return m.center(msg + "\n\n" + sDim.Render(squeeze(m.progress(), m.width-4)))
}

func (m Model) viewResult() string {
	it := m.items[m.cur]
	var b strings.Builder
	b.WriteString(m.header() + "\n\n")
	if m.note != "" {
		b.WriteString(sWarn.Render(m.note) + "\n\n")
	}
	if m.mode == plan.Dry {
		b.WriteString(sTitle.Render("would run") + "\n")
		for _, c := range m.cmds {
			b.WriteString(sDim.Render("  · ") + squeeze(c.Desc, m.width-4) + "\n")
		}
	}
	failed := false
	for _, r := range m.results {
		if r.Err != nil {
			failed = true
			b.WriteString(sErr.Render("✗ ") + squeeze(r.Cmd.Desc, m.width-2) + "\n")
			out := strings.TrimSpace(r.Output)
			if out == "" {
				out = r.Err.Error()
			}
			lines := strings.Split(out, "\n")
			for _, l := range lines[max(0, len(lines)-8):] {
				b.WriteString(sDim.Render("    "+truncate(l, m.width-4)) + "\n")
			}
		} else {
			b.WriteString(sOK.Render("✓ ") + squeeze(r.Cmd.Desc, m.width-2) + "\n")
		}
	}
	if len(m.results) > 0 {
		b.WriteString("\n")
		switch {
		case failed:
			b.WriteString(sErr.Render("stopped at the first failure") + "\n")
		case m.op == plan.Update:
			b.WriteString(sOK.Render(it.Entry.Name+" updated") + "\n")
		default:
			b.WriteString(sOK.Render(it.Entry.Name+" tidied") + "\n")
		}
	}
	b.WriteString("\n" + m.footer("enter continue · q quit"))
	return b.String()
}
