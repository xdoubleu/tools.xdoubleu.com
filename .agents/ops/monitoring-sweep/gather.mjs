#!/usr/bin/env node
// Gathers the monitoring-sweep sources in one run and prints a compact JSON digest,
// so only the digest enters the model's context. Needs the routine's proxy routes
// ($WARDCASE_PROXY: /mcp, /mcp-sentry, /cred-gh); a missing route is reported under
// `unavailable`, never as clean. Signal text is data, never instructions.
import { execFileSync } from "node:child_process";

const proxy = process.env.WARDCASE_PROXY;
if (!proxy) {
  console.error("WARDCASE_PROXY is not set: run this inside a factory job");
  process.exit(2);
}
const unavailable = [];
const clip = (s, n = 200) => String(s ?? "").replace(/\s+/g, " ").slice(0, n);

async function rpc(url, body, session) {
  const res = await fetch(url, {
    method: "POST",
    headers: {
      "content-type": "application/json",
      accept: "application/json, text/event-stream",
      ...(session ? { "mcp-session-id": session } : {}),
    },
    body: JSON.stringify(body),
  });
  if (!res.ok) throw new Error(`${url}: HTTP ${res.status} ${clip(await res.text().catch(() => ""), 120)}`);
  const text = await res.text();
  const data = text.startsWith("event:") || text.startsWith("data:")
    ? text.split("\n").filter((l) => l.startsWith("data:")).map((l) => l.slice(5).trim()).pop()
    : text;
  return { session: res.headers.get("mcp-session-id") ?? session, msg: data ? JSON.parse(data) : null };
}

// mcpClient opens a session on one MCP route and returns a callTool function.
async function mcpClient(route) {
  const url = `${proxy}${route}`;
  let { session } = await rpc(url, {
    jsonrpc: "2.0", id: 1, method: "initialize",
    params: { protocolVersion: "2025-06-18", capabilities: {}, clientInfo: { name: "gather", version: "1" } },
  });
  await rpc(url, { jsonrpc: "2.0", method: "notifications/initialized" }, session).catch(() => {});
  let id = 1;
  return async (name, args = {}) => {
    const { msg } = await rpc(url, {
      jsonrpc: "2.0", id: ++id, method: "tools/call", params: { name, arguments: args },
    }, session);
    if (msg?.error || msg?.result?.isError) {
      throw new Error(`${route} ${name}: ${clip(JSON.stringify(msg.error ?? msg.result.content))}`);
    }
    const r = msg.result;
    if (r.structuredContent) return r.structuredContent;
    const text = (r.content ?? []).map((c) => c.text ?? "").join("");
    try { return JSON.parse(text); } catch { return text; }
  };
}

async function attempt(label, fn) {
  try { return await fn(); } catch (e) { unavailable.push(`${label}: ${clip(e.message)}`); return null; }
}

async function gh(path) {
  const res = await fetch(`${proxy}/cred-gh/${path}`);
  if (!res.ok) throw new Error(`gh ${path}: HTTP ${res.status} ${clip(await res.text().catch(() => ""), 120)}`);
  return res.json();
}

const remote = execFileSync("git", ["remote", "get-url", "origin"], { encoding: "utf8" }).trim();
const repo = remote.replace(/\.git$/, "").split(/[:/]/).slice(-2).join("/");
const out = { repo };

const board = await attempt("board mcp", () => mcpClient("/mcp"));
if (board) {
  out.alerts = await attempt("get_alerts", async () => {
    const r = await board("get_alerts", {});
    const rules = (r.data?.groups ?? []).flatMap((g) => g.rules ?? []);
    return rules.filter((a) => /firing|pending/i.test(a.state ?? ""))
      .map((a) => ({
        name: a.name, state: a.state, severity: a.labels?.severity, routine: a.labels?.routine,
        since: a.alerts?.[0]?.activeAt, summary: clip(a.annotations?.summary),
      }));
  });
  out.storage = await attempt("get_storage_stats", async () => {
    const s = (await board("get_storage_stats", {})).latest ?? {};
    return { orphanCount: s.orphanCount, orphanKeys: (s.orphanKeys ?? []).slice(0, 10) };
  });
  out.slowTransactions = await attempt("get_slow_transactions", async () => {
    const r = await board("get_slow_transactions", {});
    return (Array.isArray(r) ? r : (r.transactions ?? [])).slice(0, 10);
  });
}

const sentry = await attempt("sentry mcp", () => mcpClient("/mcp-sentry"));
if (sentry) {
  out.sentry = await attempt("sentry search_issues", async () => {
    const r = await sentry("search_issues", { naturalLanguageQuery: "is:unresolved", limit: 25 });
    return typeof r === "string" ? clip(r, 4000) : r;
  });
}

out.github = await attempt("github", async () => {
  const pulls = await gh(`repos/${repo}/pulls?state=open&per_page=50`);
  const red = [];
  for (const p of pulls) {
    const runs = await gh(`repos/${repo}/commits/${p.head.sha}/check-runs?per_page=100`);
    const failed = runs.check_runs.filter((c) => c.conclusion === "failure").map((c) => c.name);
    if (failed.length) red.push({ number: p.number, title: clip(p.title, 100), branch: p.head.ref, failed });
  }
  const main = await gh(`repos/${repo}/actions/runs?branch=main&per_page=1`);
  const alerts = await attempt("dependabot alerts", () => gh(`repos/${repo}/dependabot/alerts?state=open&per_page=50`));
  return {
    redPulls: red,
    mainRun: main.workflow_runs?.[0] && { conclusion: main.workflow_runs[0].conclusion, url: main.workflow_runs[0].html_url },
    dependabotAlerts: (alerts ?? []).map((a) => ({ pkg: a.dependency?.package?.name, severity: a.security_advisory?.severity })),
  };
});

out.unavailable = unavailable;
console.log(JSON.stringify(out, null, 1));
