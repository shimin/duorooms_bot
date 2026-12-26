'use strict'
const { test } = require('node:test')
const assert = require('node:assert/strict')
const fs = require('node:fs')
const vm = require('node:vm')
const crypto = require('node:crypto')
const manifest = require('../cmd/bot/dj/manifest.json')
const origin = 'https://2k.partyhard.su'
const read = (name) => fs.readFileSync('cmd/bot/' + name, 'utf8')
test('console points at this extension and no provider page is injected', () => {
  const id = crypto
    .createHash('sha256')
    .update(Buffer.from(manifest.key, 'base64'))
    .digest('hex')
    .slice(0, 32)
    .split('')
    .map((n) => String.fromCharCode(97 + parseInt(n, 16)))
    .join('')
  assert(read('web/deck.js').includes(id))
  assert.deepEqual(manifest.permissions, ['activeTab', 'storage'])
  assert.equal(manifest.content_scripts, undefined)
  assert.equal(manifest.host_permissions, undefined)
})
test('DJ tab sound routing, timeout and sender boundaries', async () => {
  const storage = {},
    tabs = new Map(),
    events = {}
  const on = (key) => ({ addListener: (fn) => (events[key] = fn) })
  const changed = []
  for (const [id, url] of [
    [1, 'https://music.yandex.ru/'],
    [2, 'https://radio.yandex.ru/'],
    [3, 'https://example.org/'],
  ]) {
    tabs.set(id, { id, url, mutedInfo: { muted: false }, audible: true })
  }
  const chrome = {
    action: { onClicked: on('bind'), setBadgeText: async () => {} },
    runtime: { onMessageExternal: on('message') },
    storage: {
      session: {
        get: async (keys) =>
          Object.fromEntries([keys].flat().map((k) => [k, storage[k]])),
        remove: async (keys) => [keys].flat().forEach((k) => delete storage[k]),
        set: async (obj) => Object.assign(storage, obj),
      },
    },
    tabs: {
      get: async (id) => tabs.get(id),
      update: async (id, { muted }) => {
        tabs.get(id).mutedInfo.muted = muted
        changed.push([id, muted])
      },
      onRemoved: on('remove'),
    },
  }
  vm.runInNewContext(read('dj/mixer.js'), {
    chrome,
    URL,
    setTimeout: (fn) => (events.timeout = fn),
    clearTimeout: () => {},
  })
  const sender = { tab: { id: 10 }, frameId: 0, url: origin + '/music' }
  const mix = (source, id = 10) =>
    new Promise((resolve) =>
      events.message(
        { op: 'mix', source },
        { ...sender, tab: { id } },
        resolve,
      ),
    )
  for (const url of ['https://other.test/music', origin + '/app']) {
    assert.equal(
      events.message({ op: 'mix', source: 'music' }, { ...sender, url }, () =>
        assert.fail(),
      ),
      undefined,
    )
  }
  await events.bind(tabs.get(3))
  assert.equal(changed.length, 0)
  await events.bind(tabs.get(1))
  await events.bind(tabs.get(2))
  assert.deepEqual(changed.splice(0), [
    [1, true],
    [2, true],
  ])
  assert.equal((await mix('music')).music, 'active')
  assert.equal((await mix('radio', 11)).error, 'busy')
  await mix('radio')
  assert.deepEqual(changed.splice(0), [
    [1, false],
    [1, true],
    [2, false],
  ])
  await mix(null)
  assert.deepEqual(changed.splice(0), [[2, true]])
  await mix('music')
  await events.timeout()
  assert.deepEqual(changed.splice(0), [
    [1, false],
    [1, true],
  ])
  await mix('radio', 11)
  await events.remove(11)
  assert.deepEqual(changed.splice(0), [
    [2, false],
    [2, true],
  ])
  tabs.get(1).url = 'https://example.org/'
  assert.equal((await mix('music')).music, 'missing')
  assert.deepEqual(changed, [])
})
