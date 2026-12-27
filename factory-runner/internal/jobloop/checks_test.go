package jobloop_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tools.xdoubleu.com/factory-runner/internal/jobloop"
)

func TestChecksFailure(t *testing.T) {
	t.Parallel()
	cases := map[string]string{
		"Title\n\nChecks: lint=pass, test=pass, docs=pass\n":           "",
		"Checks: lint=pass; test=fail":                                 "test fail",
		"Checks: lint=pass, test=not run":                              "test not run",
		"Checks: lint=PASS, test=maybe":                                "test not run",
		"Title\nno gates":                                              "no `Checks:` line",
		"Checks: lint=pass (go), test=pass (a, b; c)":                  "",
		"Checks: lint=pass (go; web not run), test=fail (x)":           "test fail",
		"Checks: lint=pass, mac=not run (CI checks it)":                "",
		"Checks: lint=pass, mac=NOT RUN (the macOS job, CI checks it)": "",
		"Checks: lint=pass, mac=not run (CI checks it), test=not run":  "test not run",
		"Checks: mac=fail (CI checks it)":                              "mac fail",
		"Checks: mac=not run (no time)":                                "mac not run",
		"Checks: lint pass":                                            "malformed",
		"Checks:   ":                                                   "lists no gate",
	}
	for in, want := range cases {
		err := jobloop.ChecksFailure(in)
		switch {
		case want == "" && err != nil:
			t.Errorf("%q: unexpected %v", in, err)
		case want != "" && (err == nil || !strings.Contains(err.Error(), want)):
			t.Errorf("%q: got %v, want %q", in, err, want)
		}
	}
}

func TestRecordedChecksFailure(t *testing.T) {
	t.Parallel()
	cases := map[string]string{
		"":                                 "",
		"Checks: lint=pass, test=pass\n":   "",
		"Checks: lint=fail, test=pass\n":   "lint fail",
		"Checks: merge=fail (conflicts)\n": "merge fail",
		"garbage":                          "",
	}
	for rec, want := range cases {
		dir := t.TempDir()
		if err := os.MkdirAll(filepath.Join(dir, ".git"), 0o700); err != nil {
			t.Fatal(err)
		}
		if rec != "" {
			p := filepath.Join(dir, ".git", "factory-finish-result")
			if err := os.WriteFile(p, []byte(rec), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		err := jobloop.RecordedChecksFailure(dir)
		switch {
		case want == "" && err != nil:
			t.Errorf("%q: unexpected %v", rec, err)
		case want != "" && (err == nil || !strings.Contains(err.Error(), want)):
			t.Errorf("%q: got %v, want %q", rec, err, want)
		}
	}
}

func TestSandboxChecksOnly(t *testing.T) {
	t.Parallel()
	cases := map[string]bool{
		"Checks: lint=pass, web=not run":                          true,
		"Checks: test=fail (also fails without my change)":        true,
		"Checks: test=fail (my change broke it)":                  false,
		"Checks: web=not run, test=fail":                          false,
		"Checks: lint=pass, test=pass":                            false,
		"no checks":                                               false,
		"Checks: web=not run (CI checks it), test=fail (sandbox)": true,
	}
	for in, want := range cases {
		if got := jobloop.SandboxChecksOnly(in, t.TempDir()); got != want {
			t.Errorf("%q: got %v, want %v", in, got, want)
		}
	}
}

func TestSandboxChecksOnlyWeighsTheRecordedRun(t *testing.T) {
	t.Parallel()
	cases := map[string]bool{
		"Checks: web=not run\n":            true,
		"Checks: test=fail\n":              false,
		"Checks: web=not run, test=fail\n": false,
		"Checks: web=pass\n":               true,
	}
	for rec, want := range cases {
		dir := t.TempDir()
		if err := os.MkdirAll(filepath.Join(dir, ".git"), 0o700); err != nil {
			t.Fatal(err)
		}
		p := filepath.Join(dir, ".git", "factory-finish-result")
		if err := os.WriteFile(p, []byte(rec), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := jobloop.SandboxChecksOnly("Checks: web=not run", dir); got != want {
			t.Errorf("%q: got %v, want %v", rec, got, want)
		}
	}
}
