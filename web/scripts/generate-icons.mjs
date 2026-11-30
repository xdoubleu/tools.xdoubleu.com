// Renders the PNG icons from the SVG artwork in public/: the home-screen and
// manifest icons for the suite and the per-app apple-touch and manifest icons, and
// copies the artwork list the api serves per-app manifests from. Output is
// gitignored; `npm run dev` and `npm run build` regenerate it.
import { copyFile, readdir, readFile, writeFile } from 'node:fs/promises'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import sharp from 'sharp'

const publicDir = path.join(path.dirname(fileURLToPath(import.meta.url)), '..', 'public')

async function render(svgFile, outFile, size) {
  const svg = await readFile(svgFile)
  await writeFile(outFile, await sharp(svg, { density: 384 }).resize(size, size).png().toBuffer())
}

await render(path.join(publicDir, 'icon.svg'), path.join(publicDir, 'apple-icon.png'), 180)
await render(path.join(publicDir, 'icon.svg'), path.join(publicDir, 'icon-192.png'), 192)
await render(path.join(publicDir, 'icon.svg'), path.join(publicDir, 'icon-512.png'), 512)

const iconsDir = path.join(publicDir, 'icons')
for (const file of await readdir(iconsDir)) {
  if (!file.endsWith('.svg')) continue
  const app = file.slice(0, -'.svg'.length)
  const svg = path.join(iconsDir, file)
  await render(svg, path.join(iconsDir, `${app}-apple.png`), 180)
  await render(svg, path.join(iconsDir, `${app}-192.png`), 192)
  await render(svg, path.join(iconsDir, `${app}-512.png`), 512)
}

// The api reads which apps have artwork (and their names) from the build.
await copyFile(
  path.join(publicDir, '..', 'lib', 'app-artwork.json'),
  path.join(iconsDir, 'artwork.json')
)
