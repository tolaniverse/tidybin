// Package priv gets and uses root rights through sudo.
//
// tidybin never stores or sees a password. It runs `sudo -v` with the
// terminal handed over (tea.ExecProcess), so sudo's own PAM stack prompts:
// Touch ID on a Mac with pam_tid enabled, a fingerprint on Linux with fprintd,
// or a password. Privileged steps then run as `sudo -n`, which reuses that
// authentication and fails instead of prompting behind the TUI.
package priv

import (
	"os"
	"os/exec"
	"runtime"
	"strings"
)

// Prompt is shown by sudo when it falls back to a password.
const Prompt = "tidybin needs admin rights. Password for %u: "

// AuthCmd authenticates (or refreshes) sudo for the next privileged steps.
// It says what is about to happen first: a Touch ID dialog has no terminal
// output of its own.
func AuthCmd() *exec.Cmd {
	hint := "tidybin: authenticate to continue (" + Method() + ")"
	return exec.Command("/bin/sh", "-c", `printf '\n  %s\n\n' "$1"; exec sudo -v -p "$2"`, "sh", hint, Prompt)
}

// Argv prefixes argv with non-interactive sudo when priv is set.
func Argv(priv bool, argv ...string) []string {
	if !priv {
		return argv
	}
	return append([]string{"sudo", "-n", "--"}, argv...)
}

// Method describes how sudo will ask: "touch id" or "password".
func Method() string {
	if runtime.GOOS == "darwin" && TouchIDEnabled() {
		return "touch id"
	}
	return "password"
}

// PAM files sudo reads on macOS. sudo_local survives OS updates (Sonoma+).
const (
	SudoLocal         = "/etc/pam.d/sudo_local"
	SudoLocalTemplate = "/etc/pam.d/sudo_local.template"
	sudoPAM           = "/etc/pam.d/sudo"
)

// TouchIDEnabled reports whether sudo accepts Touch ID.
func TouchIDEnabled() bool {
	for _, f := range []string{SudoLocal, sudoPAM} {
		if b, err := os.ReadFile(f); err == nil && HasActiveTID(string(b)) {
			return true
		}
	}
	return false
}

// HasActiveTID reports an uncommented pam_tid.so auth line.
func HasActiveTID(pam string) bool {
	for _, l := range strings.Split(pam, "\n") {
		f := strings.Fields(l)
		if len(f) >= 3 && f[0] == "auth" && strings.HasSuffix(f[2], "pam_tid.so") {
			return true
		}
	}
	return false
}

// ReattachModules are where Homebrew puts pam_reattach, which tmux and screen
// sessions need for Touch ID.
var ReattachModules = []string{
	"/opt/homebrew/lib/pam/pam_reattach.so",
	"/usr/local/lib/pam/pam_reattach.so",
}

// SudoLocalWith returns the sudo_local content that enables Touch ID,
// keeping every line of existing that isn't a pam_tid or pam_reattach line.
// reattach is the pam_reattach module path, or "".
func SudoLocalWith(existing, reattach string) string {
	var b strings.Builder
	b.WriteString("# sudo_local: local config file which survives system update and is included for sudo\n")
	b.WriteString("# Touch ID for sudo, enabled by `tidybin setup-touchid`.\n")
	if reattach != "" {
		b.WriteString("auth       optional       " + reattach + "\n")
	}
	b.WriteString("auth       sufficient     pam_tid.so\n")
	for _, l := range strings.Split(existing, "\n") {
		t := strings.TrimSpace(l)
		if t == "" || strings.HasPrefix(t, "#") || strings.Contains(t, "pam_tid.so") || strings.Contains(t, "pam_reattach.so") {
			continue
		}
		b.WriteString(l + "\n")
	}
	return b.String()
}
