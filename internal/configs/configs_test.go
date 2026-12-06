package configs

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/tolaniverse/tidybin/internal/plan"
)

func TestKeys(t *testing.T) {
	cases := []struct {
		bin, pkg string
		want     []string
	}{
		{"rg", "ripgrep", []string{"rg", "ripgrep"}},
		{"Zed", "", []string{"zed"}},
		{"abigen", "github.com/ethereum/go-ethereum/cmd/abigen", []string{"abigen"}},
		{"vagrant", "com.vagrant.vagrant", []string{"vagrant"}},
		{"x", "", nil}, // too short to be safe
		{"install.sh", "", []string{"install"}},
		{"*", "..", nil},
	}
	for _, c := range cases {
		if got := Keys(c.bin, c.pkg); !reflect.DeepEqual(got, c.want) {
			t.Errorf("Keys(%q, %q) = %v, want %v", c.bin, c.pkg, got, c.want)
		}
	}
}

func TestFind(t *testing.T) {
	home, root := t.TempDir(), t.TempDir()
	mk := func(p string, dir bool) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if dir {
			if err := os.MkdirAll(p, 0o755); err != nil {
				t.Fatal(err)
			}
			p = filepath.Join(p, "f")
		}
		if err := os.WriteFile(p, []byte("12345"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mk(filepath.Join(home, ".config", "zed"), true)
	mk(filepath.Join(home, ".zedrc"), false)
	mk(filepath.Join(home, "Library", "Preferences", "dev.zed.Zed.plist"), false)
	mk(filepath.Join(home, "Library", "Preferences", "com.ozedit.plist"), false) // must not match
	mk(filepath.Join(root, "Library", "LaunchDaemons", "dev.zed.helper.plist"), false)
	mk(filepath.Join(root, "etc", "zed"), true)

	got := Find(Env{Home: home, GOOS: "darwin", Root: root}, []string{"zed"})
	want := map[string]plan.Scope{
		filepath.Join(home, ".config", "zed"):                                   plan.Home,
		filepath.Join(home, ".zedrc"):                                           plan.Home,
		filepath.Join(home, "Library", "Preferences", "dev.zed.Zed.plist"):      plan.Home,
		filepath.Join(root, "Library", "LaunchDaemons", "dev.zed.helper.plist"): plan.Outside,
		filepath.Join(root, "etc", "zed"):                                       plan.Outside,
	}
	if len(got) != len(want) {
		t.Fatalf("got %d findings, want %d: %+v", len(got), len(want), got)
	}
	for _, f := range got {
		scope, ok := want[f.Path]
		if !ok {
			t.Errorf("unexpected finding %s", f.Path)
			continue
		}
		if f.Scope != scope {
			t.Errorf("%s: scope %v, want %v", f.Path, f.Scope, scope)
		}
		if f.Selected {
			t.Errorf("%s: findings must start unselected", f.Path)
		}
		if f.Size != 5 {
			t.Errorf("%s: size %d, want 5", f.Path, f.Size)
		}
	}
}

func TestFindNeverReturnsHome(t *testing.T) {
	home := t.TempDir()
	// A key of "" or "." would make ~/.config/<k> collapse onto real dirs.
	if got := Find(Env{Home: home, GOOS: "linux"}, Keys(".", "")); len(got) != 0 {
		t.Fatalf("got %+v", got)
	}
}
