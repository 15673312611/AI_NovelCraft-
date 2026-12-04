const assert = require('node:assert/strict')
const fs = require('node:fs')
const path = require('node:path')
const ts = require('typescript')

function load(relativePath) {
  const file = path.resolve(__dirname, '../src', relativePath)
  const compiled = ts.transpileModule(fs.readFileSync(file, 'utf8'), {
    compilerOptions: {
      module: ts.ModuleKind.CommonJS,
      target: ts.ScriptTarget.ES2022,
      esModuleInterop: true,
    },
  }).outputText
  const module = { exports: {} }
  new Function('require', 'module', 'exports', compiled)(require, module, module.exports)
  return module.exports
}

const text = load('utils/novelTextFormat.ts')
assert.equal(text.replaceLiteralText('林川问林川。', '林川', '苏棠'), '苏棠问苏棠。')
assert.equal(text.replaceLiteralText('a.b a.b A.B', 'a.b', '$&\\角色'), '$&\\角色 $&\\角色 A.B')
assert.equal(text.replaceLiteralText('aaa', 'aa', ''), 'a')
assert.equal(text.replaceLiteralText('正文', '', '替换'), '正文')
assert.deepEqual(text.extractGeneratedChapterTitleAndBody('第十二章：归来\r\n\r\n他回来了。'), {
  title: '归来', content: '他回来了。',
})
assert.deepEqual(text.extractGeneratedChapterTitleAndBody('第3章 归来  “走吧！”\n他点头。'), {
  title: '归来', content: '“走吧！”\n他点头。',
})
assert.deepEqual(text.extractGeneratedChapterTitleAndBody('  没有标题的正文。'), {
  title: '', content: '没有标题的正文。',
})
assert.equal(text.safeFormatStreamOutput('第十二章：归来\n“走吧！”“好。”他点头。'),
  '第十二章：归来\n\n  “走吧！”\n\n  “好。”他点头。')
assert.equal(text.safeFormatStreamOutput('他抬头\n，看见她。\n\n她笑了！'), '  他抬头，看见她。\n\n  她笑了！')
assert.equal(text.safeFormatStreamOutput(''), '')
for (const structured of ['# 大纲\n- 情节', '| 角色 | 动机 |\n| --- | --- |', '```text\n保留内容\n```']) {
  assert.equal(text.safeFormatStreamOutput(structured), structured)
}

const chunks = load('utils/writingStreamChunks.ts')
assert.equal(chunks.extractNextVolumeStreamText('[DONE]'), '')
assert.equal(chunks.extractNextVolumeStreamText('  '), '')
assert.equal(chunks.extractNextVolumeStreamText('  原始 Markdown\n'), '  原始 Markdown\n')
assert.equal(chunks.extractNextVolumeStreamText('{broken'), '{broken')
assert.equal(chunks.extractNextVolumeStreamText(JSON.stringify({ choices: [{ delta: { content: '增量' } }] })), '增量')
assert.equal(chunks.extractNextVolumeStreamText(JSON.stringify({ choices: [{ message: { content: [{ text: '甲' }, { content: '乙' }] } }] })), '甲乙')
assert.equal(chunks.extractNextVolumeStreamText(JSON.stringify({ candidates: [{ content: { parts: [{ text: 'Gemini' }] } }] })), 'Gemini')
assert.equal(chunks.decodeWritingMessageChunk(JSON.stringify({ chunk: '开头\n\n结尾' })), '开头\n\n结尾')
assert.equal(chunks.decodeWritingMessageChunk('  原文\n'), '  原文\n')
assert.equal(chunks.decodeWritingMessageChunk('{"chunk":2}'), '{"chunk":2}')
assert.equal(chunks.isUnexpectedStreamErrorChunk('❌ 模型失败'), true)
assert.equal(chunks.isUnexpectedStreamErrorChunk('消息流出现异常'), true)
assert.equal(chunks.isUnexpectedStreamErrorChunk('普通正文。'), false)

const previousWindow = global.window
const previousStorage = global.localStorage
try {
  const entries = new Map()
  const storage = {
    getItem: key => entries.get(key) ?? null,
    setItem: (key, value) => entries.set(key, String(value)),
  }
  global.window = { localStorage: storage }
  global.localStorage = storage
  const preferences = load('utils/writingStudioStorage.ts')
  preferences.writeWritingStudioPreferences(1, {
    selectedModel: ' model-a ', writingStyleId: null, temperature: 0.7, batchGenerationEnabled: true,
  })
  preferences.writeWritingStudioPreferences(2, { selectedModel: 'model-b', writingStyleId: 3 })
  assert.deepEqual(preferences.readWritingStudioPreferences(1), {
    selectedModel: 'model-a', writingStyleId: null, temperature: 0.7, batchGenerationEnabled: true,
  })
  assert.equal(preferences.readWritingStudioPreferences(2).selectedModel, 'model-b')
  assert.equal(preferences.readWritingStudioPreferences(2).batchGenerationEnabled, false)
  const count = entries.size
  for (const id of [0, -1, NaN, Infinity]) {
    preferences.writeWritingStudioPreferences(id, { selectedModel: 'invalid' })
    assert.deepEqual(preferences.readWritingStudioPreferences(id), {})
  }
  assert.equal(entries.size, count)
  preferences.saveWritingActiveVolumeId(1, 42)
  assert.equal(preferences.readWritingActiveVolumeId(1), 42)
  assert.equal(preferences.readWritingActiveVolumeId(2), null)
  entries.set('novel_1_writing_active_volume', 'not-a-number')
  assert.equal(preferences.readWritingActiveVolumeId(1), null)

  const draftKey = preferences.writingTraceDraftKey(1, 'chapter', 10, 'strong')
  const draft = { input: 'original', result: 'partial result', complete: false, model: '2', templateId: 0, source: { id: 10, type: 'chapter', content: 'original' }, updatedAt: 123 }
  preferences.writeWritingTraceDraft(draftKey, draft)
  assert.deepEqual(preferences.readWritingTraceDraft(draftKey), draft)
  const reloadedStorage = load('utils/writingStudioStorage.ts')
  assert.deepEqual(reloadedStorage.readWritingTraceDraft(draftKey), draft, 'Draft survives a reload')
  assert.equal(reloadedStorage.readWritingTraceDraft(preferences.writingTraceDraftKey(1, 'chapter', 11, 'strong')), null)
  assert.equal(reloadedStorage.readWritingTraceDraft(preferences.writingTraceDraftKey(1, 'chapter', 10, 'normal')), null)
  entries.set('corrupt-trace-draft', '{broken')
  assert.equal(reloadedStorage.readWritingTraceDraft('corrupt-trace-draft'), null)

  const previousWarn = console.warn
  console.warn = () => {}
  try {
    entries.set('writing-studio.preferences.1', '{broken')
    assert.deepEqual(preferences.readWritingStudioPreferences(1), {})
    storage.getItem = () => { throw new Error('storage denied') }
    storage.setItem = () => { throw new Error('quota exceeded') }
    assert.deepEqual(preferences.readWritingStudioPreferences(1), {})
    assert.equal(preferences.readWritingActiveVolumeId(1), null)
    assert.doesNotThrow(() => preferences.writeWritingStudioPreferences(1, { selectedModel: 'model' }))
    assert.doesNotThrow(() => preferences.saveWritingActiveVolumeId(1, 2))
  } finally {
    console.warn = previousWarn
  }

  const { getAppleSelectDropdownPosition: position } = load('components/volume-management/useAppleSelectDropdown.ts')
  global.window = { innerWidth: 1200, innerHeight: 800 }
  const trigger = rect => ({ getBoundingClientRect: () => rect })
  assert.deepEqual(position(null), { top: 0, left: 0, width: 0, maxHeight: 280, placement: 'bottom' })
  assert.deepEqual(position(trigger({ top: 100, bottom: 140, left: 50, width: 240 })), {
    top: 148, left: 50, width: 240, maxHeight: 280, placement: 'bottom',
  })
  const above = position(trigger({ top: 720, bottom: 760, left: 1050, width: 240 }))
  assert.equal(above.placement, 'top')
  assert.equal(above.top, 432)
  assert.equal(above.left, 944)
  global.window = { innerWidth: 375, innerHeight: 667 }
  const narrow = position(trigger({ top: 80, bottom: 120, left: 5, width: 500 }), { offsetHeight: 200 })
  assert.equal(narrow.width, 343)
  assert.equal(narrow.left, 16)
  assert.equal(narrow.top, 128)
} finally {
  if (previousWindow === undefined) delete global.window
  else global.window = previousWindow
  if (previousStorage === undefined) delete global.localStorage
  else global.localStorage = previousStorage
}

console.log('Writing utility checks passed: chapter text, stream formats, preference isolation/recovery, dropdown placement.')
