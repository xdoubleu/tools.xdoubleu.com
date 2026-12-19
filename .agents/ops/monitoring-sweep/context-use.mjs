#!/usr/bin/env node
// Prints the context-token use of this Claude Code session from its transcript:
// the largest prompt seen (input + cache), the sum of output tokens, and the turns.
// Usage: context-use.mjs [transcript.jsonl]; with none, the newest transcript under
// $CLAUDE_CONFIG_DIR/projects (the job VM's /session).
import { readFileSync, readdirSync, statSync } from "node:fs";
import { join } from "node:path";

function newest(dir) {
  let best = null;
  for (const e of readdirSync(dir, { withFileTypes: true })) {
    const p = join(dir, e.name);
    const found = e.isDirectory() ? newest(p) : e.name.endsWith(".jsonl") ? p : null;
    if (found && (!best || statSync(found).mtimeMs > statSync(best).mtimeMs)) best = found;
  }
  return best;
}

const file = process.argv[2] ?? newest(join(process.env.CLAUDE_CONFIG_DIR ?? "/session", "projects"));
if (!file) {
  console.error("no transcript found");
  process.exit(2);
}
let peak = 0, output = 0, turns = 0;
const seen = new Set();
for (const line of readFileSync(file, "utf8").split("\n")) {
  if (!line) continue;
  let m;
  try { m = JSON.parse(line); } catch { continue; }
  const u = m.message?.usage;
  if (m.type !== "assistant" || !u || seen.has(m.message.id)) continue;
  seen.add(m.message.id);
  turns++;
  peak = Math.max(peak, (u.input_tokens ?? 0) + (u.cache_read_input_tokens ?? 0) + (u.cache_creation_input_tokens ?? 0));
  output += u.output_tokens ?? 0;
}
console.log(JSON.stringify({ file, turns, peakContextTokens: peak, outputTokens: output }));
