'use strict'
const device = crypto.randomUUID()
const $ = (s) => document.querySelector(s),
  view = $('#view'),
  path = location.pathname
const params = new URLSearchParams(location.search)
const tableHint = Number(params.get('table')) || 0
let scanOrder = Number(params.get('order')) || 0
const demo = location.origin === 'http://127.0.0.1:12550'
const tg = window.Telegram?.WebApp
const roles = {
  guest: 'Гость',
  staff: 'Кальянщик',
  owner: 'Хозяин',
  admin: 'Администратор',
  dj: 'DJ',
}
const labels = {
  base: 'Клиент',
  top: 'Top',
  vip: 'VIP',
  book: 'Бронь',
  menu: 'Меню',
  songs: 'Музыка',
  profile: 'Мои визиты',
  floor: 'Зал',
  shifts: 'График',
  reports: 'Отчёты',
  supply: 'Табак',
  team: 'Команда',
  music: 'Пульт DJ',
  new: 'Новый',
  accepted: 'В работе',
  ready: 'Готов',
  served: 'Подан',
  cancelled: 'Отмена',
  queued: 'В очереди',
  played: 'Звучал',
  playing: 'В эфире',
  expired: 'Завершён',
  rejected: 'Отклонён',
}
const esc = (s) =>
  String(s ?? '').replace(
    /[&<>"']/g,
    (x) =>
      ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[
        x
      ],
  )
const money = (n) => (Number(n || 0) / 100).toLocaleString('ru-RU') + ' ₽'
const date = (v, time = true) =>
  new Date(v).toLocaleString('ru-RU', {
    timeZone: 'Europe/Moscow',
    day: 'numeric',
    month: 'short',
    ...(time ? { hour: '2-digit', minute: '2-digit' } : {}),
  })
const time = (v) => date(v).slice(-5)
const sum = (arr, key) => arr.reduce((s, x) => s + Number(x[key] || 0), 0)
const row = (a, b = '') =>
  `<div class="row"><div>${a}</div><div>${b}</div></div>`
const card = (title, s, extra = '') =>
  `<section class="card ${extra}"><h3>${title}</h3>${s}</section>`
const grid = (s) => `<div class="grid">${s}</div>`
const stack = (s) => `<div class="stack">${s}</div>`
const text = (s) => `<p>${s}</p>`
const list = (arr, fn, empty = 'Пока пусто') =>
  arr.map((x) => `<div class="item">${fn(x)}</div>`).join('') || text(empty)
const button = (txt, op, params = {}, cls = 'muted') =>
  `<button type="button" class="${cls}" data-action="${esc(JSON.stringify({ op, ...params }))}">${txt}</button>`
const field = (label, key, type = 'text', value = '', props = 'required') =>
  `<label>${label}<input name="${key}" type="${type}" value="${esc(value)}" ${props}></label>`
const check = (label, key = 'ps') =>
  `<label><input type="checkbox" name="${key}"> ${label}</label>`
const opts = (label, name, entries, v) =>
  `<label>${label}<select name="${name}" required>${entries.map(([key, title]) => `<option value="${esc(key)}" ${key == v ? 'selected' : ''}>${esc(title)}</option>`).join('')}</select></label>`
const form = (op, inputs, title, params = {}) =>
  `<form data-form="${esc(JSON.stringify({ op, ...params }))}">${inputs}<button>${title}</button></form>`
const details = (label, inside) =>
  `<details><summary>${label}</summary>${inside}</details>`
const tag = (x) => `<span class="tag">${x}</span>`
let S,
  tab,
  filter = '',
  toastTimer,
  busy = false,
  reschedule = 0
function notify(s) {
  clearTimeout(toastTimer)
  $('#toast').textContent = s
  $('#toast').hidden = false
  toastTimer = setTimeout(() => ($('#toast').hidden = true), 4200)
}
async function request(url, body, headers = {}, keepalive = false) {
  const response = await fetch(url, {
    keepalive,
    headers: { 'X-Club': '1', 'X-Device': device, ...headers },
    ...(body !== undefined
      ? {
          method: 'POST',
          body:
            body instanceof File || body instanceof FormData
              ? body
              : JSON.stringify(body),
        }
      : {}),
  })
  if (!response.ok) {
    const e = new Error(await response.text())
    e.code = response.status
    if (e.code === 401 && S)
      clearSession(
        'Сеанс завершён. Откройте бота для повторного входа.',
      )
    throw e
  }
  return response.json()
}
let loadNumber = 0,
  deferredQueue = false,
  nextFloorChange = Infinity
async function load(silent = false, month = S?.month) {
  const current = ++loadNumber
  const params = new URLSearchParams(filter)
  if (month) params.set('month', month)
  if (location.hash === '#donate') params.set('donate', '1')
  const s = await request('/api/state' + (params.size ? '?' + params : ''))
  if (current !== loadNumber) return
  const unchanged =
    silent &&
    !deferredQueue &&
    !(tab === 'floor' && Date.now() >= nextFloorChange) &&
    JSON.stringify(s) === JSON.stringify(S)
  if (silent && connected && s.dj && s.me.id === S.me.id && tab === 'music') {
    if (unchanged) return
    if ($('details[open]') || $('form :focus')) {
      deferredQueue = true
      S.queue = s.queue
      S.mode = s.mode
      syncDeck()
      return
    }
  }
  if (
    silent &&
    s.dj === S.dj &&
    s.me.id === S.me.id &&
    (unchanged ||
      $('form :focus') ||
      $('details[open]') ||
      $('form [name=ps]:checked') ||
      (tab === 'floor' &&
        [...document.querySelectorAll('.shares')].some(
          (x) =>
            !x.closest('form').elements.qty.readOnly &&
            x.closest('form').elements.qty.value !== '1',
        )))
  )
    return
  deferredQueue = false
  S = s
  render()
}
function clearSession(message = '') {
  ++loadNumber
  disconnect()
  S = null
  selectedDay = null
  filter = ''
  cart = []
  cartVisit = null
  reschedule = 0
  $('nav').replaceChildren()
  $('#account').replaceChildren()
  $('#deck').hidden = true
  $('#toast').hidden = true
  login(message)
}
function login(message = '') {
  view.innerHTML = card(
    'Вход через Telegram',
    (message ? text(esc(message)) : '') +
      text('В боте выберите «Помощь» → «Вход с ПК». Введите код здесь в течение трёх минут.') +
      form('login', field('Код', 'code', 'password'), 'Войти') +
      '<p><a href="__BOT__" target="_blank" rel="noopener noreferrer">Открыть бота ↗</a></p>',
    'login',
  )
}
const floorRoute = /^floor-(\d+|bookings|seating)$/
function normalizeRoute() {
  // Telegram puts launch parameters after #. Only a plain tab name belongs
  // to our router. Resolve the button once, then let normal hash navigation win.
  const url = new URL(location.href)
  const section =
    url.searchParams.get('view') || url.hash.slice(1).split(/[?&]/, 1)[0]
  url.searchParams.delete('view')
  url.hash = /^[a-z]+$/.test(section) || floorRoute.test(section) ? section : ''
  if (url.href !== location.href) history.replaceState(history.state, '', url.href)
}
async function init() {
  const initData = tg?.initData
  normalizeRoute()
  if (demo) {
    $('#demo').innerHTML =
      'Демо · ' +
      ['Клиент', 'Top', 'VIP', 'Смена', 'Админ', 'Хозяин', 'DJ']
        .map((x, i) => `<a href="#" data-demo="${101 + i}">${x}</a>`)
        .join('')
  } else {
    tg?.ready()
    if (initData) {
      try {
        await request('/api/login', { initData })
      } catch (e) {
        login()
        notify(e.message)
        return
      }
    }
  }
  try {
    await load()
  } catch (e) {
    if (e.code !== 401) {
      view.textContent = e.message
      return
    }
    try {
      if (demo)
        await request(
          '/demo?id=' +
            (path === '/staff' ? 106 : path === '/music' ? 107 : 101),
          {},
        )
      else return login()
      await load()
    } catch (e) {
      login()
      notify(e.message)
    }
  }
}
function render() {
  const u = S.me
  $('#account').innerHTML =
    esc(u.name) + ' · ' + (u.role === 'guest' ? labels[u.tier] : roles[u.role])
  const tabs = ['book', 'menu']
  if (!S.staff) tabs.push('shifts')
  tabs.push('songs', 'profile')
  if (S.staff) tabs.push('floor', 'shifts')
  if (S.staff || u.role === 'staff') tabs.push('reports')
  if (S.staff) tabs.push('supply')
  if (S.manage) tabs.push('team')
  if (S.dj) tabs.push('music')
  const section = location.hash.slice(1)
  let floorPage = floorRoute.exec(section)?.[1]
  const wasFloor = tab === 'floor'
  tab =
    (floorPage ? 'floor' : section) ||
    (path === '/music'
      ? 'music'
      : path === '/staff'
        ? u.paused && !S.staff
          ? 'shifts'
          : 'floor'
        : 'book')
  if (tab === 'floor' && !S.staff && u.paused) tab = 'shifts'
  $('nav').innerHTML = tabs
    .map(
      (t) =>
        `<a href="#${t}" class="${tab === t ? 'active' : ''}">${labels[t]}</a>`,
    )
    .join('')
  const nav = $('nav'),
    active = nav.querySelector('.active')
  if (active && nav.scrollWidth > nav.clientWidth)
    nav.scrollLeft +=
      active.getBoundingClientRect().left -
      nav.getBoundingClientRect().left -
      (nav.clientWidth - active.offsetWidth) / 2
  $('#deck').hidden = tab !== 'music' || !S.dj
  if (connected && $('#deck').hidden) stopDeck()
  if (tab === 'donate') return showDonation()
  if (!tabs.includes(tab)) {
    view.innerHTML = text('Нет доступа. Выберите доступный раздел.')
    return
  }
  if (tab === 'floor' && !wasFloor) tg?.expand?.()
  if (tab === 'floor' && scanOrder) {
    // A Telegram order QR must open the right table before looking for its batch.
    const order = S.orders.find((x) => x.batch === scanOrder)
    if (order) floorPage = String(order.desk)
    const url = new URL(location.href)
    url.searchParams.delete('order')
    url.hash = floorPage ? 'floor-' + floorPage : 'floor'
    history.replaceState(history.state, '', url.href)
  }
  view.innerHTML =
    (tab === 'floor' ? '' : '<h1>' + labels[tab] + '</h1>') +
    {
      book,
      menu,
      profile,
      floor: () => floor(floorPage),
      shifts,
      reports,
      supply,
      team,
      songs: () => songs(false),
      music: () => songs(true),
    }[tab]()
  if (tab === 'book') available(true)
  if (tab === 'floor' && scanOrder) {
    const target = $('#batch-' + scanOrder)
    if (target) {
      target.open = true
      target.scrollIntoView({ block: 'center' })
    } else notify('Заказ уже закрыт или недоступен')
    scanOrder = 0
  }
  if (tab === 'music') syncDeck()
  if (tab === 'team') setPrices(true)
}
function showDonation() {
  const data = S.donation
  if (!data) {
    view.innerHTML =
      text('Этот раздел сейчас недоступен.') +
      '<a href="#book">Вернуться к брони</a>'
    return
  }
  // Keep the open dialog and focus intact during background refreshes.
  if (
    $('#donation[open] a')?.href === data.url &&
    $('#donation-phone')?.value === data.phone
  )
    return
  const number = data.phone.replace(
    /^(\+7)(\d{3})(\d{3})(\d{2})(\d{2})$/,
    '$1 $2 $3-$4-$5',
  )
  view.innerHTML = `
    <dialog id="donation" aria-labelledby="donation-title">
      <div class="row"><span class="eyebrow">2K семья</span>
        <button type="button" class="muted" aria-label="Закрыть" autofocus>×</button></div>
      <h2 id="donation-title">Разработчику на еду 🍜</h2>
      <img width="220" height="220" alt="QR-код сбора в Т-Банке" src="data:image/png;base64,${data.qr}">
      <a class="primary" href="${esc(data.url)}" target="_blank" rel="noopener noreferrer">Помочь в Т-банке <span aria-hidden="true">↗</span></a>
      <p>Или по СБП в Т-Банк</p>
      <button type="button" class="muted" id="donation-phone" value="${esc(data.phone)}">
        <span>${esc(number)}</span><span role="status">Копировать</span>
      </button>
    </dialog>`
  const dialog = $('#donation')
  dialog.querySelector('button').onclick = () => dialog.close()
  dialog.onclose = () => {
    if (!S || location.hash !== '#donate') return
    delete S.donation
    location.replace('#book')
    if (tg?.initData) tg.close?.()
  }
  dialog.querySelector('a').onclick = (e) => {
    if (tg?.initData && tg.openLink) {
      e.preventDefault()
      tg.openLink(data.url)
    }
  }
  const copy = $('#donation-phone')
  copy.onclick = async () => {
    const status = copy.querySelector('[role=status]')
    try {
      await navigator.clipboard.writeText(data.phone)
      status.textContent = 'Скопировано'
    } catch {
      status.textContent = 'Выделено'
      const range = document.createRange()
      range.selectNodeContents(copy.firstElementChild)
      window.getSelection().removeAllRanges()
      window.getSelection().addRange(range)
    }
  }
  tg?.expand?.()
  dialog.showModal()
}
const myVisit = () => S.visits.find((x) => x.uid === S.me.id)
const deskSelect = (selected = 0) =>
  opts(
    'Стол',
    'desk',
    S.desks.map((d) => [
      d.id,
      '№ ' +
        d.id +
        (d.ps ? ' • PS' : '') +
        ' · ' +
        d.seats +
        (d.seats === 2 ? ' места' : ' мест'),
    ]),
    selected,
  )
const bookingComment = (x) =>
  x.comment
    ? '<p class="booking-comment"><b>Комментарий</b> · ' + esc(x.comment) + '</p>'
    : ''
function book() {
  const mine = S.bookings.filter((b) => b.uid === S.me.id),
    b = mine.find((x) => x.id === reschedule)
  const days = S.hours
    .filter((x) => new Date(x.ends) > new Date(Date.now() + 7200000))
    .slice(0, 31)
  return grid(
    card(
      b ? 'Перенести бронь' : 'Стол на два часа',
      text(
        'Чебоксары · время московское. Ночные часы подписаны датой следующего дня.',
      ) +
        form(
          'book',
          opts(
            'Дата',
            'day',
            days.map((x) => [x.day, date(x.starts, false)]),
            days.find(
              (d) =>
                b &&
                Date.parse(d.starts) <= Date.parse(b.starts) &&
                Date.parse(b.starts) < Date.parse(d.ends),
            )?.day,
          ) +
            '<div class="date">' +
            opts('Начало', 'clock', []) +
            opts(
              'Гостей',
              'seats',
              [1, 2, 3, 4, 5, 6].map((n) => [n, n]),
              b?.guests || 2,
            ) +
            '</div>' +
            check('С PlayStation') +
            '<div id="options"></div>' +
            '<div class="booking-note">' +
            '<label for="booking-comment">Комментарий <span>· необязательно</span></label>' +
            '<p id="comment-example">Например, «Приготовьте кальян к 14:15»</p>' +
            '<textarea id="booking-comment" name="comment" rows="2" maxlength="300" aria-describedby="comment-example">' +
            esc(b?.comment) +
            '</textarea></div>',
          b ? 'Подтвердить перенос' : 'Запросить бронь',
          { id: b?.id || 0 },
        ) +
        (b
          ? button('Оставить как есть', 'change', { id: 0 })
          : text('После проверки заявки бот сообщит о подтверждении.')),
      b ? 'rescheduling' : '',
    ) +
      card(
        'Мои брони',
        list(
          mine,
          (x) =>
            row('<b>Стол № ' + x.desk + '</b>', tag(x.guests + ' чел.')) +
            text(date(x.starts) + ' — ' + time(x.ends)) +
            bookingComment(x) +
            text(
              x.confirmed
                ? 'Бронь подтверждена'
                : 'Ожидает подтверждения. Мы перезвоним вам.',
            ) +
            '<div class="controls">' +
            button('Перенести', 'change', { id: x.id }) +
            button('Отменить', 'cancel', { id: x.id }, 'muted warn') +
            '</div>',
          'Предстоящих броней пока нет',
        ),
      ),
  )
}
function available(initial = false) {
  const f = $('#view form'),
    s = S.hours.find((x) => x.day === f.elements.day.value),
    clock = f.elements.clock
  const current =
    initial && S.bookings.find((x) => x.id === reschedule && x.uid === S.me.id)
  if (current)
    f.elements.ps.checked = !!S.desks.find((d) => d.id === current.desk)?.ps
  const desk = current?.desk || f.elements.desk?.value
  const prev = current
    ? new Date(Date.parse(current.starts) + 10800000).toISOString().slice(0, 16)
    : clock.value
  let options = ''
  if (s)
    for (
      let ms = Date.parse(s.starts);
      ms + 7200000 <= Date.parse(s.ends);
      ms += 900000
    ) {
      if (ms <= Date.now()) continue
      const local = new Date(ms + 10800000).toISOString().slice(0, 16)
      options += `<option value="${local}" ${prev === local ? 'selected' : ''}>${time(ms)}${local.slice(0, 10) !== s.day ? ' · ' + date(ms, false) : ''}</option>`
    }
  clock.innerHTML = options
  const start = Date.parse(clock.value + ':00+03:00')
  const choices = S.desks
    .filter(
      (d) =>
        d.ps === f.elements.ps.checked &&
        d.seats >= +f.elements.seats.value &&
        !S.availability.some(
          (b) =>
            b.desk === d.id &&
            b.mine !== reschedule &&
            Date.parse(b.starts) < start + 7200000 &&
            Date.parse(b.ends) > start,
        ),
    )
    .sort((a, b) => a.seats - b.seats)
  const valid = choices.length && options
  $('#options').innerHTML = valid
    ? opts(
        'Свободный стол',
        'desk',
        choices.map((x) => [
          x.id,
          'Стол № ' +
            x.id +
            ' · ' +
            x.seats +
            (x.seats === 2 ? ' места' : ' мест'),
        ]),
        desk,
      )
    : text(
        'Нет свободных столов. Выберите другое время или измените параметры.',
      )
  f.querySelector('button').disabled = !valid
}
const item = (x) =>
  ({ hookah: 'Кальян', tea: 'Чай', set: 'Кальян + чай' })[x.item] +
  (x.tea ? ' · ' + (x.tea === 'black' ? 'чёрный' : 'зелёный') : '')

function split(total, n) {
  if (!Number.isInteger(n) || n < 1 || n > 100)
    return 'Выберите от 1 до 100 человек'
  const low = Math.floor(total / n),
    extra = total % n
  if (n === 1) return 'Целиком · ' + money(total)
  return (
    (extra ? extra + ' × ' + money(low + 1) + ' и ' : '') +
    (n - extra) +
    ' × ' +
    money(low)
  )
}
function paymentPanel(v) {
  if (v.party && v.party !== v.id)
    return text('Общий счёт закрывается у гостя со счётом №' + v.party)
  const total = v.shared_due ?? v.due
  const n = v.shares || 1
  const method = opts('Оплата на месте', 'value', [
    ['cash', 'Наличные'],
    ['card', 'Карта'],
    ['transfer', 'Перевод'],
  ])
  const controls =
    method +
    field(
      'Разделить поровну · человек',
      'qty',
      'number',
      n,
      v.received ? 'readonly' : 'required min="1" max="100"',
    ) +
    '<p class="shares" data-total="' +
    total +
    '">' +
    split(total, n) +
    '</p>'
  const partial =
    '<button class="muted part" ' +
    (v.received ? '' : 'hidden') +
    '>Принять долю ' +
    (v.received + 1) +
    '</button>'
  return (
    form(
      'pay',
      controls + (v.received ? '' : partial),
      v.received
        ? 'Принять долю ' + (v.received + 1) + ' из ' + n
        : 'Закрыть счёт',
      { id: v.id, amount: total, revision: v.received },
    ) +
    (v.party || v.received
      ? ''
      : form('move', deskSelect(), 'Пересадить', { id: v.id }))
  )
}
function groupItems(lines) {
  const groups = new Map()
  for (const x of lines) {
    const name =
      (x.item === 'tea' ? '🍵 ' : x.item === 'set' ? '💨 🍵 ' : '💨 ') +
      item(x) +
      (x.state === 'cancelled' ? ' · отменено' : '')
    groups.set(name, (groups.get(name) || 0) + 1)
  }
  return [...groups].map(([n, q]) => text(n + ' × ' + q)).join('')
}
function bill(v, staff = false) {
  const orders = S.orders.filter((o) => o.visit === v.id)
  const next = {
    new: ['Принять', 'accepted'],
    accepted: ['Готово', 'ready'],
    ready: ['Подать', 'served'],
  }
  const state = pendingState(orders)
  const batches = [...new Set(orders.map((o) => o.batch).filter(Boolean))]
  const cards = batches
    .map((id) => {
      const lines = orders.filter((o) => o.batch === id)
      const title = staff ? 'Заказ №' + id : 'Показать заказ №' + id + ' · QR'
      return (
        '<details id="batch-' +
        id +
        '"><summary>' +
        title +
        '</summary><b>Стол №' +
        v.desk +
        ' · ' +
        money(sum(lines, 'total')) +
        '</b>' +
        groupItems(lines) +
        (staff
          ? lines.some((x) => x.state === 'new')
            ? button('Взять в работу', 'acceptBatch', { id }, '')
            : ''
          : '<img loading="lazy" width="180" style="max-width:100%" alt="QR заказа" src="/api/order-qr/' +
            id +
            '">') +
        '</details>'
      )
    })
    .join('')
  return card(
    (staff ? '' : 'Стол № ' + v.desk + ' · ') + esc(v.name),
    text('С ' + time(v.started) + ' · №' + v.id) +
      cards +
      list(
        orders,
        (x) =>
          row(
            (x.batch ? '№' + x.batch + ' · ' : '') + item(x),
            money(x.total),
          ) +
          text(
            (!staff && x.state === 'new'
              ? 'Ожидает принятия'
              : labels[x.state]) + (x.reason ? ' · ' + esc(x.reason) : ''),
          ) +
          (staff && next[x.state]
            ? '<div class="controls">' +
              button(
                next[x.state][0],
                'advance',
                { id: x.id, value: next[x.state][1] },
                '',
              ) +
              button('Отменить', 'reject', { id: x.id }) +
              '</div>'
            : ''),
      ) +
      row(
        v.party ? 'Свои позиции' : '<b>Итого</b>',
        '<b>' + money(v.due) + '</b>',
      ) +
      (v.party
        ? row('<b>Общий счёт №' + v.party + '</b>', money(v.shared_due))
        : '') +
      (v.received
        ? text(
            'Получено ' +
              v.received +
              ' из ' +
              v.shares +
              ' долей · ' +
              money(v.collected) +
              ' · осталось ' +
              money((v.shared_due ?? v.due) - v.collected),
          )
        : '') +
      (staff ? paymentPanel(v) : ''),
    staff && state ? 'pending-' + state : '',
  )
}
let cart = [],
  cartVisit,
  selectedTable = tableHint,
  cartKey
function walkIn() {
  const pending = S.seating.find((x) => x.uid === S.me.id)
  if (pending)
    return card(
      'Стол №' + pending.desk,
      text(
        'Ожидаем подтверждения посадки · ' +
          (pending.shared ? 'общий счёт' : 'отдельный счёт'),
      ) + button('Отменить заявку', 'cancelSeat', { id: pending.id }),
    )
  const desk = S.desks.find((d) => d.id === selectedTable) || S.desks[0]
  if (!desk) return text('Нет активных столов')
  const taken = S.tables.some((x) => x.desk === desk.id)
  return grid(
    card(
      'Я за столом',
      text('Отправьте заявку и дождитесь подтверждения сотрудника.') +
        form(
          'requestSeat',
          deskSelect(desk.id) +
            (taken
              ? check('Присоединиться к общему счёту') +
                text('Оставьте без отметки для отдельного счёта.')
              : ''),
          'Подтвердить номер стола',
        ),
    ) +
      card(
        'Заказ после посадки',
        text(
          'Номер гостя — ' +
            S.me.id +
            '. Если вы бронировали стол, назовите его сотруднику.',
        ) + '<a href="#book">Мои брони →</a>',
      ),
  )
}
function menu() {
  const v = myVisit(),
    u = S.me
  if (!v) return walkIn()
  if (v.received)
    return stack(
      text('Идёт расчёт по долям. Приём заказов завершён.') + bill(v),
    )
  if (v.id !== cartVisit) {
    cart = []
    cartVisit = v.id
    cartKey = crypto.randomUUID()
  }
  const now = new Date(Date.now() + 10800000)
  const daytime = now.getUTCHours() >= 12 && now.getUTCHours() < 18
  let credits = S.orders
    .filter(
      (x) =>
        x.visit === v.id &&
        x.promo &&
        x.state !== 'cancelled' &&
        new Date(Date.parse(x.created) + 10800000)
          .toISOString()
          .slice(0, 10) === now.toISOString().slice(0, 10),
    )
    .reduce(
      (k, x) =>
        Math.max(0, k + (x.item === 'hookah' ? 1 : x.item === 'tea' ? -1 : 0)),
      0,
    )
  let total = 0,
    saved = 0
  const contents = cart
    .map(({ value, tea, qty }, i) => {
      const h = value === 'tea' ? 0 : qty,
        t = value === 'hookah' ? 0 : qty
      const free = daytime ? Math.min(t, credits + h) : 0
      credits += h - free
      const charge = h * u.hookah + (t - free) * u.tea
      total += charge
      saved += free * u.tea
      return (
        '<div class="item">' +
        row(item({ item: value, tea }) + ' × ' + qty, money(charge)) +
        '<div class="controls">' +
        button('−', 'cartQty', { i, delta: -1 }) +
        button('+', 'cartQty', { i, delta: 1 }) +
        button('Убрать', 'cartQty', { i, delta: -qty }) +
        '</div></div>'
      )
    })
    .join('')
  const tea = opts('Чай', 'tea', [
    ['black', 'Чёрный'],
    ['green', 'Зелёный'],
  ])
  return stack(
    (u.offerUntil
      ? tag('Спеццены по ' + date(u.offerUntil, false) + ' включительно')
      : '') +
      text(
        'С 12:00 до 18:00 один чай к каждому кальяну бесплатно. Можно дозаказать до 18:00 в этом же счёте.',
      ) +
      grid(
        [
          ['hookah', 'Кальян', u.hookah],
          ['tea', 'Чай', daytime && credits ? 0 : u.tea],
          ['set', 'Кальян + чай', u.hookah + (daytime ? 0 : u.tea)],
        ]
          .map(([value, label, cost]) =>
            card(
              label,
              '<div class="metric">' +
                money(cost) +
                '</div>' +
                form('addItem', value === 'hookah' ? '' : tea, 'Добавить', {
                  value,
                }),
              'product',
            ),
          )
          .join(''),
      ) +
      card(
        'Корзина · стол №' + v.desk,
        contents
          ? contents +
              (saved ? text('Скидка на чай −' + money(saved)) : '') +
              row('К отправке', money(total)) +
              button('Отправить заказ', 'cart', { id: v.id, amount: total }, '')
          : text('Выберите позиции, затем отправьте заказ.'),
      ) +
      bill(v),
  )
}
function profile() {
  const s = S.stats[0],
    sub = S.preferences[0].announcements
  return stack(
    grid(
      card(
        'Визиты',
        text(s.visits + ' визитов · ' + Math.floor(s.seconds / 60) + ' минут'),
      ) +
        card('Заказы', text(s.orders + ' позиций · ' + money(s.spent))) +
        card('Музыка', text(s.music + ' заявок · ' + s.played + ' проиграно')),
    ) +
      card(
        'Гость № ' + S.me.id,
        text('Категория · ' + labels[S.me.tier]) +
          '<div class="controls">' +
          button(
            sub ? 'Отключить анонсы' : 'Получать анонсы смен',
            'announcements',
            { ps: !sub },
          ) +
          (S.notify || S.me.marketing
            ? button(
                S.me.marketing ? 'Отключить акции' : 'Подписаться на акции',
                'subscribe',
                { ps: !S.me.marketing },
              )
            : '') +
          button('Выйти', 'logout') +
          '</div>' +
          (S.me.role === 'guest' && !demo
            ? details(
                'Телефон и членство',
                text(
                  'Отзыв согласия удалит номер, завершит все сеансы, отключит подписки и отменит все брони без посадки. Текущий счёт останется к оплате на месте.',
                ) +
                  text(
                    'При повторной регистрации будет действовать базовая категория. Top и VIP назначаются заново.',
                  ) +
                  button(
                    'Отозвать согласие и остановить членство',
                    'withdraw',
                    {},
                    'muted warn',
                  ),
              )
            : ''),
      ) +
      spending() +
      grid(
        card(
          'История визитов',
          list(
            S.history,
            (x) =>
              row(date(x.started) + ' · стол №' + x.desk, money(x.paid)) +
              text(
                x.items +
                  ' позиций · ' +
                  Math.round(
                    (Date.parse(x.ended) - Date.parse(x.started)) / 60000,
                  ) +
                  ' мин.',
              ),
          ),
        ) +
          card(
            'Мои треки',
            list(S.songs, (x) => row(esc(x.title), labels[x.state])),
          ),
      ),
  )
}
const person = (arr, name = 'uid', v) =>
  opts(
    'Участник',
    name,
    arr.map((x) => [x.id, x.name + ' · ' + x.id]),
    v,
  )
const workers = () =>
  S.people.filter((m) => ['staff', 'admin', 'owner'].includes(m.role))
const rub = (label, key, val = '') =>
  field(label + ' · ₽', key, 'number', val, 'min="0" step="0.01" required')
function pendingState(orders) {
  return ['new', 'ready', 'accepted'].find((state) =>
    orders.some((x) => x.state === state),
  )
}
function deskStatus(orders, occupied, seating, booking) {
  const state = pendingState(orders)
  if (state)
    return [
      state,
      { new: 'Новый заказ', ready: 'К подаче', accepted: 'В работе' }[state],
    ]
  if (orders.some((x) => x.state === 'served')) return ['served', 'Всё подано']
  if (occupied) return ['occupied', 'Без заказа']
  if (seating) return ['seating', 'Посадка']
  if (booking) return ['reserved', 'Бронь ' + time(booking.starts)]
  return ['free', 'Свободен']
}
function deskTile(d, occupied, booking) {
  const atDesk = (x) => x.desk === d.id
  const seating = S.seating.filter(atDesk).length
  const [state, label] = deskStatus(
    S.orders.filter(atDesk),
    occupied,
    seating,
    booking,
  )
  const badge =
    seating && occupied
      ? '<span class="desk-request">+' + seating + '</span>'
      : d.ps
        ? '<span class="desk-ps">PS</span>'
        : ''
  return (
    '<a class="desk-tile desk-' +
    state +
    '" href="#floor-' +
    d.id +
    '" aria-label="Стол ' +
    d.id +
    (d.ps ? ' с PS' : '') +
    ' · ' +
    label +
    (seating ? ' · Заявок на посадку ' + seating : '') +
    '">' +
    '<span class="desk-number">' +
    d.id +
    badge +
    '</span>' +
    '<span class="desk-status">' +
    label +
    '</span></a>'
  )
}
function floorOverview() {
  const occupied = new Set(S.visits.map((x) => x.desk))
  const reserved = new Map()
  const now = Date.now()
  // A booking can start or end between polls even when the API data is unchanged.
  nextFloorChange = Infinity
  for (const booking of S.bookings) {
    const start = Date.parse(booking.starts), end = Date.parse(booking.ends)
    if (start > now) nextFloorChange = Math.min(nextFloorChange, start)
    else if (end > now) {
      reserved.set(booking.desk, booking)
      nextFloorChange = Math.min(nextFloorChange, end)
    }
  }
  const calls = S.bookings.filter((x) => !x.confirmed).length
  const seat = S.seating.length
    ? '<a href="#floor-seating" class="seat-link">Посадка · ' +
      S.seating.length +
      '</a>'
    : ''
  return (
    '<div class="floor-top"><h1>Зал</h1><span>Занято ' +
    occupied.size +
    ' из ' +
    S.desks.length +
    '</span>' +
    seat +
    '</div>' +
    '<div class="desk-grid">' +
    S.desks.map((d) => deskTile(d, occupied.has(d.id), reserved.get(d.id))).join('') +
    '<a class="desk-tile desk-bookings' +
    (calls ? ' has-calls' : '') +
    '" href="#floor-bookings">' +
    '<span class="desk-number">Брони</span><span class="desk-status">' +
    (calls ? 'Звонки · ' + calls : 'Всего · ' + S.bookings.length) +
    '</span></a></div>'
  )
}
function floor(page) {
  if (!page) return floorOverview()
  nextFloorChange = Infinity
  const heading = (title, hint = '') =>
    '<div class="floor-top floor-back"><a href="#floor">‹ Зал</a><h1>' +
    title +
    '</h1><span>' +
    hint +
    '</span></div>'
  if (page === 'bookings')
    return (
      heading('Брони') +
      card('Все столы', list(S.bookings, bookingRow, 'Броней нет'))
    )
  if (page === 'seating')
    return (
      heading('Посадка') +
      card('Заявки на посадку', list(S.seating, seatingRow, 'Новых заявок нет'))
    )

  const desk = S.desks.find((d) => d.id === Number(page))
  if (!desk) return heading('Стол недоступен')
  const atDesk = (x) => x.desk === desk.id
  const visits = S.visits.filter(atDesk)
  const bookings = S.bookings.filter(atDesk)
  const seating = S.seating.filter(atDesk)
  const walkIn = form(
    'seat',
    field('Номер гостя', 'uid', 'number') +
      '<label><input type="checkbox" name="ps" required> Возраст проверен</label>',
    'Открыть визит',
    { desk: desk.id },
  )
  return (
    heading(
      'Стол № ' + desk.id,
      (desk.ps ? 'PS · ' : '') +
        desk.seats +
        (desk.seats === 2 ? ' места' : ' мест'),
    ) +
    stack(
      (seating.length
        ? card('Заявки на посадку', list(seating, seatingRow))
        : '') +
        (visits.length ? grid(visits.map((v) => bill(v, true)).join('')) : '') +
        (bookings.length ? card('Брони', list(bookings, bookingRow)) : '') +
        (visits.length || seating.length || bookings.length
          ? details('Гость без брони', walkIn)
          : card('Гость без брони', walkIn)),
    )
  )
}
function bookingRow(x) {
  return (
    row(esc(x.name) + ' · ' + date(x.starts), tag('№' + x.desk)) +
    text(x.guests + ' гостей') +
    bookingComment(x) +
    (x.confirmed
      ? '<div class="controls">' +
        button('Посадить', 'seat', { id: x.id }) +
        (Date.parse(x.starts) <= Date.now()
          ? button('Не пришли', 'missed', { id: x.id }, 'muted warn')
          : '') +
        '</div>'
      : text(
          x.phone
            ? 'Перезвонить · <a href="tel:' +
                esc(x.phone) +
                '">' +
                esc(x.phone) +
                '</a>'
            : 'Ожидает подтверждения · телефон недоступен',
        ) +
        '<div class="controls">' +
        button('Подтвердить', 'bookingDecision', { id: x.id, ps: true }, '') +
        (x.retry_at
          ? text('Повторный звонок в ' + time(x.retry_at))
          : Date.parse(x.ends) > Date.now() + 900000
            ? button('Не дозвонился', 'retryBooking', { id: x.id })
            : '') +
        button('Отклонить', 'bookingDecision', {
          id: x.id,
          ps: false,
        }) +
        '</div>')
  )
}
function seatingRow(x) {
  return (
    row(esc(x.name), tag('Стол №' + x.desk)) +
    text(
      (x.shared ? 'Общий счёт' : 'Отдельный счёт') + ' · проверьте возраст',
    ) +
    '<div class="controls">' +
    button('Посадить · 18+', 'seatOK', { id: x.id }, '') +
    button('Отклонить', 'seatNo', { id: x.id }) +
    '</div>'
  )
}
let selectedDay
const shiftTime = (x) => time(x.starts) + '–' + time(x.ends)
const shiftTitle = (x) => date(x.starts, false) + ' · ' + shiftTime(x)
const upcoming = (x) => !x.closed && Date.parse(x.starts) > Date.now()

function swapChoices(uid, other) {
  const shifts = S.shifts.filter((x) => x.worker === uid && upcoming(x))
  const options = shifts.length
    ? opts(
        'Взамен',
        'other',
        [
          ...shifts.map((x) => [x.id, shiftTitle(x)]),
          [0, 'Передать без обмена'],
        ],
        other,
      )
    : text(
        'У этого сотрудника нет предстоящих смен. Можно предложить только замену.',
      )
  return (
    options +
    '<button>' +
    (shifts.length && other !== 0 ? 'Предложить обмен' : 'Предложить замену') +
    '</button>'
  )
}

function swapForm(x) {
  const available = new Set(S.shifts.filter(upcoming).map((s) => s.worker))
  const colleagues = activeWorkers()
    .filter((p) => p.id !== S.me.id)
    .sort((a, b) => Number(available.has(b.id)) - Number(available.has(a.id)))
  if (!colleagues.length)
    return text('В команде пока нет других сотрудников для обмена.')
  const pending = colleagues.find((p) => p.id === x.swap_to)
  const uid = (pending || colleagues[0]).id
  const other = pending ? x.swap_shift || 0 : undefined
  return (
    '<form class="swap" data-form="' +
    esc(JSON.stringify({ op: 'swap', id: x.id })) +
    '">' +
    (pending ? text('Ждём ответа · ' + esc(pending.name)) : '') +
    opts(
      'Кому предложить',
      'uid',
      colleagues.map((p) => [p.id, p.name]),
      uid,
    ) +
    '<div class="return-options">' +
    swapChoices(uid, other) +
    '</div></form>'
  )
}

function announcement(x) {
  const photo = x.preview ? '/api/shift-photo/' + x.id : ''
  const photoLabel = x.photo ? 'Заменить фото' : '＋ Добавить фото'
  return (
    '<h4>Анонс смены</h4>' +
    (x.inherited
      ? text(
          'Подставлен ваш последний одобренный анонс. Можно оставить его или заменить.',
        )
      : '') +
    form(
      'intro',
      `<label class="photo-picker">
        <img loading="lazy" alt="Предпросмотр анонса" data-saved="${photo}" ${photo ? 'src="' + photo + '"' : 'hidden'}>
        <span><strong data-label="${photoLabel}">${photoLabel}</strong>
          <span>${x.photo && !photo ? 'Есть фото из Telegram · ' : ''}JPEG или PNG до 8 МБ</span></span>
        <input type="file" name="picture" accept="image/jpeg,image/png">
      </label>
      <label>Текст анонса<textarea name="text" rows="3" placeholder="Напишите пару слов о смене…">${esc(x.intro)}</textarea></label>` +
        field(
          'Telegram или Instagram · необязательно',
          'link',
          'url',
          x.link,
          'placeholder="https://…"',
        ) +
        `<div class="post-footer">${esc(S.me.name)}<br>Бронь: 37-62-18<br>Строго 18+</div>
      <label><input type="checkbox" name="ps" ${x.approved ? 'checked' : ''}> Публиковать за час до начала этой смены и повторять для моих следующих смен без своего анонса</label>`,
      x.approved ? 'Сохранить анонс' : 'Сохранить черновик',
      { id: x.id },
    )
  )
}

function publishedAnnouncement(post) {
  if (!post) return ''
  const author = esc(post.author)
  const profile = /^https:\/\/(t\.me|(?:www\.)?instagram\.com)\//.test(
    post.link,
  )
    ? `<a href="${esc(post.link)}" target="_blank" rel="noopener noreferrer">${author} ↗</a>`
    : author
  return `<article class="published-post" aria-label="Опубликованный анонс">
    <img loading="lazy" src="${esc(post.photo)}" alt="Фото к анонсу · ${author}">
    <div class="post-copy">${esc(post.intro)}</div>
    <div class="post-footer">${profile}<br>Бронь: 37-62-18<br>Строго 18+</div>
  </article>`
}

function currentHandover() {
  const x = S.shifts.find(
    (s) =>
      !s.closed &&
      Date.parse(s.starts) <= Date.now() &&
      Date.parse(s.ends) > Date.now(),
  )
  if (!x) return ''
  const transfer = S.handover.find((h) => h.shift_id === x.id)
  const context = text(
    shiftTitle(x) +
      ' · ' +
      esc(x.name || 'Без назначения') +
      ' · открытых визитов ' +
      S.visits.length,
  )
  if (transfer) {
    const mine = transfer.incoming === S.me.id
    return card(
      'Передача смены',
      context +
        text('Ждём подтверждения · ' + esc(transfer.name)) +
        '<div class="controls">' +
        (mine
          ? button(
              'Принять текущую смену',
              'acceptHandover',
              { id: transfer.id },
              '',
            )
          : '') +
        (mine || S.manage
          ? button(mine ? 'Отклонить' : 'Отменить передачу', 'cancelHandover', {
              id: transfer.id,
            })
          : '') +
        '</div>',
      'requests',
    )
  }
  if (!S.manage) return ''
  const targets = activeWorkers().filter((w) => w.id !== x.worker)
  if (!targets.length) return ''
  return details(
    'Передать текущую смену',
    context +
      text(
        'До подтверждения ответственный остаётся прежним. Фикс за смену получит первый ответственный. Позиции учитываются по времени подачи.',
      ) +
      form(
        'handover',
        opts('Кому передать', 'uid', [
          ['', 'Выберите сотрудника'],
          ...targets.map((w) => [w.id, w.name]),
        ]),
        'Запросить подтверждение',
        pick(x),
      ),
  )
}
function weekCopy() {
  const d = new Date(selectedDay + 'T00:00:00Z')
  d.setUTCDate(d.getUTCDate() - ((d.getUTCDay() + 6) % 7))
  const day = (n) => new Date(+d + 86400000 * n).toISOString().slice(0, 10)
  const pair = (n) => S.shifts.filter((s) => s.day === day(n))
  const active = new Set(activeWorkers().map((w) => w.id))
  let lines = '',
    picks = []
  for (let i = 0; i < 7; i++) {
    const source = pair(i),
      target = pair(i + 7)
    if (
      source.length !== 2 ||
      !source.every((s) => active.has(s.worker)) ||
      !isEmptyDay(target)
    )
      continue
    picks.push(...source.map(pick), ...target.map(pick))
    lines += row(
      date(target[0].starts, false),
      source.map((s) => esc(s.name)).join(' · '),
    )
  }
  return details(
    'Копировать неделю с ' + date(d, false),
    text(
      'Заполним пустые дни следующей недели с ' +
        date(day(7), false) +
        ' по ' +
        date(day(13), false) +
        '. Копируются пары смен активных сотрудников. Назначения потребуют подтверждения.',
    ) +
      (lines
        ? lines +
          button(
            'Копировать смены',
            'copyWeek',
            { date: day(0), shifts: picks },
            '',
          )
        : text('Нет подходящих пар смен. Занятые дни пропускаются.')),
  )
}
function shiftCard(x) {
  const mine = x.worker === S.me.id,
    future = upcoming(x)
  let edit = ''
  if (future && x.worker && x.revision)
    edit += text(
      x.confirmed_at ? '✓ Смена подтверждена' : 'Ждём подтверждения смены',
    )
  if (future && x.swap_to === S.me.id) {
    const other = S.shifts.find(
      (s) => s.id === x.swap_shift && s.worker === S.me.id && upcoming(s),
    )
    edit +=
      x.swap_shift && !other
        ? text('Предложенная смена уже недоступна')
        : button(
            other ? 'Обменять на ' + shiftTitle(other) : 'Принять смену',
            'take',
            { id: x.id },
            'accept-shift',
          )
  }
  if (future && S.manage)
    edit += form(
      'schedule',
      opts(
        'Сотрудник',
        'uid',
        [
          ...(!x.worker ? [['', 'Выберите сотрудника']] : []),
          ...activeWorkers().map((p) => [p.id, p.name]),
        ],
        x.worker,
      ),
      'Назначить',
      { id: x.id, revision: x.revision },
    )
  if (future && mine)
    edit += '<h4>Обмен сменами</h4>' + swapForm(x) + announcement(x)
  if (demo && future && mine && x.approved)
    edit += button(
      'Опубликовать в демо',
      'publishDemo',
      { id: x.id, revision: x.revision },
      'muted demo-publish',
    )
  if (!future && !x.closed && (mine || S.manage))
    edit += button('Закрыть смену', 'close', { id: x.id })
  const status = x.closed
    ? 'Закрыта'
    : x.approved
      ? x.inherited
        ? 'Повтор анонса'
        : 'Анонс одобрен'
      : ''
  return card(
    esc(x.name || 'Нет назначения'),
    row(
      text((x.slot === 1 ? 'День' : 'Вечер') + ' · ' + shiftTime(x)),
      status ? tag(status) : '',
    ) +
      publishedAnnouncement(x.publication) +
      edit,
    'shift',
  )
}

const weekdays = ['Пн', 'Вт', 'Ср', 'Чт', 'Пт', 'Сб', 'Вс']
const shiftName = (x) => x.name || 'Уточняется'
const isEmptyDay = (shifts) =>
  S.manage &&
  shifts.length === 2 &&
  shifts.every((s) => s.id && !s.worker && upcoming(s))

function calendarDay(day, slots, late) {
  const num = Number(day.slice(-2))
  if (!slots) return `<span class="no-schedule">${num}</span>`
  const current = day === S.calendarToday,
    selected = day === selectedDay
  const hasPost = slots.some((s) => s.publication)
  const label =
    (hasPost ? 'Есть анонс · ' : '') +
    (isEmptyDay(slots) ? 'Добавить день · ' : '') +
    date(day, false) +
    ' · ' +
    slots.map((s) => shiftName(s) + ' ' + shiftTime(s)).join(' · ')
  const confirmed = slots.length === 2 && slots.every((s) => s.confirmed_at)
  const names = slots
    .map(
      (s) =>
        `<span class="cal-slot${s.worker === S.me.id ? ' my-slot' : ''}"><strong>${esc(shiftName(s))}</strong><span>${shiftTime(s)}</span></span>`,
    )
    .join('')
  return `<button type="button" class="cal-day${late ? ' late' : ''}" data-day="${day}"
    aria-label="${esc(label)}" aria-pressed="${selected}" ${current ? 'aria-current="date"' : ''}>
    <span class="day-number">${num}${hasPost ? '<i class="post-mark" title="Есть анонс"></i>' : ''}${confirmed ? '<span title="Обе смены подтверждены">✓</span>' : ''}</span>
    ${isEmptyDay(slots) ? '<span class="add-day">＋ <span>Добавить день</span></span>' : names}</button>`
}

function calendarGrid(days) {
  const start = new Date(S.month + '-01T00:00:00Z')
  const count = new Date(
    Date.UTC(start.getUTCFullYear(), start.getUTCMonth() + 1, 0),
  ).getUTCDate()
  const offset = (start.getUTCDay() + 6) % 7
  const range = S.calendarRange[0]
  const monthLabel =
    start.toLocaleDateString('ru-RU', { timeZone: 'UTC', month: 'long' }) +
    ' ' +
    start.getUTCFullYear()
  const arrow = (direction, disabled) =>
    `<button type="button" class="muted" aria-label="${direction < 0 ? 'Предыдущий' : 'Следующий'} месяц" data-month="${direction}" ${disabled ? 'disabled' : ''}>${direction < 0 ? '←' : '→'}</button>`
  let cells = weekdays
    .map(
      (name, i) =>
        `<span class="weekday${i >= 4 ? ' late' : ''}">${name}</span>`,
    )
    .join('')
  for (let i = 0; i < offset; i++) cells += '<span></span>'
  for (let n = 1; n <= count; n++) {
    const day = S.month + '-' + String(n).padStart(2, '0')
    cells += calendarDay(day, days.get(day), (n + offset - 1) % 7 >= 4)
  }
  return `<section class="calendar" aria-label="Календарь смен">
    <div class="row calendar-top"><h2 aria-live="polite">${monthLabel}</h2><div>${arrow(-1, S.month <= range.first)}<button type="button" class="muted" data-month="0">Сегодня</button>${arrow(1, S.month >= range.last)}</div></div>
    <p>Дневная смена с 12:00, вечерняя с 18:00 · время московское</p>
    ${S.announcements.length ? '<p class="post-key"><i class="post-mark"></i> Есть анонс · выберите день</p>' : ''}
    <div class="month-grid">${cells}</div></section>`
}

function dayDetails(slots) {
  if (!slots) return text('На этот месяц пока нет расписания.')
  const title = new Date(selectedDay).toLocaleDateString('ru-RU', {
    weekday: 'long',
    day: 'numeric',
    month: 'long',
    timeZone: 'UTC',
  })
  let details
  if (isEmptyDay(slots)) {
    const options = [
      ['', 'Выберите сотрудника'],
      ...activeWorkers().map((p) => [p.id, p.name]),
    ]
    details = card(
      'Добавить день',
      form(
        'scheduleDay',
        grid(
          opts('День · ' + shiftTime(slots[0]), 'uid', options) +
            opts('Вечер · ' + shiftTime(slots[1]), 'other', options),
        ),
        'Назначить обе смены',
        { shifts: slots.map(pick) },
      ),
    )
  } else {
    details = grid(
      slots
        .map((s) =>
          S.staff && s.id
            ? shiftCard(s)
            : card(
                esc(shiftName(s)),
                text((s.slot === 1 ? 'День' : 'Вечер') + ' · ' + shiftTime(s)) +
                  publishedAnnouncement(s.publication),
                'shift',
              ),
        )
        .join(''),
    )
  }
  return `<section class="day-details" tabindex="-1"><div class="row"><h2>${title}</h2><a href="#shifts" data-calendar-top>К календарю ↑</a></div>${details}</section>`
}

function exchangeRequests() {
  const offers = S.shifts.filter((s) => s.swap_to === S.me.id && upcoming(s))
  if (!offers.length) return ''
  return card(
    'Вам предлагают обмен или замену',
    list(offers, (s) =>
      row(
        esc(s.name) + ' · ' + shiftTitle(s),
        `<button type="button" class="muted" data-day="${s.day}">Посмотреть</button>`,
      ),
    ),
  )
}

function shifts() {
  const days = new Map()
  // Only authenticated staff have separate action data. Never use public names as identifiers.
  const operational = new Map(
    S.staff ? S.shifts.map((s) => [s.day + '/' + s.slot, s]) : [],
  )
  const published = new Map(
    S.announcements.map((p) => [p.day + '/' + p.slot, p]),
  )
  for (const entry of S.calendar) {
    if (!days.has(entry.day)) days.set(entry.day, [])
    const key = entry.day + '/' + entry.slot
    days.get(entry.day).push({
      ...(operational.get(key) || entry),
      publication: published.get(key),
    })
  }
  if (!days.has(selectedDay))
    selectedDay = days.has(S.calendarToday)
      ? S.calendarToday
      : days.keys().next().value
  let actions = ''
  if (S.me.paused)
    actions = S.staff
      ? text('Работа в сменах на паузе. Начатую смену можно завершить.')
      : pausedSchedule()
  else if (S.staff) actions = exchangeRequests() + assignmentRequests()
  const overnight = S.hours.find(
    (x) => x.day < S.calendarToday && Date.parse(x.ends) > Date.now(),
  )
  const live =
    overnight && selectedDay !== overnight.day
      ? `<button type="button" class="muted" data-day="${overnight.day}">Сейчас · смена за ${date(overnight.day, false)} до ${time(overnight.ends)}</button>`
      : ''
  return stack(
    live +
      calendarGrid(days) +
      actions +
      (S.staff ? currentHandover() : '') +
      (S.manage && selectedDay ? weekCopy() : '') +
      dayDetails(days.get(selectedDay)),
  )
}

async function changeCalendar(day, month) {
  if (busy) return
  busy = true
  try {
    selectedDay = day
    if (month !== S.month || !S.staff) await load(false, month)
    else render()
    if (day) {
      const target = $('.day-details')
      target?.focus({ preventScroll: true })
      target?.scrollIntoView({ block: 'start' })
    } else $('.calendar')?.scrollIntoView({ block: 'nearest' })
  } catch (e) {
    notify(e.message)
  } finally {
    busy = false
  }
}

function previewPhoto(input) {
  const img = input.parentElement.querySelector('img')
  const label = input.parentElement.querySelector('strong')
  label.textContent = label.dataset.label
  const file = input.files[0]
  if (
    file &&
    file.size &&
    file.size <= 8 * 1024 * 1024 &&
    ['image/jpeg', 'image/png'].includes(file.type)
  ) {
    const src = URL.createObjectURL(file)
    img.onload = img.onerror = () => URL.revokeObjectURL(src)
    label.textContent = 'Заменить фото'
    img.loading = 'eager'
    img.src = src
    img.hidden = false
    return
  }
  if (file) notify('Выберите JPEG или PNG до 8 МБ')
  input.value = ''
  img.hidden = !img.dataset.saved
  if (img.dataset.saved) img.src = img.dataset.saved
  else img.removeAttribute('src')
}

function range() {
  return form(
    'range',
    '<div class="date">' +
      field('С', 'from', 'date', S.from) +
      field('По', 'to', 'date', S.to) +
      '</div><div class="controls">' +
      button('Сегодня', 'period', { value: 'day' }) +
      button('Неделя', 'period', { value: 'week' }) +
      button('Месяц', 'period', { value: 'month' }) +
      '</div>',
    'Показать период',
  )
}
function moneyLog(kind) {
  return list(
    S.payments.filter((x) => x.kind === kind),
    (p) =>
      row(esc(p.label) + ' · ' + esc(p.name), money(p.amount)) +
      text(date(p.created) + ' · ' + p.qty + ' шт.') +
      (p.editable && S.manage
        ? details(
            'Исправить в течение 10 минут',
            form(
              'correct',
              field('Назначение', 'text', 'text', p.label) +
                field('Количество', 'qty', 'number', p.qty) +
                rub('Сумма', 'amount', p.amount / 100),
              'Сохранить',
              { id: p.id },
            ),
          )
        : ''),
  )
}

function spending(manage = false) {
  const people = manage
    ? [...S.people].sort(
        (a, b) => Number(b.role === 'guest') - Number(a.role === 'guest'),
      )
    : []
  return card(
    manage ? 'Траты клиента' : 'Мои чеки',
    text(
      'Оставьте даты пустыми, чтобы увидеть все оплаты. Ночные чеки относятся к дню начала смены.',
    ) +
      form(
        'clientReport',
        (manage ? person(people) : '') +
          '<div class="date">' +
          field('С', 'from', 'date', '', '') +
          field('По', 'to', 'date', '', '') +
          '</div>',
        'Показать чеки',
        { uid: S.me.id },
      ) +
      '<div id="receipts" aria-live="polite"></div>',
  )
}
const localStamp = (v) =>
  new Date(v).toLocaleString('ru-RU', {
    timeZone: 'Europe/Moscow',
    dateStyle: 'short',
    timeStyle: 'short',
  })
const payment = {
  card: 'Карта',
  cash: 'Наличные',
  transfer: 'Перевод',
  mixed: 'Несколько способов',
}
async function showChecks({ uid, from, to }) {
  const host = $('#receipts')
  host.textContent = 'Загружаем чеки…'
  try {
    const c = await request(
      '/api/client-report?' + new URLSearchParams({ uid, from, to }),
    )
    const totals = (x) =>
      text(
        'Скидка по категории ' +
          money(x.discount) +
          ' · Акция на чай ' +
          money(x.promotion),
      )
    host.innerHTML =
      '<h3>' +
      esc(c.name) +
      ' · ' +
      labels[c.tier] +
      '</h3>' +
      text((from || 'За всё время') + (to ? ' по ' + to : '')) +
      row('Оплачено · чеков ' + c.count, '<b>' + money(c.paid) + '</b>') +
      row('Средний чек', money(c.average)) +
      totals(c) +
      text(
        Object.entries(payment)
          .map(
            ([k, v]) =>
              v +
              ' ' +
              money(
                sum(
                  c.receipts.filter((r) => r.payment === k),
                  'paid',
                ),
              ),
          )
          .join(' · '),
      ) +
      (c.count
        ? '<button class="muted" type="button" id="receipt-download">Скачать чеки CSV</button>'
        : '') +
      list(
        c.receipts,
        (r) =>
          details(
            '№' + r.id + ' · ' + localStamp(r.ended) + ' · ' + money(r.paid),
            text(
              'Стол №' +
                r.desk +
                ' · ' +
                (payment[r.payment] || '—') +
                ' · ' +
                r.day +
                ' · Смена ' +
                (r.slot || '—'),
            ) +
              (r.party
                ? text(
                    'Общий счёт №' + r.party + ' · учтены только свои позиции',
                  )
                : '') +
              (r.parts > 1 ? text('Оплата поровну · человек ' + r.parts) : '') +
              text(
                'Визит с ' +
                  localStamp(r.started) +
                  ' до ' +
                  localStamp(r.ended),
              ) +
              list(
                r.items,
                (o) =>
                  row(
                    item(o) + ' · ' + labels[o.tier],
                    o.state === 'cancelled' ? 'Отменено' : money(o.total),
                  ) +
                  text(
                    time(o.created) +
                      (o.discount
                        ? ' · По категории −' + money(o.discount)
                        : '') +
                      (o.promotion ? ' · Акция −' + money(o.promotion) : ''),
                  ),
              ) +
              totals(r),
          ),
        'За этот период закрытых счетов нет.',
      )
    const download = host.querySelector('button')
    if (download)
      download.onclick = () => {
        const rows = [
          [
            'Клиент',
            'Счёт',
            'Рабочий день',
            'Смена',
            'Стол',
            'Посадка',
            'Оплата',
            'Способ',
            'Общий счёт',
            'Частей',
            'Заказано клиентом, ₽ (один раз)',
            'Время заказа',
            'Позиция',
            'Категория',
            'Статус',
            'Скидка, ₽',
            'Акция, ₽',
            'Позиция, ₽',
          ],
        ]
        for (const r of c.receipts) {
          const lines = r.items.length ? r.items : [null]
          lines.forEach((o, i) =>
            rows.push([
              c.uid,
              r.id,
              r.day,
              r.slot,
              r.desk,
              localStamp(r.started),
              localStamp(r.ended),
              payment[r.payment],
              r.party,
              r.parts,
              i ? '' : r.paid / 100,
              ...(o
                ? [
                    localStamp(o.created),
                    item(o),
                    labels[o.tier],
                    labels[o.state],
                    o.discount / 100,
                    o.promotion / 100,
                    o.total / 100,
                  ]
                : ['', '', '', '', '', '', '']),
            ]),
          )
        }
        saveCSV(rows, 'receipts-' + c.uid + '.csv')
      }
  } catch (e) {
    host.textContent = e.message
  }
}
function setPrices(reset) {
  const f = $('#prices select')?.form
  if (!f) return
  const { uid, value, amount, rate } = f.elements
  const x = S.people.find((p) => p.id === Number(uid.value))
  if (!x) return
  if (reset) value.value = x.tier
  for (const [input, n] of [
    [amount, x.hookah],
    [rate, x.tea],
  ]) {
    input.disabled = value.value !== 'vip'
    input.closest('label').hidden = input.disabled
    input.value = x.tier === 'vip' && n != null ? n / 100 : ''
  }
}

function reports() {
  const data = S.reports.map((r) => r.totals)
  return stack(
    grid(
      card('Отчётный период', range()) +
        card(
          'Оплачено',
          '<div class="metric">' +
            money(sum(data, 'paid')) +
            '</div>' +
            text(
              sum(data, 'hookahs') +
                ' кальянов · ' +
                sum(data, 'teas') +
                ' чая · ' +
                sum(data, 'sets') +
                ' комплектов',
            ) +
            text(
              'Наличные ' +
                money(sum(data, 'cash')) +
                ' · Карта ' +
                money(sum(data, 'card')) +
                ' · Перевод ' +
                money(sum(data, 'transfer')),
            ) +
            button('Скачать CSV', 'csv'),
        ),
    ) +
      details(
        'Начисления по сотрудникам',
        list(
          S.payroll,
          (p) =>
            row(date(p.starts) + ' · ' + esc(p.name), money(p.earned)) +
            text(
              (p.closed ? 'Закрыта' : 'Предварительно') +
                ' · кальянов ' +
                p.hookahs +
                ' · платного чая ' +
                p.paid_teas,
            ),
        ),
      ) +
      (S.manage ? spending(true) : '') +
      (S.collections?.length
        ? details(
            'Платежи по долям',
            list(
              S.collections,
              (c) =>
                row(
                  'Счёт №' + c.bill + ' · ' + c.seq + ' из ' + c.parts,
                  money(c.amount),
                ) +
                text(
                  localStamp(c.paid_at) +
                    ' · ' +
                    payment[c.method] +
                    ' · ' +
                    esc(c.name),
                ),
            ),
          )
        : '') +
      card(
        'Смены',
        list(
          S.reports,
          (x) =>
            row(
              date(x.starts) + ' · ' + esc(x.name || 'Без назначения'),
              money(x.totals.paid),
            ) +
            text(
              (x.closed ? 'Закрыта' : 'Предварительно') +
                ' · ' +
                x.totals.hookahs +
                ' кальянов · ' +
                x.totals.paid_teas +
                ' платных чаёв · начислено ' +
                money(x.earned),
            ),
        ),
      ) +
      grid(
        card(
          'Расчёт зарплаты',
          list(S.manage ? workers() : [S.me], (w) => {
            const shifts = S.payroll.filter(
                (x) => x.worker === w.id && x.closed,
              ),
              earned = sum(shifts, 'earned'),
              paid = sum(
                S.payments.filter(
                  (p) => p.kind === 'salary' && p.employee === w.id,
                ),
                'amount',
              )
            return (
              row(esc(w.name), money(earned)) +
              text(
                shifts.length +
                  ' смен · Выдано ' +
                  money(paid) +
                  ' · Разница ' +
                  money(earned - paid),
              )
            )
          }),
        ) +
          card(
            'Выдача зарплаты',
            moneyLog('salary') +
              (S.manage
                ? form(
                    'ledger',
                    person(workers()) +
                      field('Основание', 'text') +
                      rub('Сумма', 'amount'),
                    'Зафиксировать выплату',
                    { value: 'salary', qty: 1 },
                  )
                : ''),
          ),
      ) +
      (S.manage
        ? card(
            'Автоматические отчёты',
            list(
              S.automatic,
              (r) =>
                row(r.first_day + ' — ' + r.last_day, money(r.data.paid)) +
                text('Открытых смен: ' + r.data.open),
            ),
          )
        : ''),
  )
}
function supply() {
  return stack(
    grid(
      card(
        'Заявка на табак',
        form(
          'need',
          field('Марка, вкус, фасовка', 'text') +
            field('Количество упаковок', 'qty', 'number', 1),
          'В список закупки',
        ),
      ) + card('Период', range()),
    ) +
      grid(
        card(
          'Список закупки',
          list(
            S.supplies.filter((s) => !s.purchased),
            (s) =>
              row(esc(s.label) + ' × ' + s.qty, esc(s.name)) +
              (S.manage
                ? form(
                    'ledger',
                    rub('Фактическая сумма', 'amount') +
                      field('Штук', 'qty', 'number', s.qty),
                    'Зафиксировать заказ',
                    {
                      id: s.id,
                      uid: s.employee,
                      text: s.label,
                      value: 'purchase',
                    },
                  )
                : ''),
          ),
        ) + card('История закупок', moneyLog('purchase')),
      ),
  )
}
const activeWorkers = () => workers().filter((p) => !p.paused)
const futureWork = (uid) =>
  S.shifts.filter((s) => s.worker === uid && upcoming(s))
const pick = ({ id, revision }) => ({ id, revision })

function rosterPanel() {
  const people = workers().sort((a, b) => Number(a.paused) - Number(b.paused))
  const canHire =
    S.me.role === 'owner' && S.people.some((p) => p.role === 'guest')
  return card(
    'Работа в сменах',
    row(
      text(
        'В работе · ' +
          activeWorkers().length +
          '　На паузе · ' +
          people.filter((p) => p.paused).length,
      ),
      canHire
        ? button(
            '＋ Добавить кальянщика',
            'editRoster',
            { value: 'hire' },
            'add-worker',
          )
        : '',
    ) +
      list(people, (p) => {
        const work = futureWork(p.id)
        const pending = work.filter((s) => s.revision && !s.confirmed_at).length
        const canChange = S.me.role === 'owner' || p.role === 'staff'
        const next = work.length
          ? 'Ближайшая · ' + shiftTitle(work[0])
          : 'Предстоящих смен нет'
        return row(
          '<b>' +
            esc(p.name) +
            '</b> <span class="worker-status ' +
            (p.paused ? 'paused' : '') +
            '">' +
            (p.paused ? 'На паузе' : 'В работе') +
            '</span>' +
            text(
              roles[p.role] +
                (p.paused ? '' : ' · Смен впереди — ' + work.length) +
                (pending ? ' · Ждём ответа — ' + pending : ''),
            ) +
            (p.paused ? '' : text(next)),
          canChange
            ? button(
                p.paused ? 'Вернуть в работу' : 'Поставить на паузу',
                'editRoster',
                { uid: p.id, value: p.paused ? 'resume' : 'pause' },
                p.paused ? '' : 'muted',
              )
            : '',
        )
      }) +
      '<dialog id="roster-dialog" aria-labelledby="roster-title"></dialog>',
    'roster',
  )
}

function shiftPicker() {
  const days = new Map()
  for (const s of S.shifts.filter(upcoming)) {
    if (!days.has(s.day)) days.set(s.day, [])
    days.get(s.day)[s.slot - 1] = s
  }
  const cell = (s) =>
    s
      ? `<label class="work-slot ${s.worker ? '' : 'vacant'}">
    <input type="checkbox" name="picked" value="${s.id}">
    <span>${shiftTime(s)}<strong>${esc(s.name || 'Свободно')}</strong></span></label>`
      : '<span></span>'
  return (
    text(
      'Можно выбрать обе смены подряд или назначить их позже. Каждую смену сотрудник подтверждает отдельно.',
    ) +
    '<div class="work-days">' +
    [...days]
      .map(([day, slots]) => {
        const d = new Date(day)
        const weekday = d.toLocaleDateString('ru-RU', {
          weekday: 'short',
          timeZone: 'Europe/Moscow',
        })
        return `<div class="work-day"><div class="${[0, 5, 6].includes(d.getUTCDay()) ? 'warn' : ''}">${weekday}<br>${date(day, false)}</div>${cell(slots[0])}${cell(slots[1])}</div>`
      })
      .join('') +
    '</div><div class="work-summary" aria-live="polite">Смен выбрано — 0</div>'
  )
}

function selectedWork(form) {
  const ids = new Set(new FormData(form).getAll('picked').map(Number))
  return S.shifts.filter((x) => ids.has(x.id))
}

function editRoster({ value: op, uid }) {
  const dialog = $('#roster-dialog')
  const person = S.people.find((p) => p.id === uid)
  const title = {
    hire: 'Добавить кальянщика',
    resume: 'Вернуть в работу',
    pause: 'Поставить на паузу',
  }[op]
  const name = person && op !== 'hire' ? ' · ' + esc(person.name) : ''
  const data = { op, uid }
  let fields = ''
  if (op === 'pause') {
    const work = futureWork(uid)
    data.shifts = work.map(pick)
    fields =
      text(
        'Начатая смена, ставки и история выплат сохранятся. Сотрудник исчезнет из списков назначения и обмена.',
      ) +
      (person.role === 'staff'
        ? ''
        : text('Права управления останутся у сотрудника.')) +
      '<b>Предстоящих смен — ' +
      work.length +
      '</b>'
    if (work.length)
      fields +=
        '<div class="work-days">' +
        work
          .map((s) => '<div class="item">' + shiftTitle(s) + '</div>')
          .join('') +
        '</div>' +
        opts('Что сделать с этими сменами', 'other', [
          ['', 'Выберите действие'],
          [0, 'Освободить для назначения'],
          ...activeWorkers()
            .filter((p) => p.id !== uid)
            .map((p) => [p.id, 'Передать все · ' + p.name]),
        ]) +
        text(
          'Заявки на обмен и запланированные анонсы прежнего сотрудника отменятся.',
        )
  } else {
    if (op === 'hire') {
      const guests = S.people.filter((p) => p.role === 'guest')
      const names = new Map()
      for (const p of guests) names.set(p.name, (names.get(p.name) || 0) + 1)
      fields =
        opts(
          'Зарегистрированный гость',
          'uid',
          [
            ['', 'Выберите гостя'],
            ...guests.map((p) => [
              p.id,
              names.get(p.name) > 1 ? p.name + ' · ' + p.id : p.name,
            ]),
          ],
          uid,
        ) + text('Гость получит роль кальянщика.')
    }
    fields += shiftPicker()
  }
  dialog.innerHTML =
    '<form data-form="' +
    esc(JSON.stringify(data)) +
    '"><h2 id="roster-title">' +
    title +
    name +
    '</h2>' +
    fields +
    '<div role="alert" class="warn"></div><div class="work-actions"><button type="button" class="muted" data-action="' +
    esc(JSON.stringify({ op: 'cancelRoster' })) +
    '">Отмена</button><button type="submit">' +
    title +
    '</button></div></form>'
  dialog.showModal()
}

function pausedSchedule() {
  return card(
    'Работа на паузе',
    text(
      'Новые смены и обмены отключены. История и выплаты доступны в отчётах.',
    ) +
      S.shifts
        .map((x) =>
          row(
            text(shiftTitle(x)),
            button('Закрыть смену', 'close', { id: x.id }),
          ),
        )
        .join(''),
  )
}

function assignmentRequests() {
  const pending = futureWork(S.me.id).filter(
    (s) => s.revision && !s.confirmed_at,
  )
  if (!pending.length) return ''
  return card(
    'Подтвердите смены',
    list(pending, (s) =>
      row(
        shiftTitle(s),
        button(
          'Подтвердить',
          'confirmShift',
          { id: s.id, revision: s.revision },
          '',
        ),
      ),
    ),
    'requests',
  )
}

function offers() {
  return details(
    'Скидки Top и VIP',
    text(
      'Период по рабочим дням, включая обе даты. Укажите цены со скидкой. Дневной чай к кальяну остаётся бесплатным.',
    ) +
      list(
        S.offers,
        (o) =>
          row(
            esc(o.name || 'Вся группа Top'),
            money(o.hookah) + ' / ' + money(o.tea),
          ) +
          text(o.first_day + ' — ' + o.last_day) +
          button('Завершить скидку', 'stopOffer', { id: o.id }),
        'Нет активных или запланированных скидок',
      ) +
      form(
        'offer',
        opts('Для кого', 'uid', [
          [0, 'Вся группа Top'],
          ...S.people
            .filter((p) => p.tier === 'vip')
            .map((p) => [p.id, 'VIP · ' + p.name + ' · ' + p.id]),
        ]) +
          grid(
            field('С', 'date', 'date', S.today) +
              field('По', 'end', 'date', S.today),
          ) +
          grid(rub('Кальян', 'amount') + rub('Чай', 'rate')),
        'Сохранить скидку',
      ),
  )
}
function team() {
  const enabled = S.channel[0].enabled
  return stack(
    rosterPanel() +
      offers() +
      grid(
        card(
          'Канал анонсов',
          text('@komnatyroom · ' + (enabled ? 'подключён' : 'отключён')) +
            text(
              'Выдайте боту права на публикацию и редактирование сообщений.',
            ) +
            button(enabled ? 'Отключить' : 'Проверить и включить', 'channel', {
              ps: !enabled,
            }),
        ) +
          card(
            'Цены',
            '<div id="prices">' +
              form(
                'tier',
                person(S.people) +
                  opts('Категория', 'value', [
                    ['base', 'Клиент'],
                    ['top', 'Top'],
                    ['vip', 'VIP'],
                  ]) +
                  text(
                    'Только VIP. Пустые поля сохранят стандартные 700 ₽ и 0 ₽.',
                  ) +
                  ['amount', 'rate']
                    .map((k, i) =>
                      rub(i ? 'Чай' : 'Кальян', k).replace('required', ''),
                    )
                    .join(''),
                'Сохранить',
              ) +
              '</div>',
          ) +
          (S.me.role === 'owner'
            ? card(
                'Доступ',
                form(
                  'role',
                  person(S.people.filter((x) => x.id !== S.me.id)) +
                    opts('Роль', 'value', Object.entries(roles)),
                  'Назначить роль',
                ),
              )
            : '') +
          (S.notify
            ? card(
                'Уведомления',
                form(
                  'notify',
                  field('Текст для подписчиков', 'text'),
                  'Разослать',
                ),
              )
            : ''),
      ) +
      grid(
        S.rates
          .map((p) =>
            card(
              esc(p.name),
              form(
                'rates',
                rub('Смена', 'amount', p.fixed / 100) +
                  rub('Кальян', 'rate', p.per_item / 100) +
                  rub('Оплаченный чай', 'teaRate', p.per_tea / 100),
                'Обновить ставки',
                { uid: p.id },
              ),
            ),
          )
          .join(''),
      ),
  )
}
function csv() {
  const rows = [
    ['Дата', 'Смена', 'Кальяны', 'Чай', 'Оплата, ₽', 'Зарплата, ₽'],
    ...S.reports.map((s) => [
      s.day,
      s.slot,
      s.totals.hookahs,
      s.totals.teas,
      s.totals.paid / 100,
      s.earned / 100,
    ]),
  ]
  saveCSV(rows, 'shifts.csv')
}
function saveCSV(rows, name) {
  const a = document.createElement('a')
  a.href = URL.createObjectURL(
    new Blob(['\ufeff' + rows.map((r) => r.join(';')).join('\n')], {
      type: 'text/csv',
    }),
  )
  a.download = name
  a.click()
  URL.revokeObjectURL(a.href)
}
async function run(b) {
  if (busy) return
  busy = true
  try {
    if (b.op === 'addItem' || b.op === 'cartQty') {
      const delta = b.delta ?? 1
      if (sum(cart, 'qty') + delta > 20)
        return notify('До 20 позиций за один заказ')
      const last = cart.at(-1)
      if (b.op === 'cartQty') cart[b.i].qty += delta
      else if (last?.value === b.value && last.tea === b.tea) last.qty++
      else cart.push({ value: b.value, tea: b.tea, qty: 1 })
      cart = cart.filter((x) => x.qty > 0)
      cartKey = crypto.randomUUID()
      return render()
    }
    if (b.op === 'clientReport') return await showChecks(b)
    if (b.op === 'editRoster') return editRoster(b)
    if (b.op === 'cancelRoster') return $('#roster-dialog').close()
    if (
      b.op === 'role' &&
      b.value === 'staff' &&
      S.people.some((p) => p.id === b.uid && p.role === 'guest')
    )
      return editRoster({ value: 'hire', uid: b.uid })
    if (b.op === 'pause' && b.other && b.shifts.length > 1) {
      const replacement = S.people.find((p) => p.id === b.other)
      if (
        !confirm(
          'Передать все смены сотруднику «' +
            replacement.name +
            '»? Запросов на подтверждение — ' +
            b.shifts.length,
        )
      )
        return
    }
    if (['play', 'skip', 'mode'].includes(b.op) && !connected)
      return notify('Сначала включите пульт')
    if (b.op === 'yandex') {
      location.assign(await request('/api/yandex', {}))
      return
    } else if (b.op === 'unlink') await request('/api/unlink', {})
    else if (b.op === 'login')
      await request('/api/login', { code: b.code.trim() })
    else if (b.op === 'upload')
      await request(
        '/api/upload?title=' +
          encodeURIComponent(b.file.name) +
          (b.id ? '&request=' + b.id : ''),
        b.file,
        { 'X-Rights': 'yes' },
      )
    else if (b.op === 'range') filter = '?from=' + b.from + '&to=' + b.to
    else if (b.op === 'period') {
      const day = new Date(S.today)
      if (b.value === 'week')
        day.setUTCDate(day.getUTCDate() - ((day.getUTCDay() + 6) % 7))
      if (b.value === 'month') day.setUTCDate(1)
      filter = '?from=' + day.toISOString().slice(0, 10) + '&to=' + S.today
    } else if (b.op === 'change') {
      reschedule = b.id
      render()
      $('.rescheduling select')?.focus()
      $('.rescheduling')?.scrollIntoView({ block: 'start' })
      return
    } else if (b.op === 'csv') return csv()
    else {
      if (
        b.op === 'withdraw' &&
        !confirm(
          'Остановить членство и удалить телефон? Все брони без посадки будут отменены, категория сброшена до базовой. Открытый счёт останется к оплате.',
        )
      )
        return
      if (b.op === 'payPart') {
        const share =
          Math.floor(b.amount / b.qty) + (b.revision < b.amount % b.qty ? 1 : 0)
        if (
          !confirm(
            'Доля ' +
              (b.revision + 1) +
              ' из ' +
              b.qty +
              ' · ' +
              payment[b.value] +
              ' · ' +
              money(share) +
              '. Подтвердите получение. После первой доли состав счёта фиксируется.',
          )
        )
          return
      }
      if (b.op === 'reject') {
        b.text = prompt('Причина отмены')
        if (!b.text) return
      }
      if (
        [
          'close',
          'cancel',
          'missed',
          'fulfilled',
          'offer',
          'stopOffer',
          'acceptHandover',
          'copyWeek',
          'pay',
          'role',
          'ledger',
          'notify',
          'correct',
        ].includes(b.op) &&
        !confirm(
          b.op === 'pay'
            ? 'Подтвердите получение ' +
                money(b.amount) +
                ' на месте. ' +
                split(b.amount, b.qty)
            : 'Подтвердить действие?',
        )
      )
        return
      if (b.op === 'book') {
        b.date = b.clock
        delete b.clock
        delete b.day
        if (b.id) b.op = 'rebook'
      }
      if (b.op === 'cart') {
        b.lines = cart
        b.key = cartKey
      } else b.key = crypto.randomUUID()
      const picture = b.picture
      delete b.picture
      if (picture?.size) {
        const payload = new FormData()
        payload.append('action', JSON.stringify(b))
        payload.append('picture', picture)
        await request('/api/action', payload)
      } else await request('/api/action', b)
      if (b.op === 'copyWeek') {
        selectedDay = new Date(Date.parse(b.date) + 7 * 86400000)
          .toISOString()
          .slice(0, 10)
        notify('Смены назначены. Ожидается подтверждение')
        await load(false, selectedDay.slice(0, 7))
        return
      }
      if (b.op === 'cart') {
        cart = []
        cartKey = crypto.randomUUID()
      }
      if (['pause', 'hire', 'resume'].includes(b.op))
        $('#roster-dialog')?.close()
      if (b.op === 'logout') return clearSession()
      if (b.op === 'withdraw')
        return clearSession(
          'Членство остановлено. Чтобы зарегистрироваться заново, откройте бота.',
        )
      reschedule = 0
      if (b.op === 'publishDemo')
        notify('Анонс виден в календаре. В Telegram ничего не отправлено')
      else if (['pause', 'hire', 'resume'].includes(b.op))
        notify(
          b.op === 'pause'
            ? 'Работа в сменах приостановлена'
            : 'Сотрудник в работе. Назначено смен — ' + b.shifts.length,
        )
      else
        notify(
          b.op === 'intro'
            ? b.ps
              ? demo
                ? 'Анонс сохранён. В демо рассылка отключена'
                : 'Анонс сохранён'
              : 'Черновик сохранён без публикации'
            : {
                retryBooking: 'Напомним сотруднику через 15 минут',
                payPart: 'Доля принята',
                cart: 'Заказ отправлен',
                book: 'Заявка отправлена',
                rebook: 'Перенос ожидает подтверждения',
              }[b.op] || 'Готово',
        )
    }
    await load()
  } catch (e) {
    const error = $('#roster-dialog[open] [role=alert]')
    if (error) error.textContent = e.message
    else notify(e.message)
  } finally {
    busy = false
  }
}
document.addEventListener('click', async (e) => {
  const calendarTarget = e.target.closest(
    '[data-day],[data-month],[data-calendar-top]',
  )
  if (calendarTarget && tab === 'shifts') {
    e.preventDefault()
    if (calendarTarget.hasAttribute('data-calendar-top')) {
      const selected = $('.cal-day[aria-pressed=true]')
      selected?.focus({ preventScroll: true })
      $('.calendar')?.scrollIntoView({ block: 'start' })
      return
    }
    const { day, month } = calendarTarget.dataset
    if (day) return changeCalendar(day, day.slice(0, 7))
    if (month === '0')
      return changeCalendar(S.calendarToday, S.calendarToday.slice(0, 7))
    const d = new Date(S.month + '-01T00:00:00Z')
    d.setUTCMonth(d.getUTCMonth() + Number(month))
    return changeCalendar(null, d.toISOString().slice(0, 7))
  }
  const target = e.target.closest('button[data-action],a[data-demo]')
  if (!target) return
  e.preventDefault()
  if (target.dataset.demo) {
    const id = +target.dataset.demo
    await request('/demo?id=' + id, {})
    location.href = id < 104 ? '/app' : id === 107 ? '/music' : '/staff'
    return
  }
  run(JSON.parse(target.dataset.action))
})
view.addEventListener('input', (e) => {
  if (tab === 'shifts') e.target.form?.classList.add('edited')
  if (e.target.name === 'qty') {
    const el = e.target.form?.querySelector('.shares')
    if (el) {
      el.textContent = split(+el.dataset.total, +e.target.value)
      const part = e.target.form.querySelector('.part')
      if (part)
        part.hidden = +e.target.value < 2 || +el.dataset.total < +e.target.value
    }
  }
  if (!demo || tab !== 'shifts') return
  const form = e.target.form
  if (!form?.querySelector('[name=picture]')) return
  const publish = form.closest('.shift').querySelector('.demo-publish')
  if (publish) {
    publish.disabled = true
    publish.textContent = 'Сначала сохраните изменения'
  }
})
view.addEventListener('change', (e) => {
  if (tab === 'menu' && e.target.name === 'desk') {
    selectedTable = +e.target.value
    return render()
  }
  if (e.target.closest('#prices') && e.target.tagName === 'SELECT')
    setPrices(e.target.name === 'uid')
  if (tab === 'book' && ['day', 'clock', 'seats', 'ps'].includes(e.target.name))
    available()
  if (e.target.name === 'picked') {
    const selected = selectedWork(e.target.form)
    const taken = selected.filter((s) => s.worker)
    e.target.form.querySelector('.work-summary').textContent =
      'Смен выбрано — ' +
      selected.length +
      (taken.length ? ' · С заменой — ' + taken.length : '')
  }
  if (tab !== 'shifts') return
  const input = e.target,
    form = input.form
  if (input.name === 'picture') previewPhoto(input)
  if (input.name === 'ps')
    form.querySelector('button').textContent = input.checked
      ? 'Сохранить анонс'
      : 'Сохранить черновик'
  if (form?.classList.contains('swap')) {
    if (input.name === 'uid')
      form.querySelector('.return-options').innerHTML = swapChoices(
        +input.value,
      )
    if (input.name === 'other')
      form.querySelector('button').textContent = +input.value
        ? 'Предложить обмен'
        : 'Предложить замену'
  }
})
view.addEventListener('submit', (e) => {
  e.preventDefault()
  const form = e.target,
    b = JSON.parse(form.dataset.form)
  for (const [k, v] of new FormData(form)) {
    if (k === 'picked') continue
    if (k === 'ps') {
      b.ps = true
      continue
    }
    if (['amount', 'rate', 'teaRate'].includes(k)) {
      if (v !== '') b[k] = Math.round(Number(v) * 100)
      continue
    }
    b[k] = ['other', 'id', 'uid', 'desk', 'seats', 'qty'].includes(k)
      ? Number(v)
      : v
  }
  if (
    b.op === 'pay' &&
    (b.revision > 0 || (b.qty > 1 && e.submitter?.classList.contains('part')))
  )
    b.op = 'payPart'
  if (b.op === 'hire' || b.op === 'resume') {
    const selected = selectedWork(form)
    const taken = selected.filter((s) => s.worker)
    if (
      taken.length &&
      !confirm(
        'Заменить назначенных сотрудников?\n' +
          taken.map((s) => shiftTitle(s) + ' · ' + s.name).join('\n'),
      )
    )
      return
    b.shifts = selected.map(pick)
  }
  run(b)
})
window.addEventListener('hashchange', () => {
  normalizeRoute()
  if (S) {
    if (['#shifts', '#donate'].includes(location.hash))
      load().catch((e) => notify(e.message))
    else render()
    window.scrollTo(0, 0)
  }
})
async function refreshSession() {
  if (!S || busy || (document.hidden && !connected)) return
  try {
    if (
      ['floor', 'music', 'songs', 'menu', 'donate'].includes(tab) ||
      (tab === 'shifts' &&
        S.staff &&
        !$('#roster-dialog[open]') &&
        !$('form [type=file]')?.files?.length &&
        ![...document.querySelectorAll('form')].some((f) =>
          f.matches('.edited'),
        ))
    ) {
      await load(true)
    } else {
      const current = S.me.id
      const id = await request('/api/session')
      if (S?.me.id === current && id !== current)
        clearSession('Аккаунт изменился. Войдите заново.')
    }
  } catch (e) {
    // Unauthorized responses are handled by request(). A network failure
    // should not discard the form the guest is editing.
  }
}
setInterval(refreshSession, 5000)
document.addEventListener('visibilitychange', refreshSession)
window.addEventListener('pageshow', (e) => {
  if (e.persisted) refreshSession()
})
init()
