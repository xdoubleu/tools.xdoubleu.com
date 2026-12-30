package plugin

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"

	"golang.org/x/tools/go/analysis"
)

type keySet map[string]bool

var (
	scalarAggRe = regexp.MustCompile(`(?i)\b(count|sum|max|min|avg|array_agg|string_agg|bool_or|bool_and|json_agg|jsonb_agg|jsonb_object_agg)\s*\(`)
	notScalarRe = regexp.MustCompile(`(?i)(\bEXISTS|\bIN|\bNOT\s+IN|\bANY|\bALL|\bFROM|\bJOIN|\bUNION(?:\s+ALL)?|\bARRAY|\bAS|\bLATERAL|\bUSING)\s*$`)
	scalarRe    = regexp.MustCompile(`(?i)\(\s*SELECT\b`)
	fromRe      = regexp.MustCompile(`(?i)\bFROM\b`)
	limitRe     = regexp.MustCompile(`(?i)\bLIMIT\s+1\b`)
	tableRe     = regexp.MustCompile(`(?i)\bFROM\s+(\w+\.\w+)`)
	whereRe     = regexp.MustCompile(`(?is)\bWHERE\b(.*)`)
	filterRe    = regexp.MustCompile(`(?i)(?:\b\w+\.)?(\w+)\s*=\s*`)
	goCommentRe = regexp.MustCompile(`//[^\n]*`)

	upSectionRe   = regexp.MustCompile(`(?i)--\s*\+goose\s+Down`)
	sqlCommentRe  = regexp.MustCompile(`--[^\n]*`)
	dropSchemaRe  = regexp.MustCompile(`(?i)DROP\s+SCHEMA\s+(?:IF\s+EXISTS\s+)?(\w+)`)
	dropTableRe   = regexp.MustCompile(`(?i)DROP\s+TABLE\s+(?:IF\s+EXISTS\s+)?([\w.]+)`)
	createTableRe = regexp.MustCompile(`(?is)CREATE\s+TABLE\s+(?:IF\s+NOT\s+EXISTS\s+)?([\w.]+)\s*\((.*?)\n\);`)
	splitColsRe   = regexp.MustCompile(`,\s*\n`)
	tableKeyRe    = regexp.MustCompile(`(?i)^(?:CONSTRAINT\s+\w+\s+)?(PRIMARY\s+KEY|UNIQUE)\s*\(([^)]*)\)`)
	inlineKeyRe   = regexp.MustCompile(`(?i)^("?\w+"?)\s+.*\b(PRIMARY\s+KEY|UNIQUE)\b`)
	skipInlineRe  = regexp.MustCompile(`(?i)^(CONSTRAINT|CHECK|FOREIGN)\b`)
	createIndexRe = regexp.MustCompile(`(?i)CREATE\s+UNIQUE\s+INDEX\s+(?:IF\s+NOT\s+EXISTS\s+)?([\w.]+)\s+ON\s+([\w.]+)\s*\(([^)]*)\)(\s*WHERE)?`)
	alterTableRe  = regexp.MustCompile(`(?is)ALTER\s+TABLE\s+(?:IF\s+EXISTS\s+)?(?:ONLY\s+)?([\w.]+)\s+(.*?);`)
	dropPkeyRe    = regexp.MustCompile(`(?i)DROP\s+CONSTRAINT\s+(?:IF\s+EXISTS\s+)?\w*_pkey`)
	addPkeyRe     = regexp.MustCompile(`(?i)ADD\s+(?:CONSTRAINT\s+\w+\s+)?PRIMARY\s+KEY\s*\(([^)]*)\)`)
	dropIndexRe   = regexp.MustCompile(`(?i)DROP\s+INDEX\s+(?:IF\s+EXISTS\s+)?([\w.]+)`)
)

var scalarSubqueryAnalyzer = &analysis.Analyzer{
	Name: "xdoubleu_scalarsubquery",
	Doc:  "A scalar subquery in Go SQL must be unique or aggregate.",
	Run:  runScalarSubquery,
}

var (
	keyCacheMu sync.Mutex
	keyCache   = map[string]map[string]map[string]keySet{}
)

func cachedKeys(root string) map[string]map[string]keySet {
	keyCacheMu.Lock()
	defer keyCacheMu.Unlock()
	if k, ok := keyCache[root]; ok {
		return k
	}
	k := collectUniqueKeys(root)
	keyCache[root] = k
	return k
}

func runScalarSubquery(pass *analysis.Pass) (any, error) {
	root := findRoot(pass)
	for _, file := range pass.Files {
		pos := pass.Fset.Position(file.Pos())
		rel, _ := relPath(root, pos.Filename)
		if strings.HasSuffix(rel, "_test.go") || strings.Contains(rel, "/gen/") ||
			strings.Contains(rel, "/mocks/") || strings.Contains(rel, "/node_modules/") {
			continue
		}
		src, err := os.ReadFile(pos.Filename)
		if err != nil {
			return nil, err
		}
		keys := cachedKeys(root)
		findings := checkScalarSource(rel, string(src), keys)
		tf := pass.Fset.File(file.Pos())
		for _, x := range findings {
			pass.Reportf(tf.Pos(x.offset), "%s", x.msg)
		}
	}
	return nil, nil
}

func checkScalarSource(path, raw string, keys map[string]map[string]keySet) []finding {
	text := goCommentRe.ReplaceAllStringFunc(raw, func(m string) string {
		return strings.Repeat(" ", len(m))
	})
	var out []finding
	for _, loc := range scalarRe.FindAllStringIndex(text, -1) {
		start := loc[0]
		if notScalarRe.MatchString(text[:start]) {
			continue
		}
		sub := text[start : closeParen(text, start)+1]
		fromLoc := fromRe.FindStringIndex(sub)
		selectList := sub
		if fromLoc != nil {
			selectList = sub[:fromLoc[0]]
		}
		if scalarAggRe.MatchString(selectList) || limitRe.MatchString(sub) {
			continue
		}
		if strings.Contains(sub, "-- single-row") {
			continue
		}
		table := tableRe.FindStringSubmatch(sub)
		if table == nil {
			continue
		}
		name := strings.ToLower(table[1])
		filtered := keySet{}
		if where := whereRe.FindStringSubmatch(sub); where != nil {
			body := where[1]
			for _, idx := range filterRe.FindAllStringSubmatchIndex(body, -1) {
				if idx[1] < len(body) && body[idx[1]] == '=' {
					continue
				}
				filtered[strings.ToLower(body[idx[2]:idx[3]])] = true
			}
		}
		valid := false
		for _, key := range keys[name] {
			if subset(key, filtered) {
				valid = true
				break
			}
		}
		if valid {
			continue
		}
		out = append(out, finding{offset: start,
			msg: "scalar subquery on " + name + " matches several rows"})
	}
	return out
}

func subset(sub, set keySet) bool {
	for col := range sub {
		if !set[col] {
			return false
		}
	}
	return true
}

func closeParen(text string, start int) int {
	depth := 0
	for i := start; i < len(text); i++ {
		switch text[i] {
		case '(':
			depth++
		case ')':
			depth--
		}
		if depth == 0 {
			return i
		}
	}
	return len(text)
}

func cols(text string) keySet {
	out := keySet{}
	for _, c := range strings.Split(text, ",") {
		c = strings.ToLower(strings.Trim(strings.TrimSpace(c), `"`))
		out[c] = true
	}
	return out
}

func stripSQLComments(s string) string {
	return sqlCommentRe.ReplaceAllStringFunc(s, func(m string) string {
		return strings.Repeat(" ", len(m))
	})
}

func upSection(sql string) string {
	loc := upSectionRe.FindStringIndex(sql)
	if loc == nil {
		return sql
	}
	return sql[:loc[0]]
}

func collectUniqueKeys(root string) map[string]map[string]keySet {
	type sqlFile struct {
		path    string
		content string
	}
	var files []sqlFile
	_ = filepath.WalkDir(filepath.Join(root, "apps"), func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			return nil
		}
		if !strings.HasSuffix(path, ".sql") || !strings.Contains(filepath.ToSlash(path), "/migrations/") {
			return nil
		}
		b, err := os.ReadFile(path)
		if err == nil {
			files = append(files, sqlFile{path: path, content: string(b)})
		}
		return nil
	})
	sort.SliceStable(files, func(i, j int) bool {
		bi, bj := filepath.Base(files[i].path), filepath.Base(files[j].path)
		if bi != bj {
			return bi < bj
		}
		return files[i].path < files[j].path
	})
	keys := map[string]map[string]keySet{}
	setTable := func(table string) map[string]keySet {
		if keys[table] == nil {
			keys[table] = map[string]keySet{}
		}
		return keys[table]
	}
	for _, f := range files {
		sql := stripSQLComments(upSection(f.content))
		for _, m := range dropSchemaRe.FindAllStringSubmatch(sql, -1) {
			prefix := strings.ToLower(m[1]) + "."
			for table := range keys {
				if strings.HasPrefix(table, prefix) {
					delete(keys, table)
				}
			}
		}
		for _, m := range dropTableRe.FindAllStringSubmatch(sql, -1) {
			delete(keys, strings.ToLower(m[1]))
		}
		for _, m := range createTableRe.FindAllStringSubmatch(sql, -1) {
			table := strings.ToLower(m[1])
			body := m[2]
			found := setTable(table)
			for _, line := range splitColsRe.Split(body, -1) {
				line = strings.TrimSpace(line)
				if tl := tableKeyRe.FindStringSubmatch(line); tl != nil {
					name := "c"
					if strings.HasPrefix(strings.ToUpper(tl[1]), "PRIMARY") {
						name = "pk"
					} else {
						name = "c" + itoa(len(found))
					}
					found[name] = cols(tl[2])
					continue
				}
				if inline := inlineKeyRe.FindStringSubmatch(line); inline != nil && !skipInlineRe.MatchString(line) {
					name := "c" + itoa(len(found))
					if strings.HasPrefix(strings.ToUpper(inline[2]), "PRIMARY") {
						name = "pk"
					}
					found[name] = cols(inline[1])
				}
			}
		}
		for _, m := range createIndexRe.FindAllStringSubmatch(sql, -1) {
			if m[4] != "" {
				continue
			}
			setTable(strings.ToLower(m[2]))[strings.ToLower(m[1])] = cols(m[3])
		}
		for _, m := range alterTableRe.FindAllStringSubmatch(sql, -1) {
			table := strings.ToLower(m[1])
			ops := m[2]
			found := setTable(table)
			if dropPkeyRe.MatchString(ops) {
				delete(found, "pk")
			}
			if pk := addPkeyRe.FindStringSubmatch(ops); pk != nil {
				found["pk"] = cols(pk[1])
			}
		}
		for _, m := range dropIndexRe.FindAllStringSubmatch(sql, -1) {
			name := strings.ToLower(m[1])
			for _, found := range keys {
				delete(found, name)
			}
		}
	}
	return keys
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}
