#!/usr/bin/env python3
#!/usr/bin/env python3
"""Build a deterministic architecture overview (JSON, Mermaid, self-contained HTML).

Usage (needs PyYAML, e.g. the repo's nix dev shell):
  nix develop --command python3 scripts/architecture_overview.py [--root REPO] [--out DIR]

The output dir defaults to ./architecture-overview and receives architecture-data.json,
architecture.mmd and architecture.html. Same commit + same root => byte-identical data/mmd/html
(meta.schemaVersion = 1, meta.contentHash over canonical inventory JSON, sorted inputs/lists,
no wall-clock or absolute paths).
"""
import argparse, json, os, re, subprocess, hashlib
from collections import defaultdict

SCRIPT_DIR = os.path.dirname(os.path.abspath(__file__))


def _git(args, cwd=None):
    return subprocess.check_output(['git'] + args, cwd=cwd, text=True).strip()


def _parse_args():
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument('--root', help='repo root (default: git top-level of the current directory)')
    ap.add_argument('--out', help='output directory (default: ./architecture-overview)')
    return ap.parse_args()


_args = _parse_args()
try:
    _top = _git(['rev-parse', '--show-toplevel'])
except Exception:
    _top = os.getcwd()
ROOT = os.path.abspath(_args.root or _top)
OUT = os.path.abspath(_args.out or 'architecture-overview')


def run(cmd, cwd=None):
    return subprocess.check_output(cmd, cwd=cwd or ROOT, text=True).strip()


def pick(*paths):
    for path in paths:
        if os.path.exists(os.path.join(ROOT, path)):
            return path
    return paths[-1]


def read_text(path):
    try:
        with open(os.path.join(ROOT, path), 'rb') as f:
            b = f.read()
    except OSError:
        return None
    if b'\x00' in b[:4096]:
        return None
    try:
        return b.decode('utf-8')
    except UnicodeDecodeError:
        return b.decode('utf-8', 'replace')


def lang_of(path):
    base = os.path.basename(path)
    ext = os.path.splitext(base)[1].lower()
    mapping = {'.go':'Go', '.ts':'TypeScript', '.tsx':'TSX', '.js':'JavaScript', '.mjs':'JavaScript',
               '.jsx':'JSX', '.css':'CSS', '.sql':'SQL', '.md':'Markdown', '.yml':'YAML', '.yaml':'YAML',
               '.json':'JSON', '.json5':'JSON', '.sh':'Shell', '.swift':'Swift', '.tf':'OpenTofu',
               '.html':'HTML', '.txt':'Text', '.toml':'TOML', '.mjs':'JavaScript', '.svg':'SVG',
               '.plist':'Plist', '.pbxproj':'Xcode', '.resolved':'SwiftPM', '.lock':'Lockfile'}
    if base in ('Dockerfile','Containerfile'): return 'Dockerfile'
    if base.startswith('Dockerfile.'): return 'Dockerfile'
    if base == 'Makefile' or base.endswith('.mk'): return 'Makefile'
    if base.endswith('.golden'): return 'Golden'
    return mapping.get(ext, ext[1:].upper() if ext else 'Text')


def is_generated(path):
    return ('/mocks/' in path or '/sqlc/' in path or path.endswith('/api.d.ts') or
            path.endswith('openapi.yaml') or path.endswith('README.md') and path.endswith('components/ui/README.md'))


def parse_go_symbols(path, text):
    out = []
    for i, line in enumerate(text.splitlines(), 1):
        m = re.match(r'^func\s+\(([^)]+)\)\s+([A-Za-z_][A-Za-z0-9_]*)\s*\(', line)
        if m:
            out.append({'name': m.group(2), 'kind': 'method', 'recv': m.group(1).strip(), 'line': i,
                        'exported': m.group(2)[0].isupper(), 'test': m.group(2).startswith('Test')})
            continue
        m = re.match(r'^func\s+([A-Za-z_][A-Za-z0-9_]*)\s*(?:\[[^]]+\])?\s*\(', line)
        if m:
            out.append({'name': m.group(1), 'kind': 'func', 'line': i,
                        'exported': m.group(1)[0].isupper(), 'test': m.group(1).startswith('Test')})
            continue
        m = re.match(r'^type\s+([A-Za-z_][A-Za-z0-9_]*)\s+(struct|interface|[A-Za-z0-9_.*\[\]]+)', line)
        if m:
            kind = 'interface' if m.group(2) == 'interface' else ('struct' if m.group(2) == 'struct' else 'type')
            out.append({'name': m.group(1), 'kind': kind, 'line': i, 'exported': m.group(1)[0].isupper(), 'test': False})
            continue
        m = re.match(r'^(const|var)\s+([A-Za-z_][A-Za-z0-9_]*)\b', line)
        if m:
            out.append({'name': m.group(2), 'kind': m.group(1), 'line': i, 'exported': m.group(2)[0].isupper(), 'test': False})
    return out


def parse_ts_symbols(path, text):
    out = []
    for i, line in enumerate(text.splitlines(), 1):
        m = re.match(r'^export\s+(?:default\s+)?(?:async\s+)?(function|const|let|type|interface|class|enum)\s+([A-Za-z_$][A-Za-z0-9_$]*)', line)
        if m:
            out.append({'name': m.group(2), 'kind': m.group(1), 'line': i, 'exported': True, 'test': False,
                        'component': m.group(1) in ('function','const') and m.group(2)[0].isupper()})
            continue
        m = re.match(r'^(?:async\s+)?function\s+([A-Za-z_$][A-Za-z0-9_$]*)\s*\(', line)
        if m:
            out.append({'name': m.group(1), 'kind': 'function', 'line': i, 'exported': False, 'test': False,
                        'component': m.group(1)[0].isupper()})
            continue
        m = re.match(r'^(?:const|let)\s+([A-Za-z_$][A-Za-z0-9_$]*)\s*(?::[^=]+)?=', line)
        if m and not line.startswith('const {') and not line.startswith('const ['):
            out.append({'name': m.group(1), 'kind': 'const', 'line': i, 'exported': False,
                        'test': bool(re.match(r'(it|test|describe)\b', m.group(1))), 'component': False})
    return out


def parse_sql_tables(path, text):
    tables = {}
    for m in re.finditer(r'CREATE\s+TABLE\s+(?:IF\s+NOT\s+EXISTS\s+)?([A-Za-z0-9_."]+)\s*\((.*?)\)\s*;', text, re.S | re.I):
        name = m.group(1).replace('"','')
        body = m.group(2)
        cols = []
        for line in body.splitlines():
            s = line.strip().rstrip(',')
            if not s or s.startswith('--'): continue
            if re.match(r'^(PRIMARY|FOREIGN|UNIQUE|CHECK|CONSTRAINT|EXCLUDE)\b', s, re.I):
                cols.append({'constraint': s})
                continue
            cm = re.match(r'^([A-Za-z_][A-Za-z0-9_]*)\s+([^\s,]+)', s)
            if cm:
                cols.append({'name': cm.group(1), 'type': cm.group(2)})
        tables[name] = {'name': name, 'columns': cols, 'file': path, 'line': text[:m.start()].count('\n')+1, 'alters': []}
    for m in re.finditer(r'ALTER\s+TABLE\s+(?:IF\s+EXISTS\s+)?(?:ONLY\s+)?([A-Za-z0-9_."]+)\s+([^;]+);', text, re.S | re.I):
        name = m.group(1).replace('"','')
        action = ' '.join(m.group(2).split())[:260]
        if name in tables:
            tables[name]['alters'].append(action)
    return tables


def parse_go_imports(text):
    imps = []
    m = re.search(r'^import\s*\((.*?)\)', text, re.S | re.M)
    if m:
        imps = re.findall(r'"([^"]+)"', m.group(1))
    for m in re.finditer(r'^import\s+(?:[A-Za-z0-9_.]+\s+)?"([^"]+)"', text, re.M):
        imps.append(m.group(1))
    return imps


def parse_ts_imports(text):
    imps = []
    for m in re.finditer(r'from\s+[\'"]([^\'"]+)[\'"]', text):
        imps.append(m.group(1))
    for m in re.finditer(r'import\s+[\'"]([^\'"]+)[\'"]', text):
        imps.append(m.group(1))
    return list(dict.fromkeys(imps))


def parse_mcp_tools(path, text):
    tools = []
    for m in re.finditer(r'mcptools\.Add(Read|Write)?Tool\([^,]+,\s*"([^"]+)"', text, re.S):
        rights = m.group(1) or 'Tool'
        name = m.group(2)
        line = text[:m.start()].count('\n') + 1
        tools.append({'name': name, 'access': rights.lower(), 'file': path, 'line': line})
    return tools


def main():
    commit = run(['git','rev-parse','HEAD'])
    short = commit[:9]
    commit_date = run(['git','show','-s','--format=%cI','HEAD'])
    subject = run(['git','log','-1','--format=%s'])
    tracked = sorted(run(['git','ls-files']).splitlines())

    apps = sorted(d for d in os.listdir(os.path.join(ROOT,'apps')) if os.path.isdir(os.path.join(ROOT,'apps',d)) and d != 'AGENTS.md')
    pages_path = pick('config/pages.json')
    pages = []
    if os.path.exists(os.path.join(ROOT, pages_path)):
        pages = json.load(open(os.path.join(ROOT, pages_path)))
    else:
        # Current layout: each app owns apps/<app>/web/routes.ts with appRoute(app, path, file).
        for app in apps:
            routes_ts = os.path.join(ROOT, f'apps/{app}/web/routes.ts')
            if not os.path.exists(routes_ts):
                continue
            text = open(routes_ts).read()
            for m in re.finditer(r"appRoute\(\s*'([^']+)'\s*,\s*'([^']+)'\s*,\s*'([^']+)'\s*\)", text):
                app_name, route_path, file = m.groups()
                pages.append({'path': route_path, 'file': f'apps/{app_name}/web/routes/{file}'})
    app_keys = json.load(open(os.path.join(ROOT, pick('config/app-keys.json', 'infra/config/app-keys.json'))))
    networks = json.load(open(os.path.join(ROOT, pick('config/app-networks.json', 'infra/config/app-networks.json'))))
    access = json.load(open(os.path.join(ROOT, pick('platform/api/access/apps.json', 'common/api/access/apps.json'))))
    mcp_access = json.load(open(os.path.join(ROOT, pick('platform/api/access/mcp.json', 'common/api/access/mcp.json'))))

    files = []
    symbols = []
    file_by_path = {}
    tables_all = {}
    mcp_all = []
    openapi_endpoints = defaultdict(list)
    app_data = {}

    for app in apps:
        app_data[app] = {
            'id': app, 'name': app, 'routes': [], 'pages': [], 'api': {'endpoints': [], 'mcp': [], 'jobs': [], 'packages': [], 'tests': [], 'openapi': f'apps/{app}/api/openapi.yaml'},
            'web': {'components': [], 'libs': [], 'routes': [], 'tests': []},
            'tables': [], 'migrations': [], 'docs': [], 'access': access.get(app, {}), 'mcpRights': mcp_access.get(app),
            'pairs': [], 'keyVersion': app_keys.get(app), 'tests': {'goFiles': 0,'webFiles': 0},
        }

    # Parse OpenAPI files
    import yaml
    for app in apps:
        p = f'apps/{app}/api/openapi.yaml'
        t = read_text(p)
        if not t: continue
        try:
            doc = yaml.safe_load(t)
        except Exception:
            continue
        for path, methods in (doc.get('paths') or {}).items():
            if not isinstance(methods, dict): continue
            for method, op in methods.items():
                if method.lower() not in ('get','post','put','delete','patch','options','head'): continue
                if not isinstance(op, dict): op = {}
                ep = {'app': app, 'method': method.upper(), 'path': path,
                      'summary': op.get('summary') or op.get('description') or '',
                      'operationId': op.get('operationId') or '',
                      'tags': op.get('tags') or [],
                      'file': p}
                openapi_endpoints[app].append(ep)
                app_data[app]['api']['endpoints'].append(ep)

    for app in apps:
        openapi_endpoints[app].sort(key=lambda e: (e['path'], e['method']))
        app_data[app]['api']['endpoints'].sort(key=lambda e: (e['path'], e['method']))

    # Extract every tracked file
    for path in tracked:
        text = read_text(path)
        lang = lang_of(path)
        size = os.path.getsize(os.path.join(ROOT, path))
        lines = text.count('\n') + (1 if text and not text.endswith('\n') else 0) if text is not None else 0
        app = path.split('/')[1] if path.startswith('apps/') and len(path.split('/')) > 2 and path.split('/')[1] in apps else None
        # Map tier
        if path.startswith('apps/'):
            rest = '/'.join(path.split('/')[2:])
            if rest.startswith('api'):
                tier = 'App API'
            elif rest.startswith('web'):
                tier = 'App Web'
            elif rest.startswith('kobo-gateway'):
                tier = 'Native macOS'
            else:
                tier = 'App'
        elif path.startswith(('common/api/kit/', 'kit/api')):
            tier = 'Kit'
        elif path.startswith(('common/api/', 'platform/api')):
            tier = 'Platform Go'
        elif path.startswith(('common/web/server/', 'platform/web')):
            tier = 'Platform Web'
        elif path.startswith(('common/web/ui/', 'web/')):
            tier = 'Shared Web'
        elif path.startswith('cmd/'):
            tier = 'Program'
        elif path.startswith(('infra/config/', 'config/')):
            tier = 'Config'
        elif path.startswith('infra/'):
            tier = 'Infra'
        elif path.startswith('docs/'):
            tier = 'Docs'
        elif path.startswith('.github/'):
            tier = 'CI'
        elif path.startswith('scripts/') or path == 'Makefile':
            tier = 'Scripts'
        else:
            tier = 'Root'
        syms = []
        imports = []
        if lang == 'Go' and text is not None:
            syms = parse_go_symbols(path, text)
            imports = parse_go_imports(text)
        elif lang in ('TypeScript','TSX') and text is not None:
            syms = parse_ts_symbols(path, text)
            imports = parse_ts_imports(text)
        elif lang == 'SQL' and text is not None:
            ts = parse_sql_tables(path, text)
            for name, tdata in ts.items():
                tables_all[name] = tdata
                if app:
                    if not any(x['name']==name for x in app_data[app]['tables']):
                        app_data[app]['tables'].append({'name': name, 'file': path})
        elif path.endswith('.md') and text is not None:
            syms = [{'name': re.sub(r'^#+\s*','',l.strip()), 'kind':'heading', 'line': i}
                    for i,l in enumerate(text.splitlines(),1) if re.match(r'^#{1,4}\s', l)]
        # mcp tools
        if path.startswith('apps/') and '/inbound/mcp/' in path and path.endswith('.go') and not path.endswith('_test.go') and text:
            mt = parse_mcp_tools(path, text)
            for tool in mt:
                mcp_all.append(tool)
                if app:
                    app_data[app]['api']['mcp'].append(tool)
        # app indexing
        if app:
            ad = app_data[app]
            if path.startswith(f'apps/{app}/api/migrations/') and path.endswith('.sql'):
                ad['migrations'].append(path)
            if path.startswith(f'apps/{app}/api/inbound/jobs/') and path.endswith('.go') and not path.endswith('_test.go'):
                ad['api']['jobs'].append(os.path.basename(path).removesuffix('.go'))
            if path.startswith(f'apps/{app}/api/') and path.endswith('_test.go'):
                ad['tests']['goFiles'] += 1
                ad['api']['tests'].append(path)
            if path.startswith(f'apps/{app}/api/internal/') and path.endswith('.go') and not path.endswith('_test.go'):
                pkg = os.path.dirname(path)
                if pkg not in ad['api']['packages']: ad['api']['packages'].append(pkg)
            if path.startswith(f'apps/{app}/web/'):
                if '/components/' in path and path.endswith('.tsx') and not path.endswith('.test.tsx'):
                    ad['web']['components'].append(path)
                if '/lib/' in path and path.endswith(('.ts','.tsx')) and not path.endswith('.test.ts'):
                    ad['web']['libs'].append(path)
                if path.endswith(('.test.ts','.test.tsx')):
                    ad['tests']['webFiles'] += 1
                    ad['web']['tests'].append(path)
                if path.startswith(f'apps/{app}/web/routes/'):
                    ad['web']['routes'].append(path)
            if path.startswith(f'docs/{app}/'):
                ad['docs'].append(path)
        f = {'path': path, 'name': os.path.basename(path), 'dir': os.path.dirname(path), 'lang': lang,
             'lines': lines, 'bytes': size, 'tier': tier, 'app': app,
             'generated': is_generated(path), 'test': ('_test.go' in path or '.test.' in path),
             'symbols': syms, 'imports': imports, 'tables': sorted(parse_sql_tables(path, text).keys()) if (lang=='SQL' and text) else []}
        files.append(f)
        file_by_path[path] = f
        for s in syms:
            symbols.append({'name': s['name'], 'kind': s.get('kind'), 'line': s['line'], 'path': path,
                            'lang': lang, 'app': app, 'exported': s.get('exported', False), 'test': bool(s.get('test'))})

    # pages
    for page in pages:
        file = page.get('file','')
        app = file.split('/')[1] if file.startswith('apps/') and len(file.split('/'))>2 else None
        entry = {'path': page.get('path'), 'file': file, 'app': app}
        if app in app_data:
            app_data[app]['routes'].append(entry)
            app_data[app]['pages'].append(page.get('path'))

    # docs titles/first lines
    for app in apps:
        app_data[app]['docs'] = sorted(p for p in tracked if p.startswith(f'docs/{app}/') and p.endswith('.md'))
    docs_files = [f for f in files if f['path'].startswith('docs/') and f['path'].endswith('.md')]
    docs_map = []
    for f in docs_files:
        text = read_text(f['path']) or ''
        first = next((l.lstrip('# ').strip() for l in text.splitlines() if l.startswith('#')), f['path'])
        docs_map.append({'path': f['path'], 'title': first, 'lines': f['lines']})
    # all markdown docs outside docs/
    other_docs = sorted(f['path'] for f in files if f['path'].endswith('.md') and not f['path'].startswith('docs/'))

    # network pairs
    for app in apps:
        if app in app_data:
            app_data[app]['pairs'] = sorted({p[1] if p[0]==app else p[0] for p in networks.get('pairs',[]) if app in p})

    # workflows
    workflows = []
    for path in sorted(p for p in tracked if p.startswith('.github/workflows/') and p.endswith(('.yml','.yaml'))):
        text = read_text(path) or ''
        try:
            doc = yaml.safe_load(text) or {}
        except Exception:
            doc = {}
        on = doc.get('on') or doc.get(True) or {}
        if isinstance(on, str): triggers = [on]
        elif isinstance(on, list): triggers = on
        elif isinstance(on, dict): triggers = list(on.keys())
        else: triggers = []
        jobs = []
        for jname, j in (doc.get('jobs') or {}).items():
            if not isinstance(j, dict): continue
            strategy = j.get('strategy') or {}
            matrix = strategy.get('matrix') if isinstance(strategy, dict) else None
            jobs.append({'id': jname, 'name': j.get('name', jname), 'runs_on': j.get('runs-on'),
                         'needs': j.get('needs') or [], 'if': j.get('if') or '',
                         'steps': len(j.get('steps') or []), 'uses': [s.get('uses') for s in j.get('steps',[]) if isinstance(s,dict) and s.get('uses')],
                         'matrix': matrix})
        workflows.append({'path': path, 'name': doc.get('name', os.path.basename(path)),
                          'triggers': triggers, 'jobs': jobs,
                          'lines': text.count('\n')+1,
                          'concurrency': doc.get('concurrency')})

    # Go module + packages overview
    go_mod = read_text('go.mod') or ''
    go_version = ''
    m = re.search(r'^go\s+(\S+)', go_mod, re.M)
    if m: go_version = m.group(1)
    # direct requires
    go_requires = []
    in_req = False
    for line in go_mod.splitlines():
        if line.startswith('require ('): in_req = True; continue
        if in_req and line.strip() == ')': in_req = False; continue
        if in_req:
            s=line.strip()
            if s and not s.startswith('//'):
                parts=s.split()
                if len(parts)>=2: go_requires.append({'module':parts[0],'version':parts[1]})
    # package.json workspaces summary
    pkg = json.load(open(os.path.join(ROOT,'package.json')))
    web_pkg = json.load(open(os.path.join(ROOT, pick('web/package.json', 'common/web/ui/package.json'))))
    # top-level dirs
    top_dirs = sorted({p.split('/')[0] for p in tracked if '/' in p})

    # Runtime graph
    nodes = [
      {'id':'cloudflare','label':'Cloudflare Edge','group':'Edge','kind':'edge','detail':'Tunnel *.xdoubleu.com → localhost:443; VPN *.xdoubleu.internal → 127.0.0.1; DNS, Access, WAF/cache rules','evidence':'infra/cloudflare/README.md','host':'cloudflare'},
      {'id':'github','label':'GitHub Actions','group':'Edge','kind':'ci','detail':'CI matrix, CodeQL, secret scan, image builds (GHCR), Kamal deploys on main','evidence':'.github/workflows/main.yml'},
      {'id':'hetzner','label':'Hetzner VPS','group':'Edge','kind':'host','detail':'One shared VPS; host OpenTofu, Docker engine, systemd, root-only secret files','evidence':'infra/main.tf'},
      {'id':'gateway','label':'agentgateway','group':'Access','kind':'gateway','detail':'Public TLS :443, Pocket ID sign-in, group authz, MCP federation on mcp.xdoubleu.com; only public entry','evidence':pick('infra/services/gateway/config.yaml')},
      {'id':'sidecar','label':'pocket-id-proxy','group':'Access','kind':'sidecar','detail':'Sidecar holding gateway-api client secret; forwards only admin user/session reads','evidence':pick('infra/runtime/pocket-id-proxy.env')},
      {'id':'pocketid','label':'Pocket ID','group':'Access','kind':'idp','detail':'People, passkeys, groups, app clients, device keys, MCP OAuth / CIMD clients, My apps','evidence':pick('infra/pocket-id/main.tf'),'host':'id.xdoubleu.com'},
      {'id':'tofu','label':'Pocket ID OpenTofu','group':'Access','kind':'iac','detail':'Groups/clients applied on merge; destructive for removed items; target internal apply + bootstrap script (#1716)','evidence':pick('infra/pocket-id/'),'card':'#1716'},
      {'id':'kamal','label':'kamal-proxy','group':'Access','kind':'proxy','detail':'Internal proxy picking healthy app container; Kamal current deploy; target controller replaces (#1715)','evidence':pick('config/deploy.app.yml', 'infra/config/deploy.app.yml'),'card':'#1715'},
      {'id':'postgres','label':'PostgreSQL 17','group':'Data','kind':'db','detail':'One Postgres container; one schema/database per app, own user; loopback + internal networks','evidence':pick('infra/README.md')},
      {'id':'r2','label':'Cloudflare R2','group':'Data','kind':'objectstore','detail':'Private buckets: books, pocket-id, open-webui, infra-state; per-bucket keys; serviced by apps only','evidence':pick('infra/README.md')},
      {'id':'prom','label':'Prometheus + Alertmanager','group':'Data','kind':'monitoring','detail':'Monitoring network; target auth on HTTP endpoints (#1712), Grafana internal (#1711)','evidence':pick('infra/prometheus.yml'),'card':'#1712'},
      {'id':'openwebui','label':'Open WebUI','group':'App','kind':'container','detail':'ai.xdoubleu.com; interactive chat front door; own network + Postgres alias open-webui-db; MCP client','evidence':pick('config/deploy.open-webui.yml', 'infra/config/deploy.open-webui.yml'),'host':'ai.xdoubleu.com'},
      {'id':'mcp','label':'mcp.xdoubleu.com','group':'Access','kind':'mcp','detail':'One MCP address; gateway fans out to per-app /mcp targets with per-app rights from mcp.json and Pocket ID consent','evidence':pick('infra/services/gateway/config.yaml')},
    ]
    for app in apps:
        ad = app_data[app]
        nodes.append({'id':f'app:{app}','label':app,'group':'App','kind':'app','app':app,
                      'detail':f"{len(ad['routes'])} pages · {len(ad['api']['endpoints'])} HTTP endpoints · {len(ad['api']['mcp'])} MCP tools · {len(ad['tables'])} tables · {len(ad['web']['components'])} components",
                      'evidence':f'docs/{app}/product.md', 'host':f'{app}.xdoubleu.com'})
    # external services
    ext = [
      ('resend','Resend','Outbound mail via Connections; newsletters inbound to feeds.xdoubleu.com/email/inbound'),
      ('github-api','GitHub API','Repo source, Actions, issues; Alerts issue signals via Connections token'),
      ('sentry-api','Sentry','Alerts issue signals; Connections token'),
      ('steam','Steam','Games library/achievements via Connections; refresh job'),
      ('tmdb','TMDB / JustWatch','Movies search, metadata and where-to-watch provider data'),
      ('unikat','UniCat / Hardcover / Wikidata','Books metadata, series and proposals'),
      ('openrouter','OpenRouter','Taste profile/recommendation LLM'),
      ('irail','iRail','Trains timetable/live data'),
      ('kobo-store','Kobo Store','Books proxy / library sync'),
    ]
    for id,label,detail in ext:
        nodes.append({'id':f'ext:{id}','label':label,'group':'External','kind':'external','detail':detail,'evidence':'docs/'})
    edges = [
      ('cloudflare','gateway','HTTPS :443'), ('github','hetzner','deploy over VPN SSH'), ('hetzner','gateway','hosts'),
      ('hetzner','kamal','hosts'), ('hetzner','pocketid','runtime Compose'), ('hetzner','postgres','Tofu-managed'),
      ('gateway','pocketid','OIDC sign-in / userinfo'), ('gateway','sidecar','admin user/session reads'),
      ('gateway','kamal','forwards app hostnames'), ('kamal','app:alerts',''), ('gateway','mcp','MCP host'),
      ('mcp','app:books','/mcp'), ('mcp','app:feeds','/mcp'), ('mcp','app:food','/mcp'), ('mcp','app:games','/mcp'),
      ('mcp','app:learningpaths','/mcp'), ('mcp','app:movies','/mcp'), ('mcp','app:taste','/mcp'),
      ('mcp','app:todos','/mcp'), ('mcp','app:trains','/mcp'),
      ('gateway','openwebui','pass-through'), ('openwebui','postgres','open-webui-db'),
    ]
    for app in apps:
        if app == 'alerts':
            continue
        edges.append(('kamal', f'app:{app}', ''))
        edges.append((f'app:{app}', 'postgres', f"schema {app}"))
    edges += [
      ('app:books','ext:r2','files'), ('app:books','ext:kobo-store','Kobo sync'),
      ('app:books','ext:unikat','metadata'),
      ('app:feeds','ext:resend','mail + inbound'), ('app:family','ext:resend','invite mail'),
      ('app:taste','ext:openrouter','LLM'), ('app:taste','ext:resend','new picks mail'),
      ('app:trains','ext:irail','timetable'),
      ('app:movies','ext:tmdb','search + providers'),
      ('app:connections','ext:github-api','OAuth + API'), ('app:connections','ext:sentry-api','OAuth + API'),
      ('app:connections','ext:steam','OpenID'), ('app:connections','ext:resend','mail'),
      ('app:alerts','ext:github-api','signals via token'), ('app:alerts','ext:sentry-api','signals via token'),
      ('app:alerts','postgres','schema alerts'),
    ]
    # Add network pairs
    pair_seen=set()
    for pair in networks.get('pairs',[]):
        if len(pair)==2:
            a,b = pair
            edges.append((f'app:{a}', f'app:{b}', 'pair network'))
    # external/internal target edges
    edges.append(('prom','app:alerts','scrape metrics'))
    edges.append(('github','tofu','apply Pocket ID'))
    graph = {'nodes':nodes, 'edges':[{'from':a,'to':b,'label':l} for a,b,l in edges if not l or True],
             'groups':['Edge','Access','App','Data','External']}
    # target notes
    target_cards = [
      {'number':1710,'title':'Food: remove store and category ordering from the shopping list','area':'Food'},
      {'number':1711,'title':'Platform: internal apps and Grafana on private hostnames','area':'Platform'},
      {'number':1712,'title':'Platform: authenticate Prometheus and Alertmanager HTTP endpoints','area':'Platform'},
      {'number':1713,'title':'Deploy: move secrets to Infisical','area':'Deploy'},
      {'number':1714,'title':'Deploy: private Zot registry on the server','area':'Deploy'},
      {'number':1715,'title':'Deploy: host controller replaces Kamal and kamal-proxy','area':'Deploy'},
      {'number':1716,'title':'Pocket ID: apply from repo internally with bootstrap script','area':'Pocket ID'},
      {'number':1717,'title':'Engineering: local security analysis before CodeQL','area':'Engineering'},
      {'number':1718,'title':'Books: serve Kobo Gateway appcast and downloads from platform storage','area':'Books'},
      {'number':1719,'title':'Family: show member display names from Pocket ID userinfo','area':'Family'},
      {'number':1720,'title':'Offline: shared shell supports offline writes with sync/outbox','area':'Offline'},
      {'number':1721,'title':'Alerts: make Alerts a headless service with checked-in rules','area':'Alerts'},
      {'number':1722,'title':'Alerts: per-item board cards that open and close with the item','area':'Alerts'},
    ]
    mcp_all.sort(key=lambda t: (t['file'], t['line'], t['name'], t['access']))
    # Summary stats
    by_lang=defaultdict(lambda: {'files':0,'lines':0})
    for f in files:
        by_lang[f['lang']]['files']+=1; by_lang[f['lang']]['lines']+=f['lines']
    stats = {
      'commit': commit, 'short': short, 'commitDate': commit_date, 'subject': subject,
      'files': len(files), 'lines': sum(f['lines'] for f in files),
      'apps': len(apps), 'appList': apps,
      'languages': sorted([{'lang':k,'files':v['files'],'lines':v['lines']} for k,v in by_lang.items()], key=lambda x:(-x['lines'], x['lang'])),
      'goVersion': go_version, 'goRequires': len(go_requires), 'goModules': go_requires,
      'nodeVersion': (pkg.get('engines') or {}).get('node',''),
      'npmWorkspaces': pkg.get('workspaces', []), 'webDeps': sorted((web_pkg.get('dependencies') or {}).keys()),
      'topDirs': top_dirs, 'docsFiles': len(docs_map), 'workflowFiles': len(workflows),
      'testFiles': sum(1 for f in files if f['test']), 'generatedFiles': sum(1 for f in files if f['generated']),
      'largestFiles': sorted([{'path':f['path'],'lines':f['lines'],'lang':f['lang']} for f in files if not f['test']], key=lambda x:(-x['lines'], x['path']))[:25],
      'largestTests': sorted([{'path':f['path'],'lines':f['lines']} for f in files if f['test']], key=lambda x:(-x['lines'], x['path']))[:15],
      'tableCount': len(tables_all), 'endpointCount': sum(len(v) for v in openapi_endpoints.values()),
      'mcpToolCount': len(mcp_all), 'pageCount': len(pages), 'symbolCount': len(symbols),
      'externalConnections': {app: access.get(app,{}).get('connections',[]) for app in apps if access.get(app,{}).get('connections')},
      'needs': {app: access.get(app,{}).get('needs',[]) for app in apps if access.get(app,{}).get('needs')},
      'pairs': sorted(networks.get('pairs', [])), 'pocketIdApps': sorted(networks.get('pocket_id_apps', [])),
      'metricsApps': sorted(networks.get('metrics_apps', [])), 'proxyContainer': networks.get('proxy_container'),
      'openCards': target_cards,
    }
    for ad in app_data.values():
        ad['api']['jobs'] = sorted(ad['api']['jobs'])
        ad['api']['packages'] = sorted(ad['api']['packages'])
        ad['api']['tests'] = sorted(ad['api']['tests'])
        ad['web']['components'] = sorted(ad['web']['components'])
        ad['web']['libs'] = sorted(ad['web']['libs'])
        ad['web']['routes'] = sorted(ad['web']['routes'])
        ad['web']['tests'] = sorted(ad['web']['tests'])
        ad['migrations'] = sorted(ad['migrations'])
        ad['docs'] = sorted(ad['docs'])
        ad['tables'] = sorted(ad['tables'], key=lambda t: t['name'])
    # app-level route counts etc.
    for app in apps:
        ad=app_data[app]
        ad['stats']={'files':sum(1 for f in files if f['app']==app),
                     'lines':sum(f['lines'] for f in files if f['app']==app),
                     'routes':len(ad['routes']),'endpoints':len(ad['api']['endpoints']),
                     'mcpTools':len(ad['api']['mcp']),'tables':len(ad['tables']),
                     'components':len(ad['web']['components']),'testsGo':ad['tests']['goFiles'],'testsWeb':ad['tests']['webFiles']}
    core = {
      'stats': stats, 'graph': graph, 'apps': [app_data[a] for a in apps],
      'files': files, 'symbols': symbols, 'docs': docs_map, 'otherDocs': other_docs,
      'tables': [{'name':k, **{kk:vv for kk,vv in v.items() if kk!='name'}} for k,v in sorted(tables_all.items())],
      'mcpTools': mcp_all, 'endpoints': [ep for app in apps for ep in openapi_endpoints[app]],
      'workflows': workflows,
    }
    canonical = json.dumps(core, sort_keys=True, separators=(',', ':'), ensure_ascii=False).encode('utf-8')
    try:
        remote = run(['git', 'remote', 'get-url', 'origin'])
        m = re.search(r'github\.com[:/]([^/]+/[^/.]+?)(?:\.git)?$', remote)
        repo_slug = m.group(1) if m else 'xdoubleu/tools.xdoubleu.com'
    except Exception:
        repo_slug = 'xdoubleu/tools.xdoubleu.com'
    data = {
      'meta': {
        'schemaVersion': 1, 'contentHash': hashlib.sha256(canonical).hexdigest(),
        'repo': repo_slug, 'commit': commit, 'short': short,
        'commitDate': commit_date, 'subject': subject,
      },
      **core,
    }
    os.makedirs(OUT, exist_ok=True)
    with open(os.path.join(OUT, 'architecture-data.json'), 'w') as fh:
        json.dump(data, fh, indent=1)
    # Mermaid runtime graph
    lines=['graph LR']
    for n in nodes:
        nid=n['id'].replace(':','_').replace('-','_')
        label=n['label'].replace('"','')
        shape = f'{nid}["{label}"]' if n['kind'] not in ('db','objectstore') else f'{nid}[("{label}")]'
        lines.append('  '+shape)
    for e in graph['edges']:
        a=e['from'].replace(':','_').replace('-','_'); b=e['to'].replace(':','_').replace('-','_')
        lab=("|"+e['label']+"|") if e['label'] else ''
        lines.append(f'  {a} -->{lab} {b}')
    open(os.path.join(OUT,'architecture.mmd'),'w').write('\n'.join(lines)+'\n')
    # Self-contained HTML; artifacts are whatever reports sit next to the output dir.
    titles = {
      'index.html':'Morning dashboard (start here)',
      'decisions.md':'All owner decisions',
      'full-report.md':'Full work-left report with spikes',
      'offline-spike.md':'Offline writes/outbox spike',
      'docs-audit.md':'Docs audit',
      'access-audit.md':'Access audit',
      'recovery-audit.md':'Recovery audit',
      'test-audit.md':'Test audit',
      'ci-cd-audit.md':'CI/CD audit',
      'architecture-audit.md':'Architecture audit',
      'code-structure-audit.md':'Code structure audit',
      'load-cost-goals.md':'Load, cost and goals',
      'cleanup-proposals.md':'Cleanup proposals',
      'repo-structure-review.md':'Repo name, visibility and splitting',
      'river-spike.md':'River job-queue spike',
      'web-research.md':'Web research notes',
      'outcomes.md':'Morning outcomes',
    }
    artifacts=[]
    if os.path.exists(os.path.join(OUT, 'index.html')):
        artifacts.append({'file':'index.html','title':titles['index.html']})
    for fn in sorted(os.listdir(OUT)):
        if fn.endswith('.md'):
            artifacts.append({'file':fn,'title':titles.get(fn, fn.replace('.md','').replace('-',' ').title())})
    data['meta']['artifacts']=artifacts
    template = open(os.path.join(SCRIPT_DIR, 'architecture_overview_template.html')).read()
    raw = json.dumps(data, separators=(',', ':')).replace('</', '<\\/')
    html = template.replace('__DATA__', raw)
    with open(os.path.join(OUT, 'architecture.html'), 'w') as fh:
        fh.write(html)
    print('wrote', len(files), 'files,', len(symbols), 'symbols,', len(tables_all), 'tables,', len(mcp_all), 'mcp tools,', len(workflows), 'workflows')
    print('output', OUT, 'data bytes', os.path.getsize(os.path.join(OUT, 'architecture-data.json')), 'html bytes', len(html))

if __name__ == '__main__':
    main()
