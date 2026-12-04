const assert = require('node:assert/strict')
const fs = require('node:fs')
const path = require('node:path')
const ts = require('typescript')

function load(name) {
  const file = path.resolve(__dirname, '../src', name)
  const module = { exports: {} }
  const code = ts.transpileModule(fs.readFileSync(file, 'utf8'), { compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 } }).outputText
  new Function('require', 'module', 'exports', code)(dependency => {
    if (dependency === '@/utils/aiRequest') return { withAIConfig: value => value }
    if (dependency === '@/utils/errorHandler') return { extractHttpErrorMessage: async response => (await response.json()).message }
    if (dependency.startsWith('@/')) return load(dependency.slice(2) + '.ts')
    return load(path.relative(path.resolve(__dirname, '../src'), path.resolve(path.dirname(file), dependency + '.ts')))
  }, module, module.exports)
  return module.exports
}

function response(frames, packetSize = 1) {
  const bytes = new TextEncoder().encode(frames)
  return new Response(new ReadableStream({ start(controller) {
    for (let i = 0; i < bytes.length; i += packetSize) controller.enqueue(bytes.slice(i, i + packetSize))
    controller.close()
  } }))
}

async function main() {
  const originalFetch = global.fetch
  const originalStorage = global.localStorage
  global.localStorage = { getItem: () => null }
  try {
    const { streamChapterContinuation } = load('services/chapterContinuationService.ts')
    const rewrite = load('services/rewriteService.ts').default
    const content = '正文包含 stream error，也仍然是正文。'
    for (const lineEnding of ['\n', '\r\n']) {
      const frame = ['event: message', `data: ${JSON.stringify({ content })}`, '', 'event: complete', 'data: complete', '', ''].join(lineEnding)
      global.fetch = async () => response(frame)
      let output = '', complete = 0
      await streamChapterContinuation({ novelId: 1, chapterNumber: 1, continuationPrefix: 'prefix' }, { onChunk: chunk => { output += chunk }, onComplete: () => complete++ })
      assert.equal(output, content, 'Split UTF-8 and CRLF preserve all prose')
      assert.equal(complete, 1)
    }

    global.fetch = async () => response(`data: ${JSON.stringify({ content })}\n\n`)
    let partial = ''
    await assert.rejects(streamChapterContinuation({ novelId: 1, chapterNumber: 1, continuationPrefix: '' }, { onChunk: chunk => { partial += chunk } }), /已中断/)
    assert.equal(partial, content, 'Incomplete prose remains available')

    global.fetch = async () => response(`data: ${JSON.stringify({ content })}\r\n\r\ndata: [DONE]\r\n\r\n`)
    let rewritten = '', done = 0
    await rewrite.rewriteChapterStream(1, { content: 'original' }, chunk => { rewritten += chunk }, undefined, () => done++)
    assert.equal(rewritten, content)
    assert.equal(done, 1)
    global.fetch = async () => response('event: error\ndata: model unavailable\n\n')
    let notifications = 0
    try { await rewrite.rewriteChapterStream(1, { content: 'original' }, () => {}, undefined) } catch { notifications++ }
    assert.equal(notifications, 1, 'The editor handles an error only once')

    const controller = new AbortController()
    global.fetch = async (_url, options) => {
      assert.equal(options.signal, controller.signal)
      throw new DOMException('Aborted', 'AbortError')
    }
    controller.abort()
    await assert.rejects(rewrite.rewriteChapterStream(1, { content: 'original' }, () => {}, undefined, undefined, controller.signal), { name: 'AbortError' })
    console.log('Writing stream checks passed: completion, partial preservation, one error notification, cancellation, split UTF-8/CRLF.')
  } finally {
    global.fetch = originalFetch
    global.localStorage = originalStorage
  }
}
main().catch(error => { console.error(error); process.exitCode = 1 })
