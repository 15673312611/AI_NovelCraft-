const assert = require('node:assert/strict')
const fs = require('node:fs')
const path = require('node:path')
const ts = require('typescript')

const modules = new Map()
function load(name) {
  const file = path.resolve(__dirname, '../src/utils', `${name}.ts`)
  if (modules.has(file)) return modules.get(file)
  const module = { exports: {} }
  const compiled = ts.transpileModule(fs.readFileSync(file, 'utf8'), {
    compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
  }).outputText
  new Function('require', 'module', 'exports', compiled)(dependency => load(dependency.replace('./', '')), module, module.exports)
  modules.set(file, module.exports)
  return module.exports
}

function response(text, fragmentSize = 1) {
  const bytes = new TextEncoder().encode(text)
  return new Response(new ReadableStream({
    start(controller) {
      for (let index = 0; index < bytes.length; index += fragmentSize) controller.enqueue(bytes.slice(index, index + fragmentSize))
      controller.close()
    },
  }))
}

async function main() {
  const { readTaskStream } = load('taskStream')
  const output = []
  const result = await readTaskStream(response('event: message\r\ndata: {"content":"原文"}\r\n\r\nevent: message\r\ndata: {"content":"改写"}\r\n\r\ndata: [DONE]\r\n\r\n'), value => output.push(value))
  assert.equal(result, '原文改写')
  assert.deepEqual(output, ['原文', '原文改写'])
  await assert.rejects(readTaskStream(response('event: message\ndata: {"content":"未完成"}\n\n'), () => {}), /未完整返回/)
  await assert.rejects(readTaskStream(response('event: message\ndata: {"content":"部分内容"}\n\nevent: error\ndata: {"message":"模型调用失败"}\n\n'), () => {}), /模型调用失败/)
  await assert.rejects(readTaskStream(response('event: error\r\ndata: {"message":"模型调用失败"}\r\n\r\n'), () => {}), /模型调用失败/)
  await assert.rejects(readTaskStream(response('data: [DONE]\n\n'), () => {}), /未返回有效文本/)
  assert.equal(await readTaskStream(response('data: {"content":"正文"}\n\ndata: [DONE]'), () => {}), '正文')
  console.log('Task stream checks passed: split UTF-8/CRLF, upstream errors, incomplete/empty output, trailing frame.')
}
main().catch(error => { console.error(error); process.exitCode = 1 })
