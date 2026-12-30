package plugin

import (
	"go/ast"
	"os"
	"regexp"
	"strings"

	"golang.org/x/tools/go/analysis"
)

const wideTextMarker = `// wide-text: `
const singleRowMarker = `// wide-text: single-row`

var (
	wideMarkRe   = regexp.MustCompile(`// wide-text: \S`)
	markedConst  = regexp.MustCompile(`^const [A-Za-z0-9_]+`)
	allowRe      = regexp.MustCompile(`INSERT INTO|\(feed_id, guid`)
	identRe      = regexp.MustCompile(`[A-Za-z0-9_]`)
	wideTokenRe  = regexp.MustCompile(`(^|[^a-z_])%s([^a-z_]|$)`)
	wideConstRe  = regexp.MustCompile(`(^|[^A-Za-z0-9_])%s([^A-Za-z0-9_]|$)`)
	wideRemoveRe = regexp.MustCompile(`%s[ \t]*(<>|IS NOT NULL|IS NULL|= \$|= CASE)`)
)

type finding struct {
	offset int
	msg    string
}

var wideTextAnalyzer = &analysis.Analyzer{
	Name: "xdoubleu_widetext",
	Doc:  "Wide TEXT columns only travel in marked single-row reads.",
	Run:  runWideText,
}

func runWideText(pass *analysis.Pass) (any, error) {
	root := findRoot(pass)
	wide := strings.Fields(os.Getenv("WIDE_TEXT_COLUMNS"))
	if len(wide) == 0 {
		wide = []string{"content_html"}
	}
	type fileInfo struct {
		file *ast.File
		path string
		rel  string
		src  []byte
	}
	var files []fileInfo
	consts := map[string]bool{}
	for _, file := range pass.Files {
		pos := pass.Fset.Position(file.Pos())
		rel, ok := relPath(root, pos.Filename)
		if !ok {
			continue
		}
		if strings.HasSuffix(rel, "_test.go") || strings.Contains(rel, "/gen/") {
			continue
		}
		if !(strings.HasPrefix(rel, "apps/") || strings.HasPrefix(rel, "cmd/") ||
			strings.HasPrefix(rel, "kit/") || strings.HasPrefix(rel, "platform/")) {
			continue
		}
		src, err := os.ReadFile(pos.Filename)
		if err != nil {
			return nil, err
		}
		files = append(files, fileInfo{file: file, path: pos.Filename, rel: rel, src: src})
		for _, c := range collectMarkedConsts(string(src)) {
			consts[c] = true
		}
	}
	var constList []string
	for c := range consts {
		constList = append(constList, c)
	}
	for _, f := range files {
		fs := analyzeWideText(f.rel, string(f.src), wide, constList)
		tf := pass.Fset.File(f.file.Pos())
		for _, x := range fs {
			pass.Reportf(tf.Pos(x.offset), "%s", x.msg)
		}
	}
	return nil, nil
}

func collectMarkedConsts(src string) []string {
	lines := strings.Split(src, "\n")
	var out []string
	mark := 0
	for i, line := range lines {
		nr := i + 1
		if strings.Contains(line, singleRowMarker) {
			mark = nr
		}
		if mark != 0 && nr-mark <= 3 && markedConst.MatchString(line) {
			out = append(out, strings.TrimPrefix(strings.Fields(line)[1], ""))
		}
	}
	return out
}

func analyzeWideText(path, src string, wide, consts []string) []finding {
	lines := strings.Split(src, "\n")
	var out []finding
	mark := 0
	offset := 0
	wideRemove := make([]*regexp.Regexp, len(wide))
	wideToken := make([]*regexp.Regexp, len(wide))
	for i, c := range wide {
		wideRemove[i] = regexp.MustCompile(strings.Replace(wideRemoveRe.String(), "%s", regexp.QuoteMeta(c), 1))
		wideToken[i] = regexp.MustCompile(strings.Replace(wideTokenRe.String(), "%s", regexp.QuoteMeta(c), 1))
	}
	constToken := make([]*regexp.Regexp, len(consts))
	constPrefix := make([]string, len(consts))
	for i, c := range consts {
		constToken[i] = regexp.MustCompile(strings.Replace(wideConstRe.String(), "%s", regexp.QuoteMeta(c), 1))
		constPrefix[i] = "const " + c
	}
	for i, orig := range lines {
		nr := i + 1
		lineOffset := offset
		offset += len(orig) + 1
		if wideMarkRe.MatchString(orig) {
			mark = nr
		}
		if strings.HasPrefix(strings.TrimLeft(orig, " \t"), "//") {
			continue
		}
		marked := mark != 0 && nr-mark <= 8
		line := orig
		for j, c := range wide {
			line = wideRemove[j].ReplaceAllString(line, "")
			if wideToken[j].MatchString(line) && !allowRe.MatchString(line) && !marked {
				out = append(out, finding{offset: lineOffset,
					msg: "full read of wide column " + c + "; select " + c + " <> '', or mark the read // wide-text: <why>"})
			}
		}
		for j, c := range consts {
			if c == "" {
				continue
			}
			if constToken[j].MatchString(orig) && !strings.HasPrefix(orig, constPrefix[j]) && !marked {
				out = append(out, finding{offset: lineOffset,
					msg: c + " carries a wide column; mark this read // wide-text: single-row"})
			}
		}
	}
	return out
}
