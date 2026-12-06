package scan

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/tolaniverse/tidybin/internal/plan"
)

func TestClassify(t *testing.T) {
	yes := func(string) bool { return true }
	no := func(string) bool { return false }
	cases := []struct {
		dir, goos string
		w         func(string) bool
		want      plan.Loc
	}{
		{"/usr/bin", "darwin", yes, plan.Protected}, // SIP wins even if "writable"
		{"/usr/bin/", "darwin", no, plan.Protected},
		{"/sbin", "darwin", no, plan.Protected},
		{"/usr/bin", "linux", no, plan.Privileged}, // no SIP on Linux
		{"/usr/local/bin", "darwin", no, plan.Privileged},
		{"/usr/local/bin", "darwin", yes, plan.UserLoc},
		{"/opt/homebrew/bin", "darwin", yes, plan.UserLoc},
	}
	for _, c := range cases {
		if got := Classify(c.dir, c.goos, c.w); got != c.want {
			t.Errorf("Classify(%q, %s) = %v, want %v", c.dir, c.goos, got, c.want)
		}
	}
}

func TestDir(t *testing.T) {
	d := t.TempDir()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.WriteFile(filepath.Join(d, "tool"), []byte("#!/bin/sh\n"), 0o755))
	must(os.WriteFile(filepath.Join(d, "README"), []byte("not executable"), 0o644))
	must(os.Mkdir(filepath.Join(d, "subdir"), 0o755))
	must(os.Symlink(filepath.Join(d, "tool"), filepath.Join(d, "alias")))
	must(os.Symlink(filepath.Join(d, "gone"), filepath.Join(d, "dangling")))

	es, err := Dir(d)
	must(err)
	got := map[string]Entry{}
	for _, e := range es {
		got[e.Name] = e
	}
	if len(got) != 3 {
		t.Fatalf("want tool, alias, dangling; got %v", got)
	}
	if e := got["alias"]; !e.Link || e.Broken() || filepath.Base(e.Target) != "tool" {
		t.Errorf("alias: %+v", e)
	}
	if e := got["dangling"]; !e.Broken() {
		t.Errorf("dangling should be broken: %+v", e)
	}
	if e := got["tool"]; e.Link || e.Loc != plan.UserLoc {
		t.Errorf("tool: %+v", e)
	}
}
