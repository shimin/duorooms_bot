'use strict'
// No injection, audio capture, cookies or general tab access. activeTab is
// granted for a provider tab only when the DJ clicks our toolbar button.
const origins = new Map([
  ['https://music.yandex.ru', 'music'],
  ['https://radio.yandex.ru', 'radio'],
])
function provider(tab) {
  return tab?.url && origins.get(new URL(tab.url).origin)
}

let pending = Promise.resolve()
function serial(work) {
  const result = pending.then(work)
  pending = result.catch(() => {})
  return result
}
const session = chrome.storage.session
const badge = (tabId, text) => chrome.action.setBadgeText({ tabId, text })
async function switchTab(id, kind, live) {
  const tab = await chrome.tabs.get(id).catch(() => null)
  if (provider(tab) !== kind) {
    await session.remove(kind)
    if (tab) await badge(id, '')
    return 'missing'
  }
  if (tab.mutedInfo.muted === live)
    await chrome.tabs.update(id, { muted: !live })
  await badge(id, live ? 'ON' : 'OFF')
  return tab.audible ? 'active' : 'silent'
}
chrome.action.onClicked.addListener((tab) =>
  serial(async () => {
    const kind = provider(tab)
    if (!kind) {
      await badge(tab.id, '?')
      return
    }
    const old = (await session.get(kind))[kind]
    if (old === tab.id) {
      // Leave the tab quiet on release. The DJ can unmute it in Chrome.
      await switchTab(old, kind, false)
      await badge(old, '')
      await session.remove(kind)
      return
    }
    if (old) {
      if ((await switchTab(old, kind, false)) !== 'missing')
        await badge(old, '')
    }
    await session.set({ [kind]: tab.id })
    await switchTab(tab.id, kind, false)
  }),
)

async function mix(source) {
  const tabs = await session.get(['music', 'radio'])
  const result = { music: 'missing', radio: 'missing' }
  // Silence the old source before enabling the next.
  for (const kind of ['music', 'radio']) {
    if (tabs[kind] && kind !== source)
      result[kind] = await switchTab(tabs[kind], kind, false)
  }
  if (source && tabs[source])
    result[source] = await switchTab(tabs[source], source, true)
  return result
}

let timer
async function release() {
  clearTimeout(timer)
  await mix(null)
  await session.remove(['desk', 'until'])
}
chrome.runtime.onMessageExternal.addListener((msg, sender, reply) => {
  if (!sender.tab || sender.frameId !== 0 || !sender.url) return
  const site = new URL(sender.url)
  if (site.origin !== 'https://2k.partyhard.su' || site.pathname !== '/music')
    return
  if (!['mix', 'release', 'status'].includes(msg?.op)) return
  serial(async () => {
    const { desk, until } = await session.get(['desk', 'until'])
    if (msg.op === 'status') return { ready: true }
    if (desk && desk !== sender.tab.id && until > Date.now())
      return { error: 'busy' }
    if (msg.op === 'release') {
      if (desk === sender.tab.id) await release()
      return { ready: true }
    }
    if (![null, 'music', 'radio'].includes(msg.source))
      return { error: 'source' }
    await session.set({ desk: sender.tab.id, until: Date.now() + 18500 })
    clearTimeout(timer)
    timer = setTimeout(() => serial(release), 18500)
    return mix(msg.source)
  }).then(reply, () => reply({ error: 'tab' }))
  return true
})
chrome.tabs.onRemoved.addListener((id) =>
  serial(async () => {
    const state = await session.get(['desk', 'music', 'radio'])
    if (id === state.desk) await release()
    for (const kind of ['music', 'radio'])
      if (state[kind] === id) await session.remove(kind)
  }),
)
