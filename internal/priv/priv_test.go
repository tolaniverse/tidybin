package priv

import (
	"reflect"
	"strings"
	"testing"
)

func TestHasActiveTID(t *testing.T) {
	cases := map[string]bool{
		"auth       sufficient     pam_tid.so":                             true,
		"#auth       sufficient     pam_tid.so":                            false,
		"# sudo_local\n#auth sufficient pam_tid.so\n":                      false,
		"auth optional /opt/x/pam_reattach.so\nauth sufficient pam_tid.so": true,
		"auth       sufficient     pam_smartcard.so":                       false,
	}
	for in, want := range cases {
		if got := HasActiveTID(in); got != want {
			t.Errorf("HasActiveTID(%q) = %v", in, got)
		}
	}
}

func TestSudoLocalWith(t *testing.T) {
	template := "# sudo_local: local config file which survives system update and is included for sudo\n" +
		"# uncomment following line to enable Touch ID for sudo\n#auth       sufficient     pam_tid.so\n"
	got := SudoLocalWith(template, "")
	if !HasActiveTID(got) {
		t.Fatalf("Touch ID not enabled:\n%s", got)
	}
	if strings.Count(got, "pam_tid.so") != 1 {
		t.Errorf("pam_tid must appear once:\n%s", got)
	}

	// Keeps unrelated rules; reattach goes first; idempotent.
	existing := "auth sufficient pam_watchid.so\n"
	once := SudoLocalWith(existing, "/opt/homebrew/lib/pam/pam_reattach.so")
	twice := SudoLocalWith(once, "/opt/homebrew/lib/pam/pam_reattach.so")
	if once != twice {
		t.Errorf("not idempotent:\n%s\n---\n%s", once, twice)
	}
	if !strings.Contains(once, "pam_watchid.so") {
		t.Error("dropped an existing rule")
	}
	if strings.Index(once, "pam_reattach.so") > strings.Index(once, "pam_tid.so") {
		t.Error("pam_reattach must come before pam_tid")
	}
}

func TestArgv(t *testing.T) {
	if got := Argv(false, "brew", "upgrade", "x"); !reflect.DeepEqual(got, []string{"brew", "upgrade", "x"}) {
		t.Errorf("unprivileged: %v", got)
	}
	// -n: never prompt behind the TUI; rely on the earlier `sudo -v`.
	if got := Argv(true, "apt-get", "remove", "-y", "x"); !reflect.DeepEqual(got, []string{"sudo", "-n", "--", "apt-get", "remove", "-y", "x"}) {
		t.Errorf("privileged: %v", got)
	}
}
