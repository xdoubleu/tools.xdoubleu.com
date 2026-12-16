#!/usr/bin/env node
/**
 * Measures horizontal overflow and tap-target geometry at a real mobile
 * viewport for the given routes; used by the `mobile-review` skill.
 *
 * Usage: npm run mobile:audit -- /trains /books [--base-url ...] [--json] [--expand]
 * --expand opens <details> and aria-expanded=false toggles first, so collapsed
 * groups are measured too.
 */
import { existsSync, readdirSync } from 'node:fs'
import { join } from 'node:path'
import { chromium, devices } from '@playwright/test'

const MIN_TAP_PX = 44 // Apple HIG / WCAG 2.2 AAA target size.
const MIN_TAP_GAP_PX = 8
const MIN_INPUT_FONT_PX = 16 // Below this, iOS Safari zooms on focus.
const OVERFLOW_TOLERANCE_PX = 1 // Sub-pixel layout rounding is not a finding.
const NETWORK_SETTLE_MS = 5000 // Max wait for network idle before measuring.
const MAX_CLS = 0.1 // Core Web Vitals "good" threshold.

function parseArgs(argv) {
  const paths = []
  const opts = {
    baseUrl: process.env.MOBILE_AUDIT_BASE_URL ?? 'http://localhost:3000',
    storageState: undefined,
    width: 375,
    height: 667,
    themes: ['light', 'dark'],
    json: false,
    expand: false
  }
  for (let i = 0; i < argv.length; i++) {
    const arg = argv[i]
    if (arg === '--json') opts.json = true
    else if (arg === '--expand') opts.expand = true
    else if (arg === '--base-url') opts.baseUrl = argv[++i]
    else if (arg === '--storage-state') opts.storageState = argv[++i]
    else if (arg === '--width') opts.width = Number(argv[++i])
    else if (arg === '--height') opts.height = Number(argv[++i])
    else if (arg === '--theme') opts.themes = [argv[++i]]
    else if (arg.startsWith('-')) throw new Error(`unknown flag: ${arg}`)
    else paths.push(arg)
  }
  if (paths.length === 0) {
    throw new Error(
      'no routes given — e.g. npm run mobile:audit -- /trains /books'
    )
  }
  return { paths, opts }
}

/** Runs in the page. Returns findings for one route at one theme. */
/* eslint-disable no-undef -- the body below is serialized and runs in the page, not in Node. */
function collect({ minTap, minGap, minInputFont, tolerance }) {
  const label = (el) => {
    const id = el.id ? `#${el.id}` : ''
    const cls =
      typeof el.className === 'string' && el.className
        ? `.${el.className.trim().split(/\s+/).slice(0, 3).join('.')}`
        : ''
    const text = (el.textContent ?? '').trim().replace(/\s+/g, ' ').slice(0, 40)
    return `${el.tagName.toLowerCase()}${id}${cls}${text ? ` — "${text}"` : ''}`
  }
  const visible = (el) => {
    const r = el.getBoundingClientRect()
    if (r.width === 0 || r.height === 0) return false
    const s = getComputedStyle(el)
    return (
      s.visibility !== 'hidden' && s.display !== 'none' && s.opacity !== '0'
    )
  }

  const viewportWidth = document.documentElement.clientWidth
  const findings = []

  // Without it the page lays out at ~980px, invalidating everything else.
  // Pinch-zoom is disabled on purpose (docs/convention-ui-standards.md).
  if (!document.querySelector('meta[name="viewport"]')) {
    findings.push({
      severity: 'broken',
      kind: 'no-viewport-meta',
      detail: `no <meta name="viewport"> — the page lays out at ${viewportWidth}px and is scaled down to fit, so all text and targets render tiny`,
      elements: []
    })
  }

  // Report only the outermost offenders.
  const scrollWidth = document.documentElement.scrollWidth
  if (scrollWidth > viewportWidth + tolerance) {
    const wide = [...document.querySelectorAll('body *')].filter((el) => {
      if (!visible(el)) return false
      const r = el.getBoundingClientRect()
      return r.right > viewportWidth + tolerance || r.left < -tolerance
    })
    const outermost = wide.filter((el) => !wide.some((o) => o !== el && o.contains(el)))
    findings.push({
      severity: 'broken',
      kind: 'horizontal-overflow',
      detail: `page scrolls sideways: content is ${Math.round(scrollWidth)}px wide in a ${viewportWidth}px viewport`,
      elements: outermost.slice(0, 8).map((el) => {
        const r = el.getBoundingClientRect()
        return `${label(el)} (${Math.round(r.width)}px wide, right edge at ${Math.round(r.right)}px)`
      })
    })
  }

  const targets = [
    ...document.querySelectorAll(
      'a[href], button, input, select, textarea, summary, [role="button"], [role="link"], [role="tab"], [role="checkbox"], [role="switch"], [tabindex]:not([tabindex="-1"])'
    )
  ].filter(
    (el) => visible(el) && el.type !== 'hidden' && !el.disabled
  )

  // A labelled checkbox/radio's real tap target is its label.
  const labelFor = (el) => {
    if (el.tagName !== 'INPUT' || (el.type !== 'checkbox' && el.type !== 'radio')) return null
    return (el.id && document.querySelector(`label[for="${CSS.escape(el.id)}"]`)) || el.closest('label')
  }

  const small = targets
    .map((el) => ({ el, r: el.getBoundingClientRect() }))
    // A link inside a larger tappable card is fine — the card is the target.
    .filter(({ el, r }) => {
      if (r.width >= minTap && r.height >= minTap) return false
      const bigEnoughAncestor = targets.some((o) => {
        if (o === el || !o.contains(el)) return false
        const or = o.getBoundingClientRect()
        return or.width >= minTap && or.height >= minTap
      })
      if (bigEnoughAncestor) return false
      const label = labelFor(el)
      if (label) {
        const lr = label.getBoundingClientRect()
        if (lr.width >= minTap && lr.height >= minTap) return false
      }
      return true
    })
  if (small.length > 0) {
    findings.push({
      severity: 'degraded',
      kind: 'small-tap-target',
      detail: `${small.length} tappable element(s) smaller than ${minTap}×${minTap}px`,
      elements: small
        .slice(0, 12)
        .map(({ el, r }) => `${label(el)} (${Math.round(r.width)}×${Math.round(r.height)}px)`)
    })
  }

  // The fixed or sticky layer a target sits in; content scrolls past those, so it is never crowded by them.
  const layer = (el) => {
    for (let n = el; n; n = n.parentElement) {
      const { position } = getComputedStyle(n)
      if (position === 'fixed' || position === 'sticky') return n
    }
    return null
  }
  const crowded = []
  const boxes = targets.map((el) => ({ el, r: el.getBoundingClientRect(), layer: layer(el) }))
  for (let i = 0; i < boxes.length; i++) {
    for (let j = i + 1; j < boxes.length; j++) {
      const a = boxes[i]
      const b = boxes[j]
      if (a.el.contains(b.el) || b.el.contains(a.el)) continue
      if (a.layer !== b.layer) continue
      const dx = Math.max(0, Math.max(a.r.left - b.r.right, b.r.left - a.r.right))
      const dy = Math.max(0, Math.max(a.r.top - b.r.bottom, b.r.top - a.r.bottom))
      if (dx === 0 && dy === 0) continue // overlapping/nested layouts, not a gap
      const gap = dx === 0 ? dy : dy === 0 ? dx : Math.hypot(dx, dy)
      if (gap < minGap) crowded.push(`${label(a.el)} ↔ ${label(b.el)} (${Math.round(gap)}px apart)`)
    }
  }
  if (crowded.length > 0) {
    findings.push({
      severity: 'degraded',
      kind: 'crowded-tap-targets',
      detail: `${crowded.length} pair(s) of tap targets closer than ${minGap}px`,
      elements: crowded.slice(0, 8)
    })
  }

  const zoomers = [...document.querySelectorAll('input, select, textarea')]
    .filter((el) => visible(el) && parseFloat(getComputedStyle(el).fontSize) < minInputFont)
    .map((el) => `${label(el)} (${getComputedStyle(el).fontSize})`)
  if (zoomers.length > 0) {
    findings.push({
      severity: 'degraded',
      kind: 'ios-focus-zoom',
      detail: `${zoomers.length} field(s) render below ${minInputFont}px, so iOS Safari zooms in on focus and does not zoom back`,
      elements: zoomers.slice(0, 8)
    })
  }

  return findings
}
/* eslint-enable no-undef */

const { paths, opts } = parseArgs(process.argv.slice(2))
// Set CHROMIUM_EXECUTABLE_PATH to use a non-Playwright Chromium. When the npm
// Playwright's own build is missing, fall back to the Chromium in
// PLAYWRIGHT_BROWSERS_PATH (the nix devShell's, which can be another revision).
function pinnedChromium() {
  const root = process.env.PLAYWRIGHT_BROWSERS_PATH
  if (!root || !existsSync(root)) return undefined
  for (const dir of readdirSync(root).filter((d) => /^chromium-\d+$/.test(d))) {
    for (const sub of ['chrome-linux64/chrome', 'chrome-linux/chrome']) {
      const exe = join(root, dir, sub)
      if (existsSync(exe)) return exe
    }
  }
  return undefined
}
const launchWith = (executablePath) => chromium.launch({ executablePath })
let browser
try {
  const explicit = process.env.CHROMIUM_EXECUTABLE_PATH || undefined
  try {
    browser = await launchWith(explicit)
  } catch (err) {
    const fallback = explicit ? undefined : pinnedChromium()
    if (!fallback) throw err
    browser = await launchWith(fallback)
  }
} catch (err) {
  console.error(
    `could not launch Chromium: ${err.message}\n` +
      'Run `npx playwright install chromium` from web/, or set ' +
      'CHROMIUM_EXECUTABLE_PATH to an existing Chromium binary.'
  )
  process.exit(1)
}
const context = await browser.newContext({
  ...devices['iPhone SE'],
  viewport: { width: opts.width, height: opts.height },
  storageState: opts.storageState
})

const results = []
for (const theme of opts.themes) {
  // eslint-disable-next-line no-undef -- runs in the page; mirrors THEME_KEY in lib/theme.ts.
  await context.addInitScript((t) => localStorage.setItem('theme', t), theme)
  for (const path of paths) {
    const url = new URL(path, opts.baseUrl).toString()
    const page = await context.newPage()
    // Record layout shifts from the first paint; read after the page settles.
    await page.addInitScript(() => {
      /* eslint-disable no-undef -- runs in the page. */
      window.__shifts = []
      new PerformanceObserver((list) => {
        for (const e of list.getEntries()) {
          if (e.hadRecentInput) continue
          const node = e.sources?.[0]?.node
          window.__shifts.push({
            value: e.value,
            node: node?.nodeType === 1 ? node.tagName.toLowerCase() : ''
          })
        }
      }).observe({ type: 'layout-shift', buffered: true })
      /* eslint-enable no-undef */
    })
    // A page whose calls fail is measured in its error state, which proves little.
    const failedCalls = new Set()
    page.on('response', (r) => {
      const type = r.request().resourceType()
      if (r.status() >= 400 && (type === 'fetch' || type === 'xhr')) {
        failedCalls.add(`HTTP ${r.status()} ${new URL(r.url()).pathname}`)
      }
    })
    try {
      const response = await page.goto(url, { waitUntil: 'load' })
      // Under `npm run dev` without the API, retried calls keep the network
      // busy forever; measure anyway once the settle window passes.
      await page
        .waitForLoadState('networkidle', { timeout: NETWORK_SETTLE_MS })
        .catch(() => {})
      if (opts.expand) {
        await page.evaluate(() => {
          // eslint-disable-next-line no-undef -- runs in the page.
          document.querySelectorAll('details:not([open])').forEach((d) => {
            d.open = true
          })
          // eslint-disable-next-line no-undef -- runs in the page.
          document
            .querySelectorAll('[aria-expanded="false"]')
            .forEach((el) => el.click())
        })
        await page.waitForTimeout(300)
      }
      const status = response?.status() ?? 0
      if (status >= 400) {
        results.push({ path, theme, error: `HTTP ${status}` })
        continue
      }
      const findings = await page.evaluate(collect, {
        minTap: MIN_TAP_PX,
        minGap: MIN_TAP_GAP_PX,
        minInputFont: MIN_INPUT_FONT_PX,
        tolerance: OVERFLOW_TOLERANCE_PX
      })
      const shifts = await page.evaluate(() => window.__shifts ?? []) // eslint-disable-line no-undef
      const cls = shifts.reduce((sum, e) => sum + e.value, 0)
      if (cls > MAX_CLS) {
        const worst = [...shifts].sort((a, b) => b.value - a.value).slice(0, 5)
        findings.push({
          severity: 'degraded',
          kind: 'layout-shift',
          detail: `content moved ${shifts.length} time(s) while loading (CLS ${cls.toFixed(3)}, limit ${MAX_CLS}); reserve the final size with a skeleton`,
          elements: worst.map((e) => `${e.node || 'unknown'} (${e.value.toFixed(3)})`)
        })
      }
      if (failedCalls.size > 0) {
        findings.push({
          severity: 'degraded',
          kind: 'failed-requests',
          detail: `${failedCalls.size} API call(s) failed, so this is the page's error state, not its content`,
          elements: [...failedCalls].slice(0, 8)
        })
      }
      results.push({ path, theme, findings })
    } catch (err) {
      results.push({ path, theme, error: err.message })
    } finally {
      await page.close()
    }
  }
}
await browser.close()

if (opts.json) {
  console.log(JSON.stringify(results, null, 2))
} else {
  for (const { path, theme, findings, error } of results) {
    const head = `${path}  [${theme}, ${opts.width}×${opts.height}]`
    if (error) {
      console.log(`\n${head}\n  could not audit: ${error}`)
      continue
    }
    if (findings.length === 0) {
      console.log(`\n${head}\n  no measurable mobile issues`)
      continue
    }
    console.log(`\n${head}`)
    for (const f of findings) {
      console.log(`  [${f.severity}] ${f.kind}: ${f.detail}`)
      for (const el of f.elements) console.log(`      ${el}`)
    }
  }
  console.log('')
}

const broken = results.some((r) => r.findings?.some((f) => f.severity === 'broken'))
const failed = results.some((r) => r.error)
process.exit(broken || failed ? 1 : 0)
