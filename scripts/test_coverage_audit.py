#!/usr/bin/env python3
"""Deterministic duplicate-coverage audit between unit and integration tests.

Two modes:
  static    Fast heuristic candidate scan from tracked test files: production
            symbols referenced by both unit and integration tests.
  profiles  Exact overlap from Go -coverprofile or LCOV coverage profiles for a
            unit-test run and an integration-test run.

Output is canonical JSON (sorted keys/lists, repo-relative paths, no timestamps
or absolute paths, meta.schemaVersion = 1, meta.contentHash over the data) so
the same commit and inputs always yield byte-identical output.

Examples:
  python3 scripts/test_coverage_audit.py static --out test-overview/coverage-audit-static.json
  make test/cov/apps APPS=polls COVERAGE=/tmp/polls.out
  python3 scripts/test_coverage_audit.py profiles --unit unit.out --integration integration.out
"""
import argparse
import hashlib
import json
import os
import re
import subprocess
import sys

SCHEMA_VERSION = 1

DB_MARKER = re.compile(
    r"ConnectTestDB|testhelper\.NewTestConfig|postgres\.Connect|pgxpool\.New|"
    r"\btestDB\b|\b(?!httptest\.|fstest\.|iotest\.)[a-z][a-z0-9]*test\."
)
GO_FUNC = re.compile(r"^func\s+(?:\([^)]*\)\s*)?([A-Za-z_][A-Za-z0-9_]*)\s*\(", re.M)
GO_TYPE = re.compile(r"^type\s+([A-Za-z_][A-Za-z0-9_]*)", re.M)
GO_TEST = re.compile(r"^func\s+(Test[A-Za-z0-9_]*)\s*\(", re.M)
TS_EXPORT = re.compile(
    r"^export\s+(?:default\s+)?(?:async\s+)?(?:function|const|class|type|interface|enum)\s+"
    r"([A-Za-z_][A-Za-z0-9_]*)",
    re.M,
)
WORD = re.compile(r"\b[A-Za-z_][A-Za-z0-9_]*\b")

STOP = {
    "Error", "String", "Close", "Start", "Stop", "Name", "List", "Create",
    "Update", "Delete", "Read", "Write", "Open", "Main", "Init", "Handler",
    "Request", "Response", "Context", "User", "Item", "App", "New", "Get",
    "Set", "Run", "Test", "true", "false", "null", "none", "type", "func",
    "return", "string", "bool", "error", "byte", "int", "uint", "float",
    "const", "var", "package", "import", "struct", "interface", "map", "chan",
    "WriteHeader", "Flush", "Copy", "Exists", "Replace", "Format", "Shutdown",
    "HandleFunc", "NewServer", "NewClient", "NewNopLogger", "ServeHTTP",
    "RoundTrip", "Unwrap", "Join", "Split", "Trim", "Parse", "Marshal",
    "Unmarshal", "Users", "FormatValue",
}


def git(root, *args):
    return subprocess.check_output(["git", *args], cwd=root, text=True).strip()


def read(root, rel):
    try:
        with open(os.path.join(root, rel), "rb") as f:
            raw = f.read()
    except OSError:
        return None
    if b"\x00" in raw[:4096]:
        return None
    return raw.decode("utf-8", "replace")


def generated(path):
    return "/mocks/" in path or "/sqlc/" in path or path.endswith("/api.d.ts") or path.endswith("openapi.yaml")


def classify_go_test(path, text):
    if path.startswith("scripts/lint/gateway/"):
        return "e2e"
    if not path.startswith(("apps/", "common/api/", "services/")):
        return "tooling"
    if re.match(r"^apps/[^/]+/api/[^/]+_test\.go$", path):
        return "integration"
    if any(seg in path for seg in (
        "/inbound/http/", "/inbound/mcp/", "/inbound/jobs/", "/internal/outbound/postgres/",
    )):
        return "integration"
    if DB_MARKER.search(text):
        return "integration"
    return "unit"


def group_of(path):
    m = re.match(r"^(apps/[^/]+)/", path)
    if m:
        return m.group(1)
    if path.startswith("common/api/"):
        return "common/api"
    if path.startswith("services/"):
        return "services"
    return path.split("/")[0] if "/" in path else "root"


def symbols_in(text, regexes, exported_only=False):
    out = set()
    for rx in regexes:
        for name in rx.findall(text):
            if exported_only and not name[:1].isupper():
                continue
            if len(name) >= 4 and name not in STOP:
                out.add(name)
    return out


def strip_comments_strings(text):
    text = re.sub(r"/\*.*?\*/", " ", text, flags=re.S)
    text = re.sub(r"<!--.*?-->", " ", text, flags=re.S)
    text = re.sub(r"//[^\n]*", " ", text)
    text = re.sub(r"`[^`]*`", '""', text, flags=re.S)
    text = re.sub(r'"(?:\\.|[^"\\])*"', '""', text)
    text = re.sub(r"'(?:\\.|[^'\\])*'", "''", text)
    return text


def ts_imports(text):
    names = set()
    for m in re.finditer(r"import\s+(?:type\s+)?(?:[^'\"]*?\s+from\s+)?['\"][^'\"]+['\"]", text, re.S):
        clause = m.group(0)
        clause = clause[clause.find("import") + len("import"):]
        clause = clause[:clause.find("from")] if "from" in clause else ""
        for token in re.findall(r"[A-Za-z_][A-Za-z0-9_]*", clause):
            if token not in ("type", "as"):
                names.add(token)
    return names


def go_package_name(text):
    m = re.search(r"^package\s+([A-Za-z_][A-Za-z0-9_]*)", strip_comments_strings(text), re.M)
    return m.group(1) if m else ""


def go_imports(text, pkg_names):
    # alias -> repo-relative package dir for imports of this module.
    aliases = {}
    cleaned = strip_comments_strings(text)
    for alias, path in re.findall(
        r'^\s*(?:([A-Za-z_][A-Za-z0-9_]*)\s+)?"tools\.xdoubleu\.com/([^"\s]+)"',
        cleaned, re.M,
    ):
        if alias in ("", "_", "."):
            alias = pkg_names.get(path) or os.path.basename(path)
        aliases[alias] = path
    return aliases


def content_hash(data):
    payload = json.dumps(data, sort_keys=True, separators=(",", ":"))
    return hashlib.sha256(payload.encode()).hexdigest()


def finish(data):
    data["meta"]["contentHash"] = content_hash(data)
    return data


def static_mode(root, limit):
    files = sorted(git(root, "ls-files").splitlines())
    texts = {}
    for f in files:
        if f.endswith((".go", ".ts", ".tsx")):
            texts[f] = read(root, f)

    prod_by_pkg = {}  # pkg dir -> symbol -> set(prod files)
    prod_by_group = {}  # group -> symbol -> set(prod files)
    pkg_names = {}  # pkg dir -> package name
    go_test_kinds = {}
    for f, text in texts.items():
        if text is None or generated(f):
            continue
        if f.endswith(".go") and not f.endswith("_test.go") and f.startswith(("apps/", "common/api/", "services/")):
            if (
                os.path.basename(f).startswith("fake")
                or "/fakes/" in f
                or "/kit/" in f
                or "/testhelper/" in f
                or "/mocks/" in f
                or "/sqlc/" in f
                or re.search(r"/[a-z0-9]+test/", f)
            ):
                continue
            cleaned = strip_comments_strings(text)
            pkg_dir = os.path.dirname(f)
            pkg_names.setdefault(pkg_dir, go_package_name(text))
            group = group_of(f)
            for name in symbols_in(cleaned, [GO_FUNC], exported_only=True):
                prod_by_pkg.setdefault(pkg_dir, {}).setdefault(name, set()).add(f)
                prod_by_group.setdefault(group, {}).setdefault(name, set()).add(f)
        elif f.endswith("_test.go"):
            go_test_kinds[f] = classify_go_test(f, text)

    # Go test references: symbol -> group -> kind -> set(test files)
    refs = {}
    call_rx = re.compile(r"(?<![A-Za-z0-9_.])([A-Za-z_][A-Za-z0-9_]*)\s*\(")
    method_rx = re.compile(r"\.([A-Za-z_][A-Za-z0-9_]*)\s*\(")
    for f, text in texts.items():
        if text is None or not f.endswith("_test.go") or f not in go_test_kinds:
            continue
        kind = go_test_kinds[f]
        if kind == "tooling":
            continue
        group = group_of(f)
        pkg_dir = os.path.dirname(f)
        cleaned = strip_comments_strings(text)
        imported = go_imports(text, pkg_names)
        found = set()
        # Qualified calls through an imported module package.
        for alias in imported:
            pkg_symbols = prod_by_pkg.get(imported[alias], {})
            for name in re.findall(r"(?<![A-Za-z0-9_])" + re.escape(alias) + r"\.([A-Za-z_][A-Za-z0-9_]*)\s*\(", cleaned):
                if name in pkg_symbols:
                    found.add(name)
        # Same-package calls (unqualified) and method calls on values.
        same_pkg = prod_by_pkg.get(pkg_dir, {})
        for name in call_rx.findall(cleaned):
            if name in same_pkg:
                found.add(name)
        group_symbols = prod_by_group.get(group, {})
        for name in method_rx.findall(cleaned):
            if name in group_symbols and name not in STOP:
                found.add(name)
        for name in found:
            refs.setdefault(group, {}).setdefault(name, {"unit": set(), "integration": set(), "e2e": set()})[kind].add(f)

    go_candidates = []
    for group in sorted(refs):
        for name in sorted(refs[group]):
            entry = refs[group][name]
            if entry["unit"] and entry["integration"]:
                go_candidates.append({
                    "symbol": name,
                    "group": group,
                    "productionFiles": sorted(prod_by_group[group][name]),
                    "unitTestFiles": sorted(entry["unit"]),
                    "integrationTestFiles": sorted(entry["integration"]),
                    "unitRefs": len(entry["unit"]),
                    "integrationRefs": len(entry["integration"]),
                    "e2eTestFiles": sorted(entry["e2e"]),
                })
    go_candidates.sort(key=lambda c: (-c["integrationRefs"], -c["unitRefs"], c["group"], c["symbol"]))
    total_go = len(go_candidates)

    # TS: unit = common/web/ui/__tests__, page integration = common/web/server/tests.
    prod_ts = {}
    for f, text in texts.items():
        if text is None or generated(f) or not f.endswith((".ts", ".tsx")):
            continue
        if not f.startswith(("common/web/", "apps/")) or ".test." in f or f.endswith(".d.ts"):
            continue
        if f.startswith("apps/") and "/web/" not in f:
            continue
        if f.startswith("common/web/server/tests/"):
            continue
        group = group_of(f)
        for name in symbols_in(strip_comments_strings(text), [TS_EXPORT]):
            prod_ts.setdefault(group, {}).setdefault(name, set()).add(f)

    ts_refs = {}
    ts_markers = {
        "common/web/ui/__tests__/": "unit",
        "common/web/server/tests/": "integration",
    }
    for f, text in texts.items():
        if text is None or not f.endswith((".test.ts", ".test.tsx")):
            continue
        if f.startswith("apps/"):
            kind = "app"
        else:
            kind = next((k for p, k in ts_markers.items() if f.startswith(p)), None)
        if kind not in ("unit", "integration", "app"):
            continue
        group = group_of(f)
        symbols = prod_ts.get(group, {})
        tokens = ts_imports(text)
        for name in tokens & symbols.keys():
            ts_refs.setdefault(group, {}).setdefault(name, {"unit": set(), "integration": set(), "app": set()})[kind].add(f)

    ts_candidates = []
    for group in sorted(ts_refs):
        for name in sorted(ts_refs[group]):
            entry = ts_refs[group][name]
            if entry["unit"] and entry["integration"]:
                ts_candidates.append({
                    "symbol": name,
                    "group": group,
                    "productionFiles": sorted(prod_ts[group][name]),
                    "unitTestFiles": sorted(entry["unit"]),
                    "integrationTestFiles": sorted(entry["integration"]),
                    "appTestFiles": sorted(entry["app"]),
                    "unitRefs": len(entry["unit"]),
                    "integrationRefs": len(entry["integration"]),
                })
    ts_candidates.sort(key=lambda c: (-c["integrationRefs"], -c["unitRefs"], c["group"], c["symbol"]))
    total_ts = len(ts_candidates)

    kind_counts = {}
    for kind in go_test_kinds.values():
        kind_counts[kind] = kind_counts.get(kind, 0) + 1
    data = {
        "meta": {
            "schemaVersion": SCHEMA_VERSION,
            "mode": "static",
            "commit": git(root, "rev-parse", "HEAD"),
            "generatedBy": "scripts/test_coverage_audit.py",
            "limit": limit,
        },
        "summary": {
            "goTestFilesByKind": {k: kind_counts.get(k, 0) for k in sorted(kind_counts)},
            "goProductionSymbols": sum(len(v) for v in prod_by_group.values()),
            "goCandidatesTotal": total_go,
            "goCandidatesShown": min(total_go, limit),
            "tsCandidatesTotal": total_ts,
            "tsCandidatesShown": min(total_ts, limit),
        },
        "goCandidates": go_candidates[:limit],
        "tsCandidates": ts_candidates[:limit],
    }
    return finish(data)


def normalize_path(path, root):
    path = path.replace("\\", "/")
    if path.startswith("tools.xdoubleu.com/"):
        path = path[len("tools.xdoubleu.com/"):]
    root_abs = os.path.abspath(root).replace("\\", "/")
    if path.startswith(root_abs + "/"):
        path = path[len(root_abs) + 1:]
    elif os.path.isabs(path):
        rel = os.path.relpath(path, root).replace("\\", "/")
        path = rel if not rel.startswith("../") else os.path.basename(path)
    return path


def parse_profile(path, root):
    with open(path, encoding="utf-8") as f:
        lines = [line.rstrip("\n") for line in f]
    if any(line.startswith("mode:") for line in lines[:3]) or any(".go:" in line for line in lines[:5]):
        blocks = {}
        for line in lines:
            if not line or line.startswith("mode:"):
                continue
            m = re.match(r"^(.+):(\d+)\.(\d+),(\d+)\.(\d+)\s+(\d+)\s+(\d+)$", line)
            if not m:
                continue
            key = (normalize_path(m.group(1), root), int(m.group(2)), int(m.group(3)),
                   int(m.group(4)), int(m.group(5)))
            stmt, count = int(m.group(6)), int(m.group(7))
            prev = blocks.get(key)
            if prev is None or count > prev[1]:
                blocks[key] = (stmt, count)
        return "go", blocks
    files = {}
    current = None
    for line in lines:
        if line.startswith("SF:"):
            current = normalize_path(line[3:], root)
            files.setdefault(current, {})
        elif line.startswith("DA:") and current is not None:
            parts = line[3:].split(",")
            try:
                lineno, count = int(parts[0]), int(parts[1])
            except (ValueError, IndexError):
                continue
            prev = files[current].get(lineno, 0)
            files[current][lineno] = max(prev, count)
        elif line == "end_of_record":
            current = None
    return "lcov", files


def merge_ranges(lines):
    ranges = []
    for line in sorted(lines):
        if ranges and line <= ranges[-1][1] + 1:
            ranges[-1][1] = line
        else:
            ranges.append([line, line])
    return ranges


def profiles_mode(root, unit_path, integration_path):
    unit_fmt, unit = parse_profile(unit_path, root)
    int_fmt, integration = parse_profile(integration_path, root)
    if unit_fmt != int_fmt:
        raise SystemExit(f"profile formats differ: unit={unit_fmt} integration={int_fmt}")

    def rel_input(path):
        rel = normalize_path(path, root)
        return rel if not os.path.isabs(rel) else os.path.basename(rel)

    total_unit = total_int = total_overlap = 0
    files_out = []
    if unit_fmt == "go":
        covered_unit = {k for k, v in unit.items() if v[1] > 0}
        covered_int = {k for k, v in integration.items() if v[1] > 0}
        all_keys = covered_unit | covered_int
        per_file = {}
        for key in sorted(all_keys):
            path, start, _, end, _ = key
            stmt = unit.get(key, integration.get(key, (0, 0)))[0]
            row = per_file.setdefault(path, {"unit": 0, "integration": 0, "overlap": 0, "lines": set()})
            if key in covered_unit:
                row["unit"] += stmt
            if key in covered_int:
                row["integration"] += stmt
            if key in covered_unit and key in covered_int:
                row["overlap"] += stmt
                row["lines"].update(range(start, end + 1))
        for path in sorted(per_file):
            row = per_file[path]
            total_unit += row["unit"]
            total_int += row["integration"]
            total_overlap += row["overlap"]
            if row["overlap"] > 0:
                files_out.append({
                    "file": path,
                    "unitStatements": row["unit"],
                    "integrationStatements": row["integration"],
                    "overlapStatements": row["overlap"],
                    "overlapRatio": round(row["overlap"] / row["integration"], 3) if row["integration"] else 0,
                    "overlappingLines": merge_ranges(row["lines"]),
                })
        metric = "statements"
    else:
        all_files = sorted(set(unit) | set(integration))
        for path in all_files:
            unit_lines = {n for n, c in unit.get(path, {}).items() if c > 0}
            int_lines = {n for n, c in integration.get(path, {}).items() if c > 0}
            overlap = unit_lines & int_lines
            total_unit += len(unit_lines)
            total_int += len(int_lines)
            total_overlap += len(overlap)
            if overlap and unit_lines and int_lines:
                files_out.append({
                    "file": path,
                    "unitLines": len(unit_lines),
                    "integrationLines": len(int_lines),
                    "overlapLines": len(overlap),
                    "overlapRatio": round(len(overlap) / len(int_lines), 3) if int_lines else 0,
                    "overlappingLines": merge_ranges(overlap),
                })
        metric = "lines"

    files_out.sort(key=lambda r: (
        -(r.get("overlapStatements") or r.get("overlapLines") or 0),
        -r.get("integrationStatements", r.get("integrationLines", 0)),
        r["file"],
    ))
    data = {
        "meta": {
            "schemaVersion": SCHEMA_VERSION,
            "mode": "profiles",
            "format": unit_fmt,
            "metric": metric,
            "commit": git(root, "rev-parse", "HEAD"),
            "generatedBy": "scripts/test_coverage_audit.py",
            "inputs": {"unit": rel_input(unit_path), "integration": rel_input(integration_path)},
        },
        "totals": {
            "unit": total_unit,
            "integration": total_int,
            "overlap": total_overlap,
            "overlapOfIntegration": round(total_overlap / total_int, 3) if total_int else 0,
            "duplicateFiles": len(files_out),
        },
        "duplicates": files_out,
    }
    return finish(data)


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    sub = parser.add_subparsers(dest="mode", required=True)

    static = sub.add_parser("static", help="static candidate scan")
    static.add_argument("--root", help="repo root (default: git top-level)")
    static.add_argument("--out", help="write JSON to this file instead of stdout")
    static.add_argument("--limit", type=int, default=200, help="candidates per language (default 200)")

    profiles = sub.add_parser("profiles", help="exact overlap from coverage profiles")
    profiles.add_argument("--unit", required=True, help="unit-test coverage profile (Go or LCOV)")
    profiles.add_argument("--integration", required=True, help="integration-test coverage profile (Go or LCOV)")
    profiles.add_argument("--root", help="repo root (default: git top-level)")
    profiles.add_argument("--out", help="write JSON to this file instead of stdout")

    args = parser.parse_args()
    try:
        top = git(os.getcwd(), "rev-parse", "--show-toplevel")
    except Exception:
        top = os.getcwd()
    root = os.path.abspath(args.root or top)
    if args.mode == "static":
        data = static_mode(root, args.limit)
    else:
        data = profiles_mode(root, args.unit, args.integration)
    payload = json.dumps(data, indent=2, sort_keys=True) + "\n"
    if args.out:
        out = os.path.abspath(args.out)
        os.makedirs(os.path.dirname(out) or ".", exist_ok=True)
        with open(out, "w", encoding="utf-8") as f:
            f.write(payload)
        print(f"wrote {out} ({data['meta']['contentHash']})")
    else:
        sys.stdout.write(payload)


if __name__ == "__main__":
    main()
