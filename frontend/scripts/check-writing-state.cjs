const assert = require('node:assert/strict')
const fs = require('node:fs')
const path = require('node:path')
const ts = require('typescript')

function load(relativePath, dependencies = {}) {
  const compiled = ts.transpileModule(fs.readFileSync(path.resolve(__dirname, '../src', relativePath), 'utf8'), {
    compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
  }).outputText
  const module = { exports: {} }
  new Function('require', 'module', 'exports', compiled)(name => {
    if (name in dependencies) return dependencies[name]
    throw new Error(`Unexpected dependency: ${name}`)
  }, module, module.exports)
  return module.exports
}

// A deterministic hook host exercises history without a DOM or backend.
function createHookHost() {
  const slots = []
  let cursor = 0
  return {
    render(fn) { cursor = 0; return fn() },
    react: {
      useRef(value) {
        const slot = cursor++
        if (!(slot in slots)) slots[slot] = { current: value }
        return slots[slot]
      },
      useState(value) {
        const slot = cursor++
        if (!(slot in slots)) slots[slot] = value
        return [slots[slot], next => { slots[slot] = typeof next === 'function' ? next(slots[slot]) : next }]
      },
    },
  }
}

async function main() {
  const originalWindow = global.window
  const originalClearTimeout = global.clearTimeout
  const originalNow = Date.now
  const originalError = console.error
  const timers = new Map()
  let timerSequence = 0
  let now = 1000
  global.window = { setTimeout: (fn, delay) => { timers.set(++timerSequence, { fn, delay }); return timerSequence }, clearTimeout: id => timers.delete(id) }
  global.clearTimeout = id => timers.delete(id)
  Date.now = () => now
  console.error = () => {}
  const flush = async () => {
    const pending = [...timers.values()]
    timers.clear()
    for (const timer of pending) await timer.fn()
  }
  try {
    const host = createHookHost()
    const { useEditorContentHistory } = load('features/writing-editor/useEditorContentHistory.ts', { react: host.react })
    const events = []
    let content = ''
    const textareaRef = { current: {
      selectionStart: 1, selectionEnd: 2,
      focus: () => events.push(['focus']),
      setSelectionRange: (start, end) => events.push(['selection', start, end]),
    } }
    const options = {
      textareaRef,
      setContent: value => { content = value },
      onChangeContent: value => events.push(['content', value]),
      setSelectionInfo: value => events.push(['clearSelection', value]),
      setShowPolishButton: value => events.push(['polish', value]),
    }
    let history
    const render = () => { history = host.render(() => useEditorContentHistory(options)) }
    render()
    history.syncDocumentHistory(1, '原文')
    render()
    assert.equal(history.canUndo, false)
    history.commitEditorContent('原文甲', 'typing')
    now += 700 // The original grouping boundary is inclusive.
    history.commitEditorContent('原文甲乙', 'typing')
    history.handleUndo()
    assert.equal(content, '原文')
    await flush()
    assert.deepEqual(events.slice(-2), [['focus'], ['selection', 1, 2]])
    render()
    assert.equal(history.canRedo, true)
    history.handleRedo()
    assert.equal(content, '原文甲乙')
    now += 701
    history.commitEditorContent('下一组', 'typing')
    history.handleUndo()
    assert.equal(content, '原文甲乙')
    history.commitEditorContent('分支')
    render()
    assert.equal(history.canRedo, false)
    const count = events.length
    history.commitEditorContent('分支')
    assert.equal(events.length, count, 'Same content does not notify or add history')

    const transaction = history.beginContentHistoryTransaction()
    history.commitEditorContent('流式片段一', 'transaction')
    now += 10000
    history.commitEditorContent('流式片段二', 'transaction')
    history.endContentHistoryTransaction(transaction + 1)
    history.commitEditorContent('流式最终稿', 'transaction')
    history.endContentHistoryTransaction(transaction)
    history.handleUndo()
    assert.equal(content, '分支', 'One stream transaction restores its original source')
    history.handleRedo()
    assert.equal(content, '流式最终稿')

    history.syncDocumentHistory(2, '')
    history.syncDocumentHistory(2, '首次生成正文')
    render()
    assert.equal(history.canUndo, false, 'Hydration cannot undo a generated chapter to empty')
    history.syncDocumentHistory(2, '外部替换正文')
    history.handleUndo()
    assert.equal(content, '首次生成正文')
    history.syncDocumentHistory(3, '另一章')
    render()
    assert.equal(history.canUndo, false, 'History does not leak across chapters')
    assert.equal(history.canRedo, false)
    for (let i = 0; i < 70; i++) history.commitEditorContent(`版本${i}`)
    for (let i = 0; i < 60; i++) history.handleUndo()
    assert.equal(content, '版本19', 'Retains the latest 50 history entries')
    history.syncDocumentHistory(null, '')
    render()
    assert.equal(history.canUndo, false)
    textareaRef.current = null
    await flush() // Deferred cursor restoration tolerates a removed editor.

    const requests = []
    let fail = false
    let deferred = null
    const services = kind => ({ [kind === 'chapter' ? 'autoSaveChapter' : 'autoSaveDocument']: async (id, value) => {
      requests.push([kind, id, value])
      if (fail) throw new Error('Mock save failure')
      if (deferred) await new Promise(resolve => deferred.push(resolve))
    } })
    const { createStudioAutoSaveQueue } = load('features/writing-studio/studioAutoSave.ts', {
      '@/services/chapterServiceForStudio': services('chapter'),
      '@/services/documentService': services('document'),
    })
    const queue = createStudioAutoSaveQueue()
    const a = { type: 'chapter', id: 10 }
    const b = { type: 'chapter', id: 20 }
    const doc = { type: 'document', id: 30 }
    queue.schedule(a, 'first edit')
    queue.schedule(a, 'latest edit')
    assert.equal(timers.size, 1)
    queue.schedule(b, 'another chapter')
    assert.equal(timers.size, 2, 'Changing chapters retains both debounce timers')
    assert.equal(queue.getState(a).saving, true)
    await flush()
    assert.deepEqual(requests, [['chapter', 10, 'latest edit'], ['chapter', 20, 'another chapter']])
    assert.equal(queue.getState(a).saving, false)
    assert.equal(queue.getState(a).pending, false)
    assert.match(queue.getState(a).lastSaveTime, /^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}$/)
    assert.equal(queue.getState(doc).lastSaveTime, '', 'Save timestamps belong to their target')
    queue.schedule(doc, 'note')
    await queue.flush(doc)
    assert.deepEqual(requests.at(-1), ['document', 30, 'note'])

    deferred = []
    queue.schedule(a, 'version 1')
    const firstSave = queue.flush(a)
    queue.schedule(a, 'version 2')
    assert.equal(deferred.length, 1, 'Writes to one chapter cannot overlap')
    deferred.shift()()
    await Promise.resolve()
    await Promise.resolve()
    assert.equal(queue.getState(a).saving, true, 'Older save completion cannot mark a newer save complete')
    assert.equal(queue.pendingContent(a), 'version 2')
    assert.equal(deferred.length, 1)
    deferred.shift()()
    await firstSave
    deferred = null
    assert.deepEqual(requests.slice(-2), [['chapter', 10, 'version 1'], ['chapter', 10, 'version 2']])
    assert.equal(queue.getState(a).pending, false)

    fail = true
    queue.schedule(a, 'unsaved text')
    assert.equal(await queue.flush(a), false)
    assert.equal(queue.getState(a).saving, false)
    assert.equal(queue.getState(a).pending, true)
    assert.equal(queue.pendingContent(a), 'unsaved text')
    assert.match(queue.getState(a).error, /Mock save failure/)
    await flush()
    assert.equal(timers.size, 0, 'Automatic retries are bounded')
    fail = false
    assert.equal(await queue.flush(a), true)
    assert.equal(queue.getState(a).error, '')
    assert.equal(queue.hasPending(), false)
    queue.schedule(b, 'discard deleted target')
    queue.forget(b)
    assert.equal(timers.size, 0)

    const stylisticSaves = []
    const { saveStylisticChapterEdit } = load('services/chapterServiceForStudio.ts', {
      './api': { default: { put: async (url, payload) => {
        stylisticSaves.push({ url, payload })
        return { id: 10, novelId: 1, chapterNumber: 1, content: payload.content, title: '原章' }
      } } },
    })
    const styled = await saveStylisticChapterEdit(10, '润色前正文', '润色后正文')
    assert.equal(styled.content, '润色后正文')
    assert.deepEqual(stylisticSaves, [{ url: '/chapters/10', payload: {
      content: '润色后正文', expectedContent: '润色前正文', storyMemoryEditMode: 'style',
    } }])

    const memoryCalls = []
    let pendingMemory = { pendingCount: 25, validThrough: 9, chapters: [{ chapterNumber: 10, state: 'stale' }] }
    let migratedMemory = { pendingCount: 0, validThrough: 34, chapters: [], graphMigration: { status: 'migrated' } }
    let migrationFailure = false
    const { prepareStoryMemoryStatus } = load('services/storyMemoryService.ts', {
      './api': { default: {
        get: async url => { memoryCalls.push(['get', url]); return pendingMemory },
        post: async (url, body) => {
          memoryCalls.push(['post', url, body])
          assert.equal(url, '/novels/1/memory/migrate', 'Page entry must not invoke paid rebuilding')
          if (migrationFailure) throw new Error('合成迁移失败')
          return migratedMemory
        },
      } },
    })
    assert.equal((await prepareStoryMemoryStatus(1)).validThrough, 34)
    assert.deepEqual(memoryCalls, [
      ['get', '/novels/1/memory/status'],
      ['post', '/novels/1/memory/migrate', { beforeChapter: 0 }],
    ])
    for (const state of [
      { pendingCount: 0, chapters: [] },
      { pendingCount: 1, chapters: [{ state: 'running' }] },
      { pendingCount: 1, chapters: [], graphMigration: { status: 'migrated' } },
    ]) {
      pendingMemory = state
      memoryCalls.length = 0
      assert.equal(await prepareStoryMemoryStatus(1), state)
      assert.equal(memoryCalls.length, 1, 'Ready, live, or previously migrated memory must not be reimported')
    }
    pendingMemory = { pendingCount: 25, chapters: [] }
    migratedMemory = { pendingCount: 1, validThrough: 34, chapters: [] }
    assert.equal((await prepareStoryMemoryStatus(1)).pendingCount, 1, 'An uncovered suffix remains pending without automatic extraction')
    migrationFailure = true
    assert.equal(await prepareStoryMemoryStatus(1), pendingMemory, 'A failed import remains pending and can be repaired from prose')

    const { resolveChapterWritingVolume } = load('features/writing-studio/writingVolume.ts')
    const firstVolume = { id: '1010', chapterStart: 1, chapterEnd: 5, status: 'PLANNED' }
    assert.equal(resolveChapterWritingVolume(5, [firstVolume]), firstVolume)
    assert.equal(resolveChapterWritingVolume(6, [firstVolume]), firstVolume, 'Finishing five planned outlines does not close the volume')
    assert.equal(resolveChapterWritingVolume(11, [firstVolume]), firstVolume, 'Latest open volume can receive additional outline batches')
    assert.equal(resolveChapterWritingVolume(6, [{ ...firstVolume, status: 'COMPLETED' }]), null, 'An explicitly closed volume cannot absorb new chapters')
    const successor = { id: '1011', chapterStart: 6, chapterEnd: 10, status: 'IN_PROGRESS' }
    assert.equal(resolveChapterWritingVolume(6, [successor, firstVolume]), successor, 'An existing successor owns its chapters')
    assert.equal(resolveChapterWritingVolume(11, [successor, firstVolume]), successor, 'Extension belongs to the latest open volume')
    assert.equal(resolveChapterWritingVolume(6, [firstVolume, { ...successor, chapterStart: 20, chapterEnd: 30 }]), null, 'A gap must not be mistaken for the latest volume')
    assert.equal(resolveChapterWritingVolume(6, []), null)
    assert.equal(resolveChapterWritingVolume(0, [firstVolume]), null)

    const { normalizeVolumePlanningOutlines, resolveVolumeOutlineBatch } = load('features/writing-studio/writingVolume.ts')
    const secondVolume = { id: '2', chapterStart: 81, chapterEnd: 85, status: 'IN_PROGRESS' }
    const legacyOutlines = Array.from({ length: 5 }, (_, i) => ({
      id: i + 1, volumeId: 2, chapterInVolume: 81 + i, globalChapterNumber: 81 + i, status: 'PENDING',
    }))
    const normalized = normalizeVolumePlanningOutlines(secondVolume, legacyOutlines)
    assert.deepEqual(normalized.map(item => item.chapterInVolume), [1, 2, 3, 4, 5])
    assert.deepEqual(legacyOutlines.map(item => item.chapterInVolume), [81, 82, 83, 84, 85], 'Normalization must not mutate cached responses')
    const nextBatch = resolveVolumeOutlineBatch(secondVolume, legacyOutlines, [{ chapterNumber: 86, content: '', wordCount: 0 }], 5, null)
    assert.deepEqual([nextBatch.startGlobal, nextBatch.endGlobal, nextBatch.startCiv, nextBatch.endCiv], [86, 90, 6, 10], 'Chapter 85 must continue at 86, never 166')
    assert.equal(nextBatch.isExtension, true, 'A planned endpoint alone does not close a volume')
    const foreignOrAbandoned = [
      { id: 6, volumeId: 1, chapterInVolume: 85, globalChapterNumber: 85 },
      { id: 7, volumeId: 2, chapterInVolume: 100, globalChapterNumber: 180, status: 'ABANDONED' },
    ]
    assert.equal(resolveVolumeOutlineBatch(secondVolume, [...legacyOutlines, ...foreignOrAbandoned], [], 5, null).startGlobal, 86, 'Old-volume responses and abandoned outlines must not advance the batch')
    assert.equal(resolveVolumeOutlineBatch(secondVolume, foreignOrAbandoned, [], 5, null).startGlobal, 81, 'Switching volumes discards previous coverage')
    assert.equal(resolveVolumeOutlineBatch(secondVolume, [], [{ chapterNumber: 85, content: '已写正文' }], 5, null).startGlobal, 86, 'Written prose advances the batch even without outlines')
    assert.equal(resolveVolumeOutlineBatch(secondVolume, legacyOutlines, [{ chapterNumber: 200, content: '别卷正文' }], 5, null).startGlobal, 86)
    assert.equal(resolveVolumeOutlineBatch({ ...secondVolume, status: 'COMPLETED' }, legacyOutlines, [], 5, null).isComplete, true, 'An explicitly ended volume cannot receive another batch')
    assert.equal(resolveVolumeOutlineBatch(secondVolume, legacyOutlines, [], 5, { id: '3', chapterStart: 86 }).isComplete, true, 'New batches cannot overlap the next volume')
    assert.equal(resolveVolumeOutlineBatch({ ...secondVolume, chapterEnd: 100 }, legacyOutlines, [], 5, { id: '3', chapterStart: 89 }).endGlobal, 88, 'A stale endpoint cannot overlap a successor')
    assert.equal(resolveVolumeOutlineBatch({ ...secondVolume, chapterEnd: 88 }, legacyOutlines, [], 5, null).count, 3)
    assert.equal(resolveVolumeOutlineBatch(secondVolume, legacyOutlines.map(item => ({ ...item, chapterInVolume: item.id })), [], 5, null).startGlobal, 86, 'Already-correct numbering remains correct')
    assert.equal(normalizeVolumePlanningOutlines(secondVolume, [{ id: 9, volumeId: 2, chapterInVolume: 2 }])[0].globalChapterNumber, 82, 'Legacy outlines without a global number use the local number')

    const afterMiddleDeletion = legacyOutlines.filter(item => item.globalChapterNumber !== 83)
    const missingMiddle = resolveVolumeOutlineBatch(secondVolume, afterMiddleDeletion, [], 5, null)
    assert.deepEqual([missingMiddle.startGlobal, missingMiddle.endGlobal, missingMiddle.count], [83, 83, 1], 'Refill a deleted middle outline without overwriting later outlines')
    assert.deepEqual([missingMiddle.startCiv, missingMiddle.endCiv], [3, 3])
    const missingTail = resolveVolumeOutlineBatch(secondVolume, legacyOutlines.slice(0, 3), [], 5, null)
    assert.deepEqual([missingTail.startGlobal, missingTail.endGlobal], [84, 85], 'Deleting the tail resumes at the first missing outline')
    const writtenPastGap = resolveVolumeOutlineBatch(secondVolume, afterMiddleDeletion, [{ chapterNumber: 85, content: '已写正文' }], 5, null)
    assert.equal(writtenPastGap.startGlobal, 86, 'Deleting a written outline must not send automatic planning backwards into prose')
    assert.equal(resolveVolumeOutlineBatch({ ...secondVolume, status: 'COMPLETED' }, afterMiddleDeletion, [], 5, null).endGlobal, 83, 'A closed volume may refill a hole within its original boundaries')
    assert.deepEqual([resolveVolumeOutlineBatch(secondVolume, [{ ...legacyOutlines[0], chapterInVolume: 1 }, { ...legacyOutlines[1], chapterInVolume: 2 }], [], 5, null).startCiv], [3], 'A deleted first outline is regenerated in place')

    const workflow = load('features/workflow/workflowData.ts')
    assert.equal(workflow.safeJsonParse('broken'), null)
    assert.equal(workflow.safeJsonParse(''), null)
    assert.deepEqual(workflow.safeJsonParse('{"ok":true}'), { ok: true })
    assert.deepEqual(workflow.extractData({ data: [1, 2] }), [1, 2])
    assert.equal(workflow.extractData(null), null)
    assert.equal(workflow.clamp(-10, 0, 100), 0)
    assert.equal(workflow.clamp(200, 0, 100), 100)
    console.log('Writing state checks passed: history grouping/transactions/hydration/isolation/limits, autosave debounce/target/error, workflow data.')
  } finally {
    global.window = originalWindow
    global.clearTimeout = originalClearTimeout
    Date.now = originalNow
    console.error = originalError
  }
}

main().catch(error => { console.error(error); process.exitCode = 1 })
