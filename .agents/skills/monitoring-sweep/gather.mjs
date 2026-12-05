// Gather step of monitoring-sweep as one script: prints a compact summary.
// Usage: node gather.mjs <owner/repo>... (needs $WARDCASE_PROXY)
const proxy = process.env.WARDCASE_PROXY;
const repos = process.argv.slice(2);

let id = 0;
async function call(route, tool, args = {}) {
  const res = await fetch(`${proxy}/${route}`, {
    method: "POST",
    headers: { "content-type": "application/json", accept: "application/json, text/event-stream" },
    body: JSON.stringify({ jsonrpc: "2.0", id: ++id, method: "tools/call", params: { name: tool, arguments: args } }),
  });
  const text = await res.text();
  const data = text.split("\n").find((l) => l.startsWith("data:"))?.slice(5) ?? text;
  const out = JSON.parse(data);
  if (out.error) throw new Error(`${route} ${tool}: ${out.error.message}`);
  const content = out.result.structuredContent ?? out.result.content?.map((c) => c.text).join("") ?? "";
  try {
    return typeof content === "string" ? JSON.parse(content) : content;
  } catch {
    return content;
  }
}

// A failing source is reported, never silently dropped.
const safe = (name, p) => p.catch((e) => ({ error: `${name}: ${e.message}` }));
const list = (v) => (Array.isArray(v) ? v : (v?.items ?? v?.alerts ?? v?.issues ?? []));
const pick = (o, keys) => Object.fromEntries(keys.filter((k) => o?.[k] !== undefined).map((k) => [k, o[k]]));

const [grafana, sentry, ...perRepo] = await Promise.all([
  safe("grafana", call("mcp", "get_grafana_alerts")),
  safe("sentry", call("mcp-sentry", "search_issues", { query: "is:unresolved" })),
  ...repos.map(async (repo) => {
    const [owner, name] = repo.split("/");
    const [prs, runs, dependabot] = await Promise.all([
      safe("prs", call("mcp-github", "list_pull_requests", { owner, repo: name, state: "open" })),
      safe("runs", call("mcp-github", "list_workflow_runs", { owner, repo: name, branch: "main", per_page: 1 })),
      safe("dependabot", call("mcp-github", "list_dependabot_alerts", { owner, repo: name, state: "open" })),
    ]);
    return { repo, prs, runs, dependabot };
  }),
]);

const failing = (c) => ["FAILURE", "ERROR", "failure", "error"].includes(c?.conclusion ?? c?.state);
const summary = {
  grafana: grafana.error ?? list(grafana).filter((a) => /alerting/i.test(a.state ?? "")).map((a) => pick(a, ["name", "state", "labels"])),
  sentry: sentry.error ?? list(sentry).map((i) => pick(i, ["shortId", "title", "project", "level", "count", "lastSeen"])),
  repos: perRepo.map((r) => ({
    repo: r.repo,
    redPRs: r.prs.error ?? list(r.prs)
      .filter((p) => (p.statusCheckRollup ?? p.checks ?? []).some(failing) || p.mergeable_state === "dirty")
      .map((p) => pick(p, ["number", "title", "head", "mergeable_state"])),
    mainRun: r.runs.error ?? pick(list(r.runs.workflow_runs ?? r.runs)[0], ["name", "conclusion", "html_url"]),
    security: r.dependabot.error ?? list(r.dependabot).map((a) => ({ number: a.number, severity: a.security_advisory?.severity, pkg: a.dependency?.package?.name, fixed: a.security_vulnerability?.first_patched_version?.identifier })),
  })),
};
console.log(JSON.stringify(summary, null, 1));
