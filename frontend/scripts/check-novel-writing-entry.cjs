const assert = require('node:assert/strict')
const fs = require('node:fs')
const path = require('node:path')
const ts = require('typescript')

const compiled = ts.transpileModule(fs.readFileSync(path.resolve(__dirname, '../src/services/novelWritingEntry.ts'), 'utf8'), {
  compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
}).outputText
let volumes = []
let calls = 0
let importedStatus = null
const entryModule = { exports: {} }
new Function('require', 'module', 'exports', compiled)(name => {
  if (name === './novelImportService') {
    return { getImportedNovelStatus: async id => {
      assert.equal(id, 221)
      return importedStatus
    } }
  }
  assert.equal(name, './novelVolumeService')
  return { default: { getVolumesByNovelId: async id => {
    assert.equal(id, '221')
    calls++
    return volumes
  } } }
}, entryModule, entryModule.exports)

async function main() {
  const { getNovelWritingEntry } = entryModule.exports
  // Existing imports must open even when their saved stage or volume data is stale.
  for (const creationStage of [undefined, '', 'OUTLINE_PENDING', 'OUTLINE_CONFIRMED', 'WRITING_IN_PROGRESS']) {
    assert.equal(await getNovelWritingEntry({ id: 221, creationStage, wordCount: 12000 }), '/novels/221/writing-studio')
  }
  importedStatus = { setupNeeded: true }
  assert.equal(await getNovelWritingEntry({ id: 221, wordCount: 12000 }), '/novels/221/volumes')
  assert.equal(calls, 0)
  for (const creationStage of [undefined, '', 'OUTLINE_PENDING', 'OUTLINE_CONFIRMED']) {
    assert.equal(await getNovelWritingEntry({ id: 221, creationStage, wordCount: 0 }), '/novels/221/volumes')
  }
  assert.equal(calls, 0)
  assert.equal(await getNovelWritingEntry({ id: 221, creationStage: 'VOLUMES_GENERATED' }), '/novels/221/volumes')
  // At a volume boundary the studio chooses the next volume; the entry must
  // neither require a blueprint nor force the first completed volume.
  volumes = [{ id: '1', status: 'COMPLETED' }, { id: '2', status: 'PLANNED', contentOutline: '' }]
  assert.equal(await getNovelWritingEntry({ id: 221, creationStage: 'VOLUMES_GENERATED' }), '/novels/221/writing-studio')
  console.log('Novel writing entry checks passed: existing imports, new books, missing volumes, volume boundaries.')
}
main().catch(error => { console.error(error); process.exitCode = 1 })
