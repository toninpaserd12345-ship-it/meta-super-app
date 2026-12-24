import { readdir, readFile, realpath } from 'node:fs/promises'
import { dirname, extname, isAbsolute, relative, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import ts from 'typescript'
import { parse } from '@vue/compiler-sfc'

const root = fileURLToPath(new URL('../', import.meta.url))
const frontend = resolve(root, '..')
const server = resolve(frontend, 'server')
const contracts = resolve(frontend, 'types')
const inside = (parent, file) => {
  const path = relative(parent, file)
  return !isAbsolute(path) && path !== '..' && !path.startsWith('../')
}
const sources = /\.(vue|css|ts|js|mts|mjs)$/
const visited = new Set()
const packages = new Set(['h3', 'ofetch', 'vue', '@fontsource/noto-sans-lao/400.css', '@fontsource/noto-sans-lao/600.css'])
async function locate(request, importer) {
  if (packages.has(request)) return
  const path = /^(?:~|@)\//.test(request) ? resolve(root, request.slice(2)) :
    request.startsWith('.') ? resolve(dirname(importer), request) : null
  if (!path) throw new Error('Unexpected dependency: ' + request + ' ← ' + importer)
  for (const candidate of [path, path + '.ts', path + '.vue', path + '.css', resolve(path, 'index.ts')]) {
    try {
      const target = await realpath(candidate)
      if (sources.test(target)) return target
    } catch (error) {
      if (error.code !== 'ENOENT' && error.code !== 'ENOTDIR') throw error
    }
  }
  throw new Error('Unresolved dependency: ' + request + ' ← ' + importer)
}
async function inspect(file) {
  if (visited.has(file)) return
  visited.add(file)
  if (!inside(root, file) && !inside(server, file) && !inside(contracts, file)) throw new Error('Legacy dependency: ' + file)
  if (inside(contracts, file) && !file.endsWith('.ts')) throw new Error('Invalid data contract: ' + file)
  const source = await readFile(file, 'utf8')
  const descriptor = extname(file) === '.vue' ? parse(source, { filename: file }).descriptor : null
  const script = descriptor ? [descriptor.script?.content, descriptor.scriptSetup?.content].filter(Boolean).join('\n') : source
  const imports = ts.preProcessFile(script, true, true).importedFiles.map(item => item.fileName)
  if (descriptor) imports.push(...[descriptor.template, descriptor.script, descriptor.scriptSetup, ...descriptor.styles].flatMap(block => block?.src ? [block.src] : []))
  if (extname(file) === '.css' || descriptor) {
    for (const css of descriptor ? descriptor.styles.map(style => style.content) : [source]) {
      for (const match of css.matchAll(/@import\s+(?:url\(\s*)?["']([^"']+)["']/g)) imports.push(match[1])
    }
  }
  for (const request of imports) {
    const target = await locate(request, file)
    if (target) await inspect(target)
  }
}
async function scan(dir) {
  for (const item of await readdir(dir, { withFileTypes: true })) {
    if (item.name.startsWith('.') || ['node_modules', 'scripts'].includes(item.name)) continue
    const path = resolve(dir, item.name)
    if (item.isDirectory()) await scan(path)
    else if (item.name === 'server' && item.isSymbolicLink()) await scan(await realpath(path))
    else if (sources.test(item.name)) await inspect(path)
  }
}
await scan(root)
const config = await readFile(resolve(root, 'nuxt.config.ts'), 'utf8')
for (const match of config.matchAll(/['"]([^'"]+\.css)['"]/g)) {
  const target = await locate(match[1], resolve(root, 'nuxt.config.ts'))
  if (target) await inspect(target)
}
console.log('PASS: V2 dependency isolation (' + visited.size + ' source files)')
