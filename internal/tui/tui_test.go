package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/tolaniverse/tidybin/internal/act"
	"github.com/tolaniverse/tidybin/internal/configs"
	"github.com/tolaniverse/tidybin/internal/plan"
	"github.com/tolaniverse/tidybin/internal/resolve"
	"github.com/tolaniverse/tidybin/internal/scan"
	"github.com/tolaniverse/tidybin/internal/spin"
)

func key(s string) tea.KeyPressMsg {
	switch s {
	case "enter":
		return tea.KeyPressMsg{Code: tea.KeyEnter}
	case "esc":
		return tea.KeyPressMsg{Code: tea.KeyEscape}
	case "space":
		return tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
	}
	r := []rune(s)[0]
	return tea.KeyPressMsg{Code: r, Text: s}
}

func send(t *testing.T, m Model, msgs ...tea.Msg) (Model, tea.Cmd) {
	t.Helper()
	var c tea.Cmd
	for _, msg := range msgs {
		var tm tea.Model
		tm, c = m.Update(msg)
		m = tm.(Model)
	}
	return m, c
}

func fixture(dry bool, l plan.Loc) Model {
	m := New([]string{"/opt/bin"}, dry)
	m.method = "touch id"
	m, _ = func() (Model, tea.Cmd) {
		tm, c := m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
		return tm.(Model), c
	}()
	tm, _ := m.Update(scanDoneMsg{items: []act.Item{
		{Entry: scan.Entry{Name: "tool", Path: "/opt/bin/tool", Dir: "/opt/bin", Target: "/opt/bin/tool", Loc: l},
			Owner: resolve.Owner{Source: plan.Manual}},
	}})
	return tm.(Model)
}

func toConfirm(t *testing.T, m Model) Model {
	t.Helper()
	m, _ = send(t, m, key("enter"))
	if m.screen != scrDetail {
		t.Fatalf("enter should open details, screen=%v", m.screen)
	}
	m, _ = send(t, m, configsMsg{path: "/opt/bin/tool", found: []configs.Found{{Path: "/h/.tool", Scope: plan.Home}}})
	m, _ = send(t, m, key("space"), key("t"))
	if m.screen != scrConfirm {
		t.Fatalf("t should confirm, screen=%v", m.screen)
	}
	return m
}

func TestDryRunNeverAuthenticatesOrRuns(t *testing.T) {
	m := toConfirm(t, fixture(true, plan.Privileged))
	if len(m.cmds) != 2 {
		t.Fatalf("want trash-bin + trash-cfg, got %+v", m.cmds)
	}
	m, c := send(t, m, key("enter"))
	if m.screen != scrResult || c != nil || len(m.results) != 0 {
		t.Fatalf("dry run must stop at the result screen with no command: screen=%v cmd=%v", m.screen, c)
	}
	if !strings.Contains(m.View().Content, "would run") {
		t.Error("dry run result should list what would run")
	}
}

func TestPrivilegedRealRunAuthenticatesFirst(t *testing.T) {
	m := toConfirm(t, fixture(false, plan.Privileged))
	if !strings.Contains(m.View().Content, "touch id") {
		t.Error("confirm screen should say Touch ID will be asked")
	}
	m, c := send(t, m, key("enter"))
	if m.screen != scrAuth || c == nil {
		t.Fatalf("privileged run must authenticate first, screen=%v", m.screen)
	}
	// A failed or cancelled authentication changes nothing.
	m, _ = send(t, m, authDoneMsg{err: errTest})
	if m.screen != scrResult || len(m.results) != 0 {
		t.Fatal("failed auth must not run anything")
	}
}

func TestUserRunSkipsAuthAndSpins(t *testing.T) {
	m := toConfirm(t, fixture(false, plan.UserLoc))
	m, c := send(t, m, key("enter"))
	if m.screen != scrRunning || c == nil {
		t.Fatalf("user-space run should start right away, screen=%v", m.screen)
	}
	if !m.spin.Running() {
		t.Fatal("spinner should run while tidying")
	}
	before := m.spin.View()
	m, _ = send(t, m, spin.TickMsg{ID: m.spin.ID()})
	if m.spin.View() == before {
		t.Error("spinner tick should advance the braille frame")
	}
	if !strings.Contains(m.View().Content, "tidying") {
		t.Error("running screen should say tidying")
	}
}

func TestScanSpinnerAnimatesFromInit(t *testing.T) {
	m := New([]string{"/nonexistent"}, false)
	if m.Init() == nil {
		t.Fatal("Init must start work")
	}
	m, _ = send(t, m, tea.WindowSizeMsg{Width: 80, Height: 20})
	first := m.spin.View()
	m, c := send(t, m, spin.TickMsg{ID: m.spin.ID()})
	if m.spin.View() == first || c == nil {
		t.Fatal("the scanning spinner must animate from the very first frame")
	}
}

func TestSIPBinaryIsRefused(t *testing.T) {
	m := toConfirm(t, fixture(false, plan.Protected))
	m, c := send(t, m, key("enter"))
	if m.screen != scrConfirm || c != nil {
		t.Fatal("a refused plan must not run")
	}
}

type testErr struct{}

func (testErr) Error() string { return "cancelled" }

var errTest = testErr{}
