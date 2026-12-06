package act

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/tolaniverse/tidybin/internal/priv"
)

// Moved is one file moved to the trash, so it can be put back.
type Moved struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// Result is what running one Command did.
type Result struct {
	Cmd    Command
	Output string
	Err    error
	Moved  []Moved
}

// Run executes one command. Privileged commands rely on a prior `sudo -v`.
func Run(ctx context.Context, c Command) Result {
	r := Result{Cmd: c}
	switch {
	case len(c.Argv) > 0:
		cmd := exec.CommandContext(ctx, c.Argv[0], c.Argv[1:]...)
		cmd.Env = append(os.Environ(), c.Env...)
		out, err := cmd.CombinedOutput()
		r.Output, r.Err = string(out), err
	case len(c.Trash) > 0:
		r.Moved, r.Err = trash(ctx, c.Trash, c.Priv)
		if r.Err == nil {
			prune(ctx, c.Prune, c.Priv)
		}
	}
	return r
}

// TrashDir is the user's trash ("files" dir on freedesktop systems).
func TrashDir() string {
	home, _ := os.UserHomeDir()
	if runtime.GOOS == "darwin" {
		return filepath.Join(home, ".Trash")
	}
	data := os.Getenv("XDG_DATA_HOME")
	if data == "" {
		data = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(data, "Trash", "files")
}

// trashName picks a free name in the trash for p: its base name, then the
// base name tagged with where it came from (".config/zed" becomes
// "zed (.config)"), then numbered.
func trashName(dir, p string) string {
	base := filepath.Base(p)
	dst := filepath.Join(dir, base)
	if !exists(dst) {
		return dst
	}
	tagged := fmt.Sprintf("%s (%s)", base, filepath.Base(filepath.Dir(p)))
	dst = filepath.Join(dir, tagged)
	for i := 2; exists(dst); i++ {
		dst = filepath.Join(dir, fmt.Sprintf("%s %d", tagged, i))
	}
	return dst
}

func exists(p string) bool { _, err := os.Lstat(p); return err == nil }

const moveScript = `for a; do mv -f -- "${a%%` + "\x1f" + `*}" "${a#*` + "\x1f" + `}" || exit 1; done`

func trash(ctx context.Context, paths []string, privileged bool) ([]Moved, error) {
	dir := TrashDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	var moves []Moved
	if len(paths) == 1 {
		moves = []Moved{{From: paths[0], To: trashName(dir, paths[0])}}
	} else {
		// Many files (a .pkg install): keep their layout in one folder.
		root := trashName(dir, "tidybin "+time.Now().Format("2006-01-02 15.04.05"))
		for _, p := range paths {
			moves = append(moves, Moved{From: p, To: filepath.Join(root, p)})
		}
	}

	var done []Moved
	for _, batch := range chunk(moves, 200) {
		for _, m := range batch {
			if err := os.MkdirAll(filepath.Dir(m.To), 0o700); err != nil {
				return done, err
			}
		}
		if !privileged {
			for _, m := range batch {
				if err := move(ctx, m.From, m.To); err != nil {
					return done, err
				}
				done = append(done, m)
			}
			continue
		}
		args := []string{"/bin/sh", "-c", moveScript, "sh"}
		for _, m := range batch {
			args = append(args, m.From+"\x1f"+m.To)
		}
		if out, err := exec.CommandContext(ctx, "sudo", append([]string{"-n", "--"}, args...)...).CombinedOutput(); err != nil {
			return done, fmt.Errorf("%v: %s", err, strings.TrimSpace(string(out)))
		}
		// Hand the trashed files to the user so emptying the trash works.
		chown := []string{"-n", "--", "chown", "-R", "-h", fmt.Sprintf("%d:%d", os.Getuid(), os.Getgid())}
		for _, m := range batch {
			chown = append(chown, m.To)
		}
		_ = exec.CommandContext(ctx, "sudo", chown...).Run()
		done = append(done, batch...)
	}
	for _, m := range done {
		writeTrashInfo(m)
	}
	return done, nil
}

func move(ctx context.Context, from, to string) error {
	err := os.Rename(from, to)
	if err == nil {
		return nil
	}
	var le *os.LinkError
	if errors.As(err, &le) { // most likely another volume: let mv copy
		if out, err := exec.CommandContext(ctx, "mv", "-f", "--", from, to).CombinedOutput(); err != nil {
			return fmt.Errorf("%v: %s", err, strings.TrimSpace(string(out)))
		}
		return nil
	}
	return err
}

// writeTrashInfo records where a file came from, the freedesktop way, so
// desktop trash cans can restore it. macOS keeps this itself.
func writeTrashInfo(m Moved) {
	if runtime.GOOS == "darwin" || filepath.Dir(m.To) != TrashDir() {
		return
	}
	info := filepath.Join(filepath.Dir(TrashDir()), "info", filepath.Base(m.To)+".trashinfo")
	_ = os.MkdirAll(filepath.Dir(info), 0o700)
	body := fmt.Sprintf("[Trash Info]\nPath=%s\nDeletionDate=%s\n", m.From, time.Now().Format("2006-01-02T15:04:05"))
	_ = os.WriteFile(info, []byte(body), 0o600)
}

// prune removes now-empty directories, deepest first. rmdir refuses a
// non-empty directory, so nothing else can go.
func prune(ctx context.Context, dirs []string, privileged bool) {
	ds := append([]string{}, dirs...)
	sort.Slice(ds, func(i, j int) bool { return len(ds[i]) > len(ds[j]) })
	for _, d := range ds {
		if !safeToTouch(d) {
			continue
		}
		if privileged {
			_ = exec.CommandContext(ctx, "sudo", priv.Argv(true, "rmdir", "--", d)[1:]...).Run()
		} else {
			_ = os.Remove(d)
		}
	}
}

func chunk[T any](xs []T, n int) [][]T {
	var out [][]T
	for len(xs) > n {
		out = append(out, xs[:n])
		xs = xs[n:]
	}
	return append(out, xs)
}

// Entry is one journal line.
type Entry struct {
	Time   time.Time `json:"time"`
	Op     string    `json:"op"`
	Binary string    `json:"binary"`
	Step   string    `json:"step"`
	Argv   []string  `json:"argv,omitempty"`
	Moved  []Moved   `json:"moved,omitempty"`
	Error  string    `json:"error,omitempty"`
}

// JournalPath is where tidybin records what it did.
func JournalPath() string {
	state := os.Getenv("XDG_STATE_HOME")
	if state == "" {
		home, _ := os.UserHomeDir()
		state = filepath.Join(home, ".local", "state")
	}
	return filepath.Join(state, "tidybin", "history.jsonl")
}

// Record appends a result to the journal.
func Record(op, binary string, r Result) error {
	e := Entry{Time: time.Now(), Op: op, Binary: binary, Step: r.Cmd.Step.Show(), Argv: r.Cmd.Argv, Moved: r.Moved}
	if r.Err != nil {
		e.Error = r.Err.Error()
	}
	p := JournalPath()
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(p, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	return json.NewEncoder(f).Encode(e)
}
