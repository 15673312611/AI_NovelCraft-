const fs = require('node:fs')
const os = require('node:os')
const path = require('node:path')
const { spawn, spawnSync } = require('node:child_process')

const runtimeRoot = path.join(os.tmpdir(), 'novel-admin-frontend')
const projectRoot = process.cwd()
const sourceRoot = fs.realpathSync.native(projectRoot)
const isRunningInsideRuntimeRoot =
  path.resolve(projectRoot).toLowerCase() === path.resolve(runtimeRoot).toLowerCase()
const viteBin = path.join(sourceRoot, 'node_modules', 'vite', 'bin', 'vite.js')
const viteCacheRoot = path.join(sourceRoot, 'node_modules', '.vite')
const extraArgs = process.argv.slice(2)

function ensureRuntimeRoot() {
  if (isRunningInsideRuntimeRoot && fs.existsSync(path.join(projectRoot, 'package.json'))) {
    return projectRoot
  }

  try {
    if (fs.existsSync(runtimeRoot)) {
      fs.rmSync(runtimeRoot, { recursive: true, force: true })
    }

    const result = spawnSync(
      'cmd.exe',
      ['/c', 'mklink', '/J', runtimeRoot, sourceRoot],
      {
        cwd: sourceRoot,
        stdio: 'ignore',
        windowsHide: true,
      },
    )

    if (result.status === 0 && fs.existsSync(path.join(runtimeRoot, 'package.json'))) {
      return runtimeRoot
    }
  } catch (error) {
    console.warn('[dev-launcher] failed to prepare runtime path:', error.message)
  }

  return projectRoot
}

try {
  fs.rmSync(viteCacheRoot, { recursive: true, force: true })
} catch (error) {
  console.warn('[dev-launcher] failed to clear vite cache:', error.message)
}

if (!fs.existsSync(viteBin)) {
  console.error('[dev-launcher] vite is not installed. Run npm install first.')
  process.exit(1)
}

const cwd = ensureRuntimeRoot()
const args = [viteBin, '--host', '0.0.0.0']

if (!extraArgs.includes('--force')) {
  args.push('--force')
}

args.push(...extraArgs)

console.log(`[dev-launcher] cwd: ${cwd}`)

const child = spawn(process.execPath, args, {
  cwd,
  env: process.env,
  stdio: 'inherit',
})

child.on('error', (error) => {
  console.error('[dev-launcher] failed to start vite:', error.message)
  process.exit(1)
})

child.on('exit', (code, signal) => {
  if (signal) {
    process.kill(process.pid, signal)
    return
  }

  process.exit(code ?? 0)
})
