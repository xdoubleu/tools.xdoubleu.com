#!/usr/bin/env python3
"""Build a deterministic test-pyramid overview for the repo.

Usage:
  python3 scripts/test_overview.py [--root REPO] [--out DIR]

Reads tracked files from a git checkout and writes test-data.json and
test-pyramid.html to DIR (default ./test-overview). Same commit + root =>
byte-identical output: sorted inputs/lists, no timestamps or absolute paths,
meta.schemaVersion = 1 and meta.contentHash over canonical inventory JSON.
"""
import argparse
import hashlib
import json
import os
import re
import subprocess

SCHEMA_VERSION = 1

LAYER_META = {
    "go-unit": ("Go unit (domain / kit / pure)", "unit", "Low cost, high value"),
    "go-app": ("Go app API / service / HTTP / MCP / jobs", "integration", "DB-backed where marked; app behavior"),
    "go-platform": ("Go shared platform / clients", "unit-integration", "Shared contracts and clients"),
    "go-tools": ("Go tooling tests", "tooling", "Lint helpers and scripts"),
    "go-gateway": ("Gateway / container stack", "e2e", "Docker e2e + config contracts; Docker tests skip unless GATEWAY_TEST=1"),
    "ts-app": ("App web (Vitest jsdom)", "unit-integration", "App routes/components/clients"),
    "ts-ui": ("Shared UI (Vitest jsdom)", "unit", "Shared components/hooks/libs"),
    "ts-server": ("Page server (Vitest Node)", "integration", "React Router server pages + fake API"),
    "ts-other": ("Other TS/JS tests", "tooling", "Config/script tests"),
    "swift": ("Kobo gateway (Swift/macOS)", "integration", "Runs only in macOS job when Books changes"),
    "shell": ("Shell script tests", "tooling", "Deploy/path-filter scripts; check CI wiring"),
    "eslint": ("Custom ESLint rule tests", "tooling", "node --test RuleTester cases"),
}

DB_MARKER = re.compile(
    r"ConnectTestDB|testhelper\.NewTestConfig|postgres\.Connect|pgxpool\.New|"
    r"\btestDB\b|\b(?!httptest\.|fstest\.|iotest\.)[a-z][a-z0-9]*test\."
)


def run(cmd, root):
    return subprocess.check_output(cmd, cwd=root, text=True).strip()


def read_text(root, rel):
    try:
        with open(os.path.join(root, rel), "rb") as f:
            raw = f.read()
    except OSError:
        return None
    if b"\x00" in raw[:4096]:
        return None
    return raw.decode("utf-8", "replace")


def is_generated(path):
    return (
        "/mocks/" in path
        or "/sqlc/" in path
        or path.endswith("/api.d.ts")
        or path.endswith("openapi.yaml")
    )


def count_lines(text):
    return 0 if text is None else len(text.splitlines())


def app_of(path):
    m = re.match(r"apps/([^/]+)/", path)
    return m.group(1) if m else None


def package_dir(path):
    return os.path.dirname(path)


def classify_go_test(path):
    if path.startswith("scripts/lint/gateway/"):
        return "go-gateway"
    if path.startswith(("scripts/", "tools/", "cmd/")):
        return "go-tools"
    if "/domain/" in path or "/kit/" in path or path.startswith("common/api/kit/"):
        return "go-unit"
    if path.startswith(("common/api/", "services/")):
        return "go-platform"
    if path.startswith("apps/"):
        return "go-app"
    return "go-tools"


def classify_ts_test(path):
    if "eslint-rules/" in path:
        return "eslint"
    if path.startswith("common/web/server/tests/"):
        return "ts-server"
    if path.startswith("common/web/ui/__tests__/"):
        return "ts-ui"
    if path.startswith("apps/"):
        return "ts-app"
    return "ts-other"


def go_counts(text):
    tests = re.findall(r"^func\s+(Test[A-Za-z0-9_]*)\s*\(", text, re.M)
    benches = re.findall(r"^func\s+(Benchmark[A-Za-z0-9_]*)\s*\(", text, re.M)
    fuzz = re.findall(r"^func\s+(Fuzz[A-Za-z0-9_]*)\s*\(", text, re.M)
    subtests = len(re.findall(r"\.Run\s*\(", text))
    return tests, benches, fuzz, subtests


def ts_cases(text):
    return len(re.findall(r"(?m)^\s*(?:it|test)\s*(?:\.\w+\([^\n]*\))?\s*\(", text))


def swift_cases(text):
    return len(re.findall(r"@Test\b", text))


def shell_cases(text):
    return len(re.findall(r"^\s*(?:check|assert_\w+|expect_\w+)\b", text, re.M))


def prod_layer_go(path):
    if "/domain/" in path or "/kit/" in path or path.startswith("common/api/kit/"):
        return "go-unit"
    if path.startswith("scripts/lint/gateway/"):
        return "go-gateway"
    if path.startswith(("scripts/", "tools/", "cmd/")):
        return "go-tools"
    if path.startswith(("common/api/", "services/")):
        return "go-platform"
    if path.startswith("apps/"):
        return "go-app"
    return "go-tools"


def prod_layer_ts(path):
    if path.startswith("common/web/server/"):
        return "ts-server"
    if path.startswith("common/web/ui/"):
        return "ts-ui"
    if path.startswith("apps/"):
        return "ts-app"
    return "ts-other"


def build(root):
    files = sorted(run(["git", "ls-files"], root).splitlines())
    commit = run(["git", "rev-parse", "HEAD"], root)

    texts = {}
    for f in files:
        if f.endswith((".go", ".ts", ".tsx", ".js", ".mjs", ".jsx", ".swift", ".sh")):
            texts[f] = read_text(root, f)

    # DB-backed package directories: any test in the dir reaches Postgres/testhelper.
    db_dirs = set()
    for f, text in texts.items():
        if f.endswith("_test.go") and text and DB_MARKER.search(text):
            db_dirs.add(package_dir(f))

    layers = {
        k: {
            "label": v[0], "level": v[1], "note": v[2],
            "testFiles": 0, "testLines": 0, "cases": 0, "helperFiles": 0,
            "dbDirs": set(), "apps": {},
        }
        for k, v in LAYER_META.items()
    }
    app_rows = {}
    test_files = []
    signals = {
        "helperOnlyGoTestFiles": [],
        "skippedGoTests": [],
        "sleepMarkers": 0,
        "eventuallyMarkers": 0,
        "dbPackageDirs": 0,
        "testMainFiles": [],
        "manualTargets": [],
        "gatewayDockerTests": [],
    }
    prod_lines = {}
    test_files_total = 0
    test_cases_total = 0
    test_lines = 0

    for f in files:
        text = texts.get(f)
        if text is None or is_generated(f):
            continue
        base = os.path.basename(f)
        app = app_of(f)
        is_test = False
        layer = None
        cases = 0
        helper = False
        db = False
        lines = count_lines(text)
        if f.endswith("_test.go"):
            is_test = True
            layer = classify_go_test(f)
            tests, benches, fuzz, _ = go_counts(text)
            cases = len(tests) + len(benches) + len(fuzz)
            helper = cases == 0
            db = package_dir(f) in db_dirs or layer == "go-gateway"
            if re.search(r"t\.Skip", text):
                signals["skippedGoTests"].append(f)
            if layer == "go-gateway":
                for name in re.findall(r"^func\s+(Test[A-Za-z0-9_]*)\s*\(", text, re.M):
                    if 'GATEWAY_TEST' in text:
                        signals["gatewayDockerTests"].append({"file": f, "test": name})
            signals["sleepMarkers"] += len(re.findall(r"time\.Sleep\s*\(", text))
            signals["eventuallyMarkers"] += len(re.findall(r"\.Eventually\s*\(", text)) + len(
                re.findall(r"\bEventually\s*\(", text)
            )
        elif f.endswith((".test.ts", ".test.tsx", ".spec.ts", ".spec.tsx", ".test.js", ".test.mjs")):
            is_test = True
            layer = classify_ts_test(f)
            if layer == "eslint":
                cases = len(re.findall(r"\bcode\s*:", text)) + len(
                    re.findall(r"(?m)^\s*(?:'|\")[^'\"]+(?:'|\"),?\s*$", text)
                )
            else:
                cases = ts_cases(text)
            helper = cases == 0
        elif f.endswith(".swift") and ("/Tests/" in f or f.endswith("Tests.swift")):
            is_test = True
            layer = "swift"
            cases = swift_cases(text)
        elif f.endswith(".sh") and (base.startswith("test_") or "/test_" in f or f.endswith("_test.sh")):
            is_test = True
            layer = "shell"
            cases = shell_cases(text)

        if is_test:
            test_files_total += 1
            test_lines += lines
            test_cases_total += cases
            lay = layers[layer]
            lay["testFiles"] += 1
            lay["testLines"] += lines
            lay["cases"] += cases
            if helper:
                lay["helperFiles"] += 1
            if db:
                lay["dbDirs"].add(package_dir(f))
            if app:
                lay["apps"][app] = lay["apps"].get(app, 0) + 1
            if f.endswith("_test.go") and helper:
                signals["helperOnlyGoTestFiles"].append(f)
            if base == "main_test.go" or "func TestMain(" in text:
                signals["testMainFiles"].append(f)
            if app:
                row = app_rows.setdefault(app, {
                    "app": app, "goTestFiles": 0, "goTestLines": 0, "goTests": 0,
                    "goHelperFiles": 0, "goDbDirs": set(), "tsTestFiles": 0,
                    "tsCases": 0, "tsLines": 0, "prodGoLines": 0, "prodTsLines": 0,
                })
                if f.endswith("_test.go"):
                    row["goTestFiles"] += 1
                    row["goTestLines"] += lines
                    row["goTests"] += cases
                    if helper:
                        row["goHelperFiles"] += 1
                    if db:
                        row["goDbDirs"].add(package_dir(f))
                elif f.endswith((".test.ts", ".test.tsx")):
                    row["tsTestFiles"] += 1
                    row["tsCases"] += cases
                    row["tsLines"] += lines
            test_files.append({
                "path": f, "layer": layer, "cases": cases, "lines": lines,
                "helper": helper, "db": db, "app": app or "",
            })
            continue

        if f.endswith(".go"):
            prod_lines["go"] = prod_lines.get("go", 0) + lines
            layer = prod_layer_go(f)
            prod_lines[layer] = prod_lines.get(layer, 0) + lines
            if app:
                row = app_rows.setdefault(app, {
                    "app": app, "goTestFiles": 0, "goTestLines": 0, "goTests": 0,
                    "goHelperFiles": 0, "goDbDirs": set(), "tsTestFiles": 0,
                    "tsCases": 0, "tsLines": 0, "prodGoLines": 0, "prodTsLines": 0,
                })
                row["prodGoLines"] += lines
        elif f.endswith((".ts", ".tsx")):
            prod_lines["ts"] = prod_lines.get("ts", 0) + lines
            layer = prod_layer_ts(f)
            prod_lines[layer] = prod_lines.get(layer, 0) + lines
            if app:
                row = app_rows.setdefault(app, {
                    "app": app, "goTestFiles": 0, "goTestLines": 0, "goTests": 0,
                    "goHelperFiles": 0, "goDbDirs": set(), "tsTestFiles": 0,
                    "tsCases": 0, "tsLines": 0, "prodGoLines": 0, "prodTsLines": 0,
                })
                row["prodTsLines"] += lines
        elif f.endswith(".swift"):
            prod_lines["swift"] = prod_lines.get("swift", 0) + lines

    manual_path = "apps/books/api/internal/services/conversion/conversion_pdfextract_check_test.go"
    if os.path.exists(os.path.join(root, manual_path)):
        signals["manualTargets"].append({
            "path": manual_path,
            "note": "t.Skip* when gitignored testdata/pdf.local is absent; manual make pdf/check",
        })

    layers_out = {}
    for k in sorted(LAYER_META):
        v = layers[k]
        layers_out[k] = {
            "label": v["label"], "level": v["level"], "note": v["note"],
            "testFiles": v["testFiles"], "testLines": v["testLines"],
            "cases": v["cases"], "helperFiles": v["helperFiles"],
            "dbDirs": len(v["dbDirs"]),
            "apps": {a: v["apps"][a] for a in sorted(v["apps"])},
        }

    apps_out = []
    for a in sorted(app_rows):
        r = app_rows[a]
        apps_out.append({
            "app": a, "goTestFiles": r["goTestFiles"], "goTestLines": r["goTestLines"],
            "goTests": r["goTests"], "goHelperFiles": r["goHelperFiles"],
            "goDbDirs": len(r["goDbDirs"]), "tsTestFiles": r["tsTestFiles"],
            "tsCases": r["tsCases"], "tsLines": r["tsLines"],
            "prodGoLines": r["prodGoLines"], "prodTsLines": r["prodTsLines"],
            "goTestRatio": round(r["goTestLines"] / r["prodGoLines"], 3) if r["prodGoLines"] else 0,
            "tsTestRatio": round(r["tsLines"] / r["prodTsLines"], 3) if r["prodTsLines"] else 0,
        })

    largest = sorted(test_files, key=lambda x: (-x["lines"], x["path"]))[:25]
    data = {
        "meta": {
            "schemaVersion": SCHEMA_VERSION,
            "commit": commit,
            "generatedBy": "scripts/test_overview.py",
        },
        "totals": {
            "trackedFiles": len(files),
            "testFiles": test_files_total,
            "testLines": test_lines,
            "testCases": test_cases_total,
            "prodLines": {
                "go": prod_lines.get("go", 0),
                "ts": prod_lines.get("ts", 0),
                "swift": prod_lines.get("swift", 0),
            },
        },
        "productionLinesByLayer": {k: prod_lines.get(k, 0) for k in sorted(prod_lines)},
        "layers": layers_out,
        "apps": apps_out,
        "largestTests": largest,
        "signals": {
            "helperOnlyGoTestFiles": sorted(set(signals["helperOnlyGoTestFiles"])),
            "skippedGoTests": sorted(set(signals["skippedGoTests"])),
            "testMainFiles": sorted(set(signals["testMainFiles"])),
            "sleepMarkers": signals["sleepMarkers"],
            "eventuallyMarkers": signals["eventuallyMarkers"],
            "dbPackageDirs": len(db_dirs),
            "manualTargets": sorted(signals["manualTargets"], key=lambda x: x["path"]),
            "gatewayDockerTests": sorted(
                signals["gatewayDockerTests"], key=lambda x: (x["file"], x["test"])
            ),
            "serverPageSuite": {
                "testFiles": layers["ts-server"]["testFiles"],
                "cases": layers["ts-server"]["cases"],
                "note": "scripts/dev/web_apps.sh runs only an app's page tests per app; test-shared runs the full server suite once.",
            },
        },
    }
    go_test_lines = sum(v["testLines"] for k, v in layers_out.items() if k.startswith("go-"))
    ts_test_lines = sum(v["testLines"] for k, v in layers_out.items() if k.startswith("ts-"))
    data["totals"]["testToProdRatio"] = {
        "go": round(go_test_lines / prod_lines["go"], 3) if prod_lines.get("go") else 0,
        "ts": round(ts_test_lines / prod_lines["ts"], 3) if prod_lines.get("ts") else 0,
    }
    hash_payload = json.dumps(data, sort_keys=True, separators=(",", ":"))
    data["meta"]["contentHash"] = hashlib.sha256(hash_payload.encode()).hexdigest()
    return data


def esc(s):
    return (
        str(s).replace("&", "&amp;").replace("<", "&lt;")
        .replace(">", "&gt;").replace('"', "&quot;")
    )


def render_html(data):
    total = data["totals"]
    layers = data["layers"]
    max_level = {}
    for v in layers.values():
        max_level[v["level"]] = max(max_level.get(v["level"], 0), v["cases"])
    levels_order = ["unit", "unit-integration", "integration", "e2e", "tooling"]
    pyramid_rows = []
    for level in levels_order:
        keys = [k for k in sorted(layers) if layers[k]["level"] == level]
        if not keys:
            continue
        cases = sum(layers[k]["cases"] for k in keys)
        files_n = sum(layers[k]["testFiles"] for k in keys)
        lines_n = sum(layers[k]["testLines"] for k in keys)
        label = ", ".join(layers[k]["label"] for k in keys)
        width = 100 if not max_level else max(4, round(cases * 100 / max(max_level.values() or [1])))
        pyramid_rows.append(
            f"<tr><td><strong>{esc(level)}</strong></td><td>{esc(label)}</td>"
            f"<td class='num'>{files_n}</td><td class='num'>{cases}</td><td class='num'>{lines_n}</td>"
            f"<td><div class='bar'><i style='width:{width}%'></i></div></td></tr>"
        )
    layer_rows = []
    for k in sorted(layers, key=lambda x: (-layers[x]["cases"], x)):
        v = layers[k]
        prod = data["productionLinesByLayer"].get(k, "")
        layer_rows.append(
            f"<tr><td><span class='badge'>{esc(k)}</span></td><td>{esc(v['label'])}</td>"
            f"<td>{esc(v['level'])}</td><td class='num'>{v['testFiles']}</td><td class='num'>{v['cases']}</td>"
            f"<td class='num'>{v['testLines']}</td><td class='num'>{v['helperFiles']}</td>"
            f"<td class='num'>{v['dbDirs']}</td><td class='num'>{prod}</td></tr>"
        )
    app_rows = []
    for r in data["apps"]:
        app_rows.append(
            f"<tr><td><strong>{esc(r['app'])}</strong></td>"
            f"<td class='num'>{r['goTestFiles']}</td><td class='num'>{r['goTests']}</td>"
            f"<td class='num'>{r['goTestLines']}</td><td class='num'>{r['goDbDirs']}</td>"
            f"<td class='num'>{r['goTestRatio']:.2f}</td><td class='num'>{r['prodGoLines']}</td>"
            f"<td class='num'>{r['tsTestFiles']}</td><td class='num'>{r['tsCases']}</td>"
            f"<td class='num'>{r['tsTestRatio']:.2f}</td><td class='num'>{r['prodTsLines']}</td></tr>"
        )
    largest_rows = []
    for r in data["largestTests"]:
        largest_rows.append(
            f"<tr><td class='mono'>{esc(r['path'])}</td><td>{esc(r['layer'])}</td>"
            f"<td class='num'>{r['lines']}</td><td class='num'>{r['cases']}</td>"
            f"<td>{'helper' if r['helper'] else ''}{' db' if r['db'] else ''}</td></tr>"
        )
    sig = data["signals"]
    helper_rows = "\n".join(f"<li class='mono'>{esc(p)}</li>" for p in sig["helperOnlyGoTestFiles"]) or "<li class='muted'>none</li>"
    skipped_rows = "\n".join(f"<li class='mono'>{esc(p)}</li>" for p in sig["skippedGoTests"]) or "<li class='muted'>none</li>"
    manual_rows = "\n".join(
        f"<li class='mono'>{esc(m['path'])} — {esc(m['note'])}</li>" for m in sig["manualTargets"]
    ) or "<li class='muted'>none</li>"
    gateway_rows = "\n".join(
        f"<li class='mono'>{esc(g['file'])} :: {esc(g['test'])}</li>" for g in sig["gatewayDockerTests"]
    ) or "<li class='muted'>none</li>"
    data_blob = json.dumps(data, sort_keys=True, separators=(",", ":"))
    return f"""<!doctype html>
<html lang="en" data-theme="dark">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Test pyramid — tools.xdoubleu.com</title>
<style>
:root{{--bg:#0b1017;--panel:#111923;--panel2:#162231;--border:#263647;--fg:#e6edf5;--muted:#91a4b7;--accent:#5cc8ff;--green:#4fd1a1;--amber:#ffb36b;--red:#ff7a7a;--chip:#1b2a3b;--mono:ui-monospace,Menlo,monospace;--sans:Inter,ui-sans-serif,system-ui,sans-serif}}
*{{box-sizing:border-box}}body{{margin:0;background:var(--bg);color:var(--fg);font:14px/1.45 var(--sans)}}
a{{color:var(--accent);text-decoration:none}}a:hover{{text-decoration:underline}}
header{{padding:24px;border-bottom:1px solid var(--border);background:radial-gradient(circle at 15% 0%,rgba(92,200,255,.14),transparent 38%),radial-gradient(circle at 85% 0%,rgba(155,140,255,.12),transparent 38%)}}
header h1{{margin:0 0 6px;font-size:24px}}header p{{margin:2px 0;color:var(--muted)}}
main{{max-width:1320px;margin:0 auto;padding:20px 24px 60px}}
h2{{font-size:15px;text-transform:uppercase;letter-spacing:.06em;color:var(--muted);margin:26px 0 10px}}
.card{{background:var(--panel);border:1px solid var(--border);border-radius:14px;padding:16px;box-shadow:0 10px 30px rgba(0,0,0,.25)}}
.grid{{display:grid;grid-template-columns:repeat(auto-fit,minmax(180px,1fr));gap:12px}}
.stat .n{{font-size:24px;font-weight:700}}.stat .l{{color:var(--muted);font-size:12px}}
.mono{{font-family:var(--mono);font-size:12px}}.muted{{color:var(--muted)}}
.tablewrap{{background:var(--panel);border:1px solid var(--border);border-radius:14px;overflow:auto;margin-bottom:12px}}
table{{width:100%;border-collapse:collapse;font-size:13px}}th,td{{text-align:left;vertical-align:top;padding:8px 9px;border-bottom:1px solid var(--border)}}th{{color:var(--muted);font-size:12px;text-transform:uppercase;letter-spacing:.04em}}td.num{{text-align:right;font-variant-numeric:tabular-nums}}tr:last-child td{{border-bottom:0}}
.bar{{height:10px;background:var(--panel2);border-radius:99px;overflow:hidden;min-width:80px}}.bar>i{{display:block;height:100%;background:var(--accent)}}
.badge{{display:inline-block;padding:2px 7px;border-radius:999px;background:var(--chip);color:var(--muted);font-size:11px;margin:1px 2px 1px 0}}
ul{{margin:6px 0 0 18px;padding:0}}li{{margin:4px 0}}
input[type=search]{{padding:8px 10px;border-radius:9px;border:1px solid var(--border);background:var(--panel);color:var(--fg);width:100%;max-width:360px;margin-bottom:10px}}
footer{{border-top:1px solid var(--border);padding:15px 24px;color:var(--muted);font-size:12px;max-width:1320px;margin:0 auto}}
</style>
</head>
<body>
<header>
  <h1>Test pyramid — tools.xdoubleu.com</h1>
  <p>Deterministic overview · commit <span class="mono">{esc(data['meta']['commit'])}</span> · contentHash <span class="mono">{esc(data['meta']['contentHash'])}</span></p>
  <p>Generated by <span class="mono">scripts/test_overview.py</span> from tracked files; no timestamps or absolute paths. Pair with <span class="mono">scripts/test_coverage_audit.py</span> for duplicate unit-vs-integration coverage.</p>
</header>
<main>
<div class="grid">
  <div class="card stat"><div class="n">{total['testFiles']}</div><div class="l">test files</div></div>
  <div class="card stat"><div class="n">{total['testCases']}</div><div class="l">test functions / cases</div></div>
  <div class="card stat"><div class="n">{total['testLines']:,}</div><div class="l">test lines</div></div>
  <div class="card stat"><div class="n">{total['prodLines']['go']:,}</div><div class="l">production Go lines</div></div>
  <div class="card stat"><div class="n">{total['prodLines']['ts']:,}</div><div class="l">production TS/TSX lines</div></div>
  <div class="card stat"><div class="n">{total['testToProdRatio']['go']:.2f} / {total['testToProdRatio']['ts']:.2f}</div><div class="l">Go / TS test:prod line ratio</div></div>
</div>

<h2>Pyramid by level</h2>
<div class="tablewrap"><table><thead><tr><th>Level</th><th>What runs</th><th>Files</th><th>Cases</th><th>Lines</th><th>Share</th></tr></thead><tbody>
{''.join(pyramid_rows)}
</tbody></table></div>

<h2>Layers</h2>
<div class="tablewrap"><table><thead><tr><th>Layer</th><th>What</th><th>Level</th><th>Files</th><th>Cases</th><th>Lines</th><th>Helper-only</th><th>DB dirs</th><th>Prod lines</th></tr></thead><tbody>
{''.join(layer_rows)}
</tbody></table></div>

<h2>Per app</h2>
<input type="search" placeholder="Filter app…" oninput="filterRows(this,'app-table')" />
<div class="tablewrap" id="app-table"><table><thead><tr><th>App</th><th>Go test files</th><th>Go tests</th><th>Go test lines</th><th>Go DB dirs</th><th>Go test:prod</th><th>Go prod lines</th><th>TS test files</th><th>TS cases</th><th>TS test:prod</th><th>TS prod lines</th></tr></thead><tbody>
{''.join(app_rows)}
</tbody></table></div>

<h2>Largest test files (where cleanup effort goes first)</h2>
<div class="tablewrap"><table><thead><tr><th>File</th><th>Layer</th><th>Lines</th><th>Cases</th><th>Markers</th></tr></thead><tbody>
{''.join(largest_rows)}
</tbody></table></div>

<h2>Cleanup signals</h2>
<div class="grid">
  <div class="card"><h3>Helper-only Go test files ({len(sig['helperOnlyGoTestFiles'])})</h3><ul>{helper_rows}</ul></div>
  <div class="card"><h3>Manual / skipped targets ({len(sig['skippedGoTests'])})</h3><ul>{skipped_rows}{manual_rows}</ul></div>
  <div class="card"><h3>Gateway Docker e2e tests ({len(sig['gatewayDockerTests'])})</h3><ul>{gateway_rows}</ul></div>
  <div class="card"><h3>Cost markers</h3><ul>
    <li><strong>{sig['dbPackageDirs']}</strong> Go test package dirs reach a test DB / test helper</li>
    <li><strong>{len(sig['testMainFiles'])}</strong> files define TestMain</li>
    <li><strong>{sig['sleepMarkers']}</strong> time.Sleep markers; <strong>{sig['eventuallyMarkers']}</strong> Eventually markers</li>
    <li>Server page suite: <strong>{sig['serverPageSuite']['testFiles']}</strong> files / <strong>{sig['serverPageSuite']['cases']}</strong> cases — {esc(sig['serverPageSuite']['note'])}</li>
  </ul></div>
</div>
<script id="test-data" type="application/json">{data_blob}</script>
<script>
function filterRows(input, id) {{
  const q = input.value.toLowerCase();
  document.querySelectorAll('#' + id + ' tbody tr').forEach(tr => {{
    tr.style.display = tr.textContent.toLowerCase().includes(q) ? '' : 'none';
  }});
}}
</script>
</main>
<footer>Generated deterministically from commit {esc(data['meta']['commit'])} · schema v{esc(data['meta']['schemaVersion'])} · contentHash {esc(data['meta']['contentHash'])}</footer>
</body>
</html>
"""


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("--root", help="repo root (default: git top-level of current directory)")
    parser.add_argument("--out", help="output directory (default: ./test-overview)")
    args = parser.parse_args()
    try:
        top = run(["git", "rev-parse", "--show-toplevel"], os.getcwd())
    except Exception:
        top = os.getcwd()
    root = os.path.abspath(args.root or top)
    out = os.path.abspath(args.out or os.path.join(root, "test-overview"))
    data = build(root)
    os.makedirs(out, exist_ok=True)
    data_path = os.path.join(out, "test-data.json")
    html_path = os.path.join(out, "test-pyramid.html")
    with open(data_path, "w", encoding="utf-8") as f:
        f.write(json.dumps(data, indent=2, sort_keys=True) + "\n")
    with open(html_path, "w", encoding="utf-8") as f:
        f.write(render_html(data))
    print(f"wrote {data_path} ({data['meta']['contentHash']})")
    print(f"wrote {html_path}")


if __name__ == "__main__":
    main()
