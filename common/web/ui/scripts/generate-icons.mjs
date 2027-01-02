// Renders the PNG icons from the SVG artwork: the suite icons from public/icon.svg,
// and each app's home-screen and manifest icons from its own web/icon.svg. Writes the
// content versions the page server puts on the icon URLs and copies the artwork list
// the api serves per-app manifests from. Output is gitignored; every build and dev
// server regenerates it.
import { createHash } from 'node:crypto'
import { copyFile, mkdir, readdir, readFile, writeFile } from 'node:fs/promises'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import sharp from 'sharp'

const repoDir = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../../../..')
const webDir = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..')
const publicDir = path.join(webDir, 'public')
const iconsDir = path.join(publicDir, 'icons')
const appsDir = path.join(repoDir, 'apps')

async function render(svgFile, outFile, size) {
  const svg = await readFile(svgFile)
  await writeFile(outFile, await sharp(svg, { density: 384 }).resize(size, size).png().toBuffer())
  return createHash('sha256').update(svg).digest('hex').slice(0, 10)
}

const versions = {}
const suiteSvg = path.join(publicDir, 'icon.svg')
versions.apps = await render(suiteSvg, path.join(publicDir, 'apple-icon.png'), 180)
await render(suiteSvg, path.join(publicDir, 'icon-192.png'), 192)
await render(suiteSvg, path.join(publicDir, 'icon-512.png'), 512)

const appIds = (await readdir(appsDir, { withFileTypes: true }))
  .filter((entry) => entry.isDirectory())
  .map((entry) => entry.name)
  .sort()

for (const app of appIds) {
  const svg = path.join(appsDir, app, 'web', 'icon.svg')
  let source
  try {
    source = await readFile(svg)
  } catch {
    continue
  }
  await writeFile(path.join(iconsDir, `${app}.svg`), source)
  versions[app] = await render(svg, path.join(iconsDir, `${app}-apple.png`), 180)
  await render(svg, path.join(iconsDir, `${app}-192.png`), 192)
  await render(svg, path.join(iconsDir, `${app}-512.png`), 512)
}

// Icons only the browser app still uses (recipes, mealplans, ...) keep their own set.
for (const file of await readdir(iconsDir)) {
  if (!file.endsWith('.svg')) continue
  const name = file.slice(0, -'.svg'.length)
  if (versions[name]) continue
  const svg = path.join(iconsDir, file)
  versions[name] = await render(svg, path.join(iconsDir, `${name}-apple.png`), 180)
  await render(svg, path.join(iconsDir, `${name}-192.png`), 192)
  await render(svg, path.join(iconsDir, `${name}-512.png`), 512)
}

// The page server puts the content version on every icon URL, so iOS picks up a
// changed icon instead of keeping the one it cached at the old address.
const versionsFile = path.join(repoDir, 'common', 'web', 'server', 'lib', 'iconVersions.json')
await mkdir(path.dirname(versionsFile), { recursive: true })
await writeFile(versionsFile, `${JSON.stringify(versions, null, 2)}\n`)

// The api reads which apps have artwork (and their names) from the build.
await mkdir(iconsDir, { recursive: true })
await copyFile(path.join(webDir, 'lib', 'app-artwork.json'), path.join(iconsDir, 'artwork.json'))
