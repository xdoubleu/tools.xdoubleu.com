package plugin

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGoroutineRuleCatchesBareGo(t *testing.T) {
	if !goroutineMarker.MatchString("\t// goroutine: wg.Wait waits") {
		t.Fatal("marked goroutine should pass")
	}
	if goroutineMarker.MatchString("\tgo work()") {
		t.Fatal("bare go statement should fail")
	}
}

func TestOneStructRuleCatchesSecondStruct(t *testing.T) {
	src := "package p\ntype (\n\tA struct{}\n\tB[T any] struct{}\n)\n"
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "f.go", src, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	got := oneStructViolations(file)
	if len(got) != 1 || got[0].Name.Name != "B" {
		t.Fatalf("got %v, want B", got)
	}
	one := "package p\ntype A struct{}\ntype B interface{}\n"
	file, err = parser.ParseFile(fset, "ok.go", one, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	if got := oneStructViolations(file); len(got) != 0 {
		t.Fatalf("one struct should pass, got %v", got)
	}
}

func TestWideTextRuleCatchesBareReadAndMarkedConst(t *testing.T) {
	clean := "package demo\nconst list = `SELECT id, content_html <> ''`\n" +
		"// wide-text: single-row\nconst full = `id, content_html`\n" +
		"func get() { /* wide-text: single-row */ _ = full }\n"
	if got := analyzeWideText("ok.go", clean, []string{"content_html"}, []string{"full"}); len(got) != 0 {
		t.Fatalf("clean file rejected: %v", got)
	}
	bad := "package demo\nconst q = `SELECT content_html FROM t`\n"
	got := analyzeWideText("bad.go", bad, []string{"content_html"}, nil)
	if len(got) != 1 || !strings.Contains(got[0].msg, "full read of wide column content_html") {
		t.Fatalf("bare read not caught: %v", got)
	}
	leak := "package demo\nconst q = `SELECT ` + full + ` FROM t`\n"
	got = analyzeWideText("leak.go", leak, []string{"content_html"}, []string{"full"})
	if len(got) != 1 || !strings.Contains(got[0].msg, "full carries a wide column") {
		t.Fatalf("unmarked marked const not caught: %v", got)
	}
}

func TestScalarSubqueryRule(t *testing.T) {
	root := t.TempDir()
	mig := filepath.Join(root, "apps", "demo", "migrations")
	if err := os.MkdirAll(mig, 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(name, content string) {
		if err := os.WriteFile(filepath.Join(mig, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("00001.sql", `-- +goose Up
CREATE TABLE IF NOT EXISTS demo.links (
    url TEXT PRIMARY KEY,
    task_id UUID NOT NULL,
    note TEXT
);
CREATE TABLE IF NOT EXISTS demo.users (
    id UUID PRIMARY KEY,
    email TEXT NOT NULL UNIQUE
);
-- +goose Down
DROP TABLE IF EXISTS demo.links;
`)
	write("00002.sql", `-- +goose Up
ALTER TABLE demo.links DROP CONSTRAINT IF EXISTS links_pkey;
ALTER TABLE demo.links ADD PRIMARY KEY (url, task_id);
-- +goose Down
ALTER TABLE demo.links DROP CONSTRAINT IF EXISTS links_pkey;
ALTER TABLE demo.links ADD PRIMARY KEY (url);
`)
	keys := collectUniqueKeys(root)
	cases := []struct {
		name string
		sql  string
		fail string
	}{
		{"key narrowed by a later migration", "SELECT (SELECT note FROM demo.links WHERE url = $1)", "scalar subquery on demo.links"},
		{"full primary key", "SELECT (SELECT note FROM demo.links WHERE url = $1 AND task_id = $2)", ""},
		{"LIMIT 1", "SELECT (SELECT note FROM demo.links WHERE url = $1 LIMIT 1)", ""},
		{"aggregate", "SELECT (SELECT count(*) FROM demo.links WHERE url = $1)", ""},
		{"unique column", "SELECT (SELECT id FROM demo.users WHERE email = $1)", ""},
		{"inequality is no key", "SELECT (SELECT id FROM demo.users WHERE id <> $1)", "scalar subquery on demo.users"},
		{"EXISTS and IN", "SELECT 1 WHERE EXISTS (SELECT 1 FROM demo.links) AND x IN (SELECT url FROM demo.links)", ""},
		{"single-row marker", "SELECT (SELECT note FROM demo.links -- single-row\n)", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := checkScalarSource("case.go", "const q = `"+tc.sql+"`", keys)
			if tc.fail == "" {
				if len(got) != 0 {
					t.Fatalf("expected pass, got %v", got)
				}
				return
			}
			if len(got) == 0 || !strings.Contains(got[0].msg, tc.fail) {
				t.Fatalf("expected %q, got %v", tc.fail, got)
			}
		})
	}
}
