const assert = require('node:assert/strict')
const fs = require('node:fs')
const path = require('node:path')
const ts = require('typescript')
const modules = new Map()
function load(name) {
  const file = path.resolve(__dirname, '../src/utils', `${name}.ts`)
  if (modules.has(file)) return modules.get(file)
  const module = { exports: {} }
  const code = ts.transpileModule(fs.readFileSync(file, 'utf8'), { compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2020 } }).outputText
  new Function('require', 'module', 'exports', code)(dependency => load(dependency.replace('./', '')), module, module.exports)
  modules.set(file, module.exports)
  return module.exports
}
function response(content, complete = true) {
  const frames = Array.from(content).map(character => `data: ${JSON.stringify({ content: character })}\n\n`).join('') + (complete ? 'data: [DONE]\n\n' : '')
  const bytes = new TextEncoder().encode(frames)
  return new Response(new ReadableStream({ start(controller) {
    for (let i = 0; i < bytes.length; i += 3) controller.enqueue(bytes.slice(i, i + 3))
    controller.close()
  } }))
}
async function main() {
  const { splitSourceParagraphs, formatTraceParagraphs } = load('novelTextFormat')
  const { createTraceJsonlParser, readTraceRemovalStream, diffTraceParagraph, traceParagraphsToJsonl } = load('traceRemoval')
  const source = '    张三推开门。\r\n\r\n　　李四问：“谁？”\r\n'
  assert.deepEqual(splitSourceParagraphs(source), ['张三推开门。', '李四问：“谁？”'])
  const rows = [{ id: 1, text: '张三把门推开了。' }, { id: 2, text: '李四问道：“谁啊？”' }]
  const jsonl = rows.map(row => JSON.stringify(row)).join('\n')
  const parser = createTraceJsonlParser(splitSourceParagraphs(source))
  assert.equal(parser.parse(jsonl.slice(0, 8)).content, '')
  assert.equal(parser.parse(jsonl).paragraphs.length, 2)
  assert.deepEqual(parser.parse(jsonl, true).paragraphs, rows)
  const updates = []
  const result = await readTraceRemovalStream(response(jsonl), 'strong', source, update => updates.push(update))
  assert.equal(result.content, formatTraceParagraphs(rows.map(row => row.text)))
  assert.equal(result.content, '    张三把门推开了。\n\n    李四问道：“谁啊？”')
  assert.equal(traceParagraphsToJsonl(result.content), jsonl)
  assert.equal(updates.some(update => update.paragraphs.length === 1), true)
  const correctedRows = [rows[0], { id: 2, text: '李四问：“谁在外面？”' }]
  const correctedJsonl = correctedRows.map(row => JSON.stringify(row)).join('\n')
  const pipelineResponse = (snapshot, complete = true, error = '') => new Response(
    'event: progress\ndata: {"phase":"rewrite","done":0,"total":2}\n\n' +
    'event: message\ndata: ' + JSON.stringify({ content: jsonl }) + '\n\n' +
    'event: progress\ndata: {"phase":"review"}\n\n' +
    (snapshot === null ? '' : 'event: replace\ndata: ' + JSON.stringify({ content: snapshot }) + '\n\n') +
    (error ? 'event: error\ndata: ' + JSON.stringify({ message: error }) + '\n\n' : '') +
    (complete ? 'data: [DONE]\n\n' : ''),
  )
  const pipelineUpdates = []
  const corrected = await readTraceRemovalStream(pipelineResponse(correctedJsonl), 'strong', source, update => pipelineUpdates.push(update))
  assert.equal(corrected.content, formatTraceParagraphs(correctedRows.map(row => row.text)))
  assert.equal(pipelineUpdates.some(update => update.content === result.content), true)
  assert.equal(corrected.paragraphs.length, 2, 'Review replaces the draft instead of appending duplicate paragraphs')
  for (const invalidSnapshot of [JSON.stringify(correctedRows[0]), '', '{broken}', null]) {
    const preserved = []
    await assert.rejects(readTraceRemovalStream(pipelineResponse(invalidSnapshot, false), 'strong', source, update => preserved.push(update)))
    assert.equal(preserved[preserved.length - 1].content, result.content, 'Invalid review never removes the usable initial draft')
  }
  await assert.rejects(readTraceRemovalStream(pipelineResponse(null, false, '全文校对失败'), 'strong', source, () => {}), /全文校对失败/)
  const original = splitSourceParagraphs(source)
  for (const texts of [
    [original[0], rows[1].text],
    [rows[0].text, original[1]],
    original,
    [`  ${original[0]}  `, original[1]],
  ]) {
    const completeRows = texts.map((text, index) => ({ id: index + 1, text }))
    const retainedUpdates = []
    const retainedResult = await readTraceRemovalStream(
      response(completeRows.map(row => JSON.stringify(row)).join('\n')),
      'strong', source, update => retainedUpdates.push(update),
    )
    assert.equal(retainedResult.content, formatTraceParagraphs(texts))
    assert.equal(retainedResult.paragraphs.length, original.length)
    assert.equal(retainedUpdates.some(update => update.paragraphs.length === 1), true)
    assert.deepEqual(retainedUpdates[retainedUpdates.length - 1], retainedResult)
  }
  for (const compatible of [
    '```jsonl\n' + jsonl + '\n```', JSON.stringify(rows), JSON.stringify(rows, null, 2),
    rows.map(row => JSON.stringify({ ...row, id: String(row.id) })).join('\n'),
    rows.slice().reverse().map(row => JSON.stringify(row)).join('\n'),
    jsonl + '\n' + JSON.stringify(rows[0]),
  ]) {
    const compatibleResult = await readTraceRemovalStream(response(compatible), 'strong', source, () => {})
    assert.equal(compatibleResult.content, result.content, 'Common wrappers and harmless ID differences preserve the complete result')
  }
  const multiline = rows.map(row => ({ ...row, text: row.text + '\nextra' }))
  assert.equal(createTraceJsonlParser(original).parse(JSON.stringify(multiline), true).paragraphs[0].text, rows[0].text + ' extra')
  for (const invalid of [
    'not JSON', JSON.stringify({ id: 2, text: 'missing first' }),
    JSON.stringify({ id: 1, text: '' }), JSON.stringify(rows[0]),
    `${jsonl}\n${JSON.stringify({ id: 1, text: 'conflicting duplicate' })}`,
    `${jsonl}\n${JSON.stringify({ id: 3, text: 'extra' })}`,
    JSON.stringify(null), JSON.stringify({ id: 1, text: 123 }),
  ]) assert.throws(() => createTraceJsonlParser(original).parse(invalid, true), /已保留/)
  const retainedUpdates = []
  await assert.rejects(readTraceRemovalStream(response(JSON.stringify(rows[0]) + '\n{broken}'), 'strong', source, update => retainedUpdates.push(update)), /已保留/)
  assert.equal(retainedUpdates.some(update => update.content.includes(rows[0].text)), true, 'A later malformed object cannot remove earlier valid prose')
  await assert.rejects(readTraceRemovalStream(response(jsonl, false), 'strong', source, () => {}), /未完整返回/)
  const normal = '    普通模式的第一段。\n\n    下一段。'
  assert.equal((await readTraceRemovalStream(response(normal), 'normal', source, () => {})).content, normal)
  for (const [a, b] of [['原来这样。', '原来是这样。'], ['删除这里。', '这里。'], ['', '新增'], ['相同', '相同'], ['张三🙂🙂推门', '张三🙂开门'], ['重复重复甲乙', '重复甲重复乙'], ['甲'.repeat(1500), '乙'.repeat(1600)]]) {
    const diff = diffTraceParagraph(a, b)
    assert.equal(diff.original.map(part => part.text).join(''), a)
    assert.equal(diff.revised.map(part => part.text).join(''), b)
    assert.equal(diff.original.filter(part => !part.changed).map(part => part.text).join(''), diff.revised.filter(part => !part.changed).map(part => part.text).join(''))
  }
  console.log('Trace removal checks passed: streamed JSONL, unchanged passage acceptance, exact paragraph IDs, completeness, invalid output rejection, prose formatting, normal compatibility and bounded character diff.')
}
main().catch(error => { console.error(error); process.exitCode = 1 })
