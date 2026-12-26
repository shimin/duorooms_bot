const { test } = require('node:test')
const assert = require('node:assert/strict')
const fs = require('node:fs')
const vm = require('node:vm')

const app = new vm.Script(fs.readFileSync('cmd/bot/web/club.js', 'utf8'))
const launch =
  '#tgWebAppData=test%3D1&tgWebAppVersion=8.0&tgWebAppPlatform=android'

// Run the actual startup script up to the login form without a Telegram account.
async function open(path) {
  const location = new URL(path, 'https://club.test')
  const listeners = {}
  const element = { addEventListener() {} }
  const requests = []
  await app.runInNewContext({
    URL,
    URLSearchParams,
    File,
    FormData,
    location,
    crypto: require('node:crypto'),
    document: { ...element, querySelector: () => element },
    window: {
      addEventListener: (name, fn) => (listeners[name] = fn),
      Telegram: location.hash.includes('tgWebAppData')
        ? { WebApp: { initData: 'test=1', ready() {} } }
        : undefined,
    },
    history: {
      replaceState: (_, title, target) => {
        location.href = new URL(target, location).href
      },
    },
    setInterval() {},
    fetch: async (url, opts) => {
      if (url === '/api/login') {
        requests.push(JSON.parse(opts.body))
        return { ok: true, json: async () => true }
      }
      return { ok: false, status: 401, text: async () => '' }
    },
  })
  return { location, requests, navigate: listeners.hashchange }
}

test('Telegram buttons resolve before login and preserve the signed input', async () => {
  for (const [link, expected] of [
    ...['book', 'menu', 'songs', 'profile', 'shifts', 'donate'].map((tab) => [
      '/app?view=' + tab,
      '/app#' + tab,
    ]),
    ['/app?table=11&view=menu', '/app?table=11#menu'],
    ['/staff?view=reports', '/staff#reports'],
    ['/staff?view=shifts', '/staff#shifts'],
    ['/staff?order=42', '/staff?order=42'],
    ['/staff', '/staff'],
    ['/music', '/music'],
    ['/app', '/app'],
  ]) {
    const { location, requests } = await open(link + launch)
    assert.equal(location.pathname + location.search + location.hash, expected)
    assert.deepEqual(requests, [{ initData: 'test=1' }])
  }
})

test('normal tab changes supersede the launch button; browser links still work', async () => {
  const { location, navigate } = await open('/app?view=book' + launch)
  location.hash = 'profile'
  navigate()
  assert.equal(location.hash, '#profile')
  location.hash = launch
  navigate()
  assert.equal(location.hash, '')
  assert.equal((await open('/app#songs')).location.hash, '#songs')
  assert.equal((await open('/app?view=menu')).location.hash, '#menu')
})
