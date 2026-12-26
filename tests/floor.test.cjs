const { test } = require('node:test')
const assert = require('node:assert/strict')
const fs = require('node:fs')
const vm = require('node:vm')

const app = new vm.Script(fs.readFileSync('cmd/bot/web/club.js', 'utf8'))
function fixture() {
  return {
    me: { id: 1, name: 'Лена', role: 'staff' },
    staff: true,
    desks: Array.from({ length: 11 }, (_, i) => ({
      id: i + 1,
      ps: i < 3,
      seats: i === 10 ? 2 : 6,
    })),
    bookings: [],
    seating: [],
    visits: [],
    orders: [],
  }
}
async function open(state, route = '/staff') {
  const location = new URL(route, 'https://club.test')
  const view = { addEventListener() {} }
  const batch = { scrollIntoView() {} }
  const context = vm.createContext({
    URL,
    URLSearchParams,
    location,
    crypto: require('node:crypto'),
    document: {
      addEventListener() {},
      querySelector(selector) {
        if (selector === '#view') return view
        if (selector === 'nav') return { querySelector: () => null }
        if (selector.startsWith('#batch-'))
          return view.innerHTML.includes('id="' + selector.slice(1) + '"')
            ? batch
            : null
        if (selector.startsWith('form') || selector === 'details[open]')
          return null
        return {}
      },
      querySelectorAll: () => [],
    },
    window: { addEventListener() {} },
    connected: false,
    setInterval() {},
    setTimeout() {},
    clearTimeout() {},
    history: {
      replaceState: (_, title, target) => {
        location.href = target
      },
    },
    fetch: async () => ({ ok: true, json: async () => structuredClone(state) }),
  })
  await app.runInContext(context)
  assert.ok(view.innerHTML, view.textContent)
  return {
    view,
    batch,
    location,
    refresh: () => vm.runInContext('load(true)', context),
  }
}

test('floor shows all tables, the call queue and seating, with no guest or payment details', async () => {
  const state = fixture()
  state.bookings.push({
    desk: 1,
    name: 'Заказчик',
    phone: 'secret-phone',
    comment: 'К 14:15 <b>пожалуйста</b>',
    starts: new Date(Date.now() - 60000),
    ends: new Date(Date.now() + 3600000),
  })
  state.seating.push({ desk: 5, name: 'Посетитель' })
  const { view } = await open(state)
  assert.equal(view.innerHTML.match(/href="#floor-\d+"/g).length, 11)
  assert.match(view.innerHTML, /desk-reserved.*Бронь/)
  assert.match(view.innerHTML, /Звонки · 1/)
  assert.match(view.innerHTML, /Посадка · 1/)
  assert.match(view.innerHTML, /desk-seating" href="#floor-5"/)
  assert.doesNotMatch(view.innerHTML, /<form|secret-phone|Заказчик|Посетитель|пожалуйста/)
  for (const route of ['/staff#floor-bookings', '/staff#floor-1']) {
    const html = (await open(state, route)).view.innerHTML
    assert.match(html, /secret-phone/)
    assert.match(html, /К 14:15 &lt;b&gt;пожалуйста&lt;\/b&gt;/)
  }
  assert.match(
    (await open(state, '/staff#floor-seating')).view.innerHTML,
    /Посетитель/,
  )
  const free = (await open(state, '/staff#floor-11')).view.innerHTML
  assert.match(free, /Стол № 11/)
  assert.match(free, /&quot;desk&quot;:11/)
  assert.doesNotMatch(free, /secret-phone|Посетитель/)
})

test('all visits contribute to the table colour, including during automatic refresh', async () => {
  const state = fixture()
  state.visits.push({ desk: 3, id: 7 }, { desk: 3, id: 8 })
  state.orders.push({ desk: 3, visit: 7, state: 'cancelled' })
  const { view, refresh } = await open(state)
  assert.match(view.innerHTML, /Занято 1 из 11/)
  assert.match(view.innerHTML, /desk-occupied" href="#floor-3"/)
  state.orders.push(
    { desk: 3, visit: 7, state: 'served' },
    { desk: 3, visit: 8, state: 'new' },
  )
  for (const status of ['new', 'accepted', 'ready', 'served', 'cancelled']) {
    state.orders.at(-1).state = status
    await refresh()
    const expected = status === 'cancelled' ? 'served' : status
    assert.ok(view.innerHTML.includes('desk-' + expected + '" href="#floor-3"'))
    assert.equal(view.innerHTML.includes('Всё подано'), expected === 'served')
  }
  state.visits = []
  state.orders = []
  await refresh()
  assert.match(view.innerHTML, /desk-free" href="#floor-3"/)
})

test('a Telegram order link selects just its table and opens the batch', async () => {
  const state = fixture()
  state.visits.push(
    { desk: 4, id: 10, name: 'Ира' },
    { desk: 6, id: 20, name: 'Коля' },
  )
  state.orders.push({
    desk: 4,
    visit: 10,
    state: 'new',
    batch: 55,
    item: 'tea',
  })
  const { view, location, batch } = await open(
    state,
    '/staff?order=55#tgWebAppData=test',
  )
  assert.equal(location.hash, '#floor-4')
  assert.equal(location.search, '')
  assert.ok(batch.open)
  assert.match(view.innerHTML, /Ира/)
  assert.match(view.innerHTML, /Взять в работу/)
  assert.match(view.innerHTML, /Закрыть счёт/)
  assert.doesNotMatch(view.innerHTML, /Коля/)
  state.staff = false
  state.me.role = 'guest'
  const guest = await open(state, '/app#floor-4')
  assert.match(guest.view.innerHTML, /Нет доступа/)
  assert.doesNotMatch(guest.view.innerHTML, /Ира|Коля|Закрыть счёт/)
})
