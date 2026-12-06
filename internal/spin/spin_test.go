package spin

import "testing"

func TestStaleTicksIgnored(t *testing.T) {
	a, _ := Start()
	b, _ := Start()
	before := b.View()
	b, cmd := b.Update(TickMsg{ID: a.ID()})
	if b.View() != before || cmd != nil {
		t.Fatal("a tick from another spinner must not advance this one")
	}
	b = b.Stop()
	if _, cmd := b.Update(TickMsg{ID: b.ID()}); cmd != nil {
		t.Fatal("a stopped spinner must not keep ticking")
	}
}

func TestFramesAreBraille(t *testing.T) {
	for _, f := range Frames {
		r := []rune(f)
		if len(r) != 1 || r[0] < 0x2800 || r[0] > 0x28FF {
			t.Errorf("%q is not a single braille pattern", f)
		}
	}
}
