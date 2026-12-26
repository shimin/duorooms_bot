'use strict'

const player = document.querySelector('#deck audio')
const connectButton = document.querySelector('#connect')
const mixerID = 'njdgncfmmkplkphiklicgdonhjbmjlde'
let connected = false
let syncing = false
let needsSync = false
let lastLease = 0
let failedTrack = 0
let mixerSeen = false
let connecting = false
const backgrounds = { music: 'Яндекс Музыка', radio: 'Яндекс Радио' }
function consolePanel() {
  const { mode, background } = S.mode[0]
  const oauth = S.yandex
    ? S.connected?.length
      ? button('Отвязать Яндекс ID · ' + esc(S.connected[0].login), 'unlink')
      : button('Привязать Яндекс ID', 'yandex')
    : ''
  const instructions =
    '<ol><li><a href="/2k-dj.zip" download>Скачайте расширение 2K</a> и распакуйте архив. В Chrome на странице <code>chrome://extensions</code> включите режим разработчика и нажмите «Загрузить распакованное расширение». Выберите папку с manifest.json и обновите пульт.</li>' +
    '<li>Войдите в Яндекс в том же профиле Chrome. Откройте плейлист, Мою волну или станцию. На этой вкладке нажмите значок расширения 2K, затем запустите звук в плеере Яндекса.</li>' +
    '<li>Вернитесь в пульт, включите его и выберите источник. ON означает эфир, OFF — звук вкладки выключен. Во время заявок фоновый плеер продолжает идти без звука.</li></ol>' +
    text(
      'Чтобы отключить вкладку, снова нажмите значок 2K. Для выхода из аккаунта откройте профиль на сайте Яндекса и выберите «Выйти».',
    ) +
    oauth
  return card(
    'Режим эфира',
    (path !== '/music'
      ? text('<a href="/music">Открыть отдельный пульт для Яндекса ↗</a>')
      : '') +
      '<div class="sources">' +
      [
        ['mixed', 'Смешанный'],
        ['guest', 'Гости'],
        ['yandex', 'Яндекс'],
      ]
        .map(([value, title]) =>
          button(
            title,
            'mode',
            { value, text: background },
            mode === value ? 'selected' : 'muted',
          ),
        )
        .join('') +
      '</div>' +
      text(
        {
          mixed: 'Сначала гостевые MP3, затем выбранный фон.',
          guest: 'После последнего MP3 наступит тишина.',
          yandex: 'Звучит только фон. Место в гостевой очереди сохранено.',
        }[mode],
      ) +
      (mode === 'guest'
        ? ''
        : '<div class="sources">' +
          Object.entries(backgrounds)
            .map(([key, title]) =>
              button(
                title,
                'mode',
                { value: mode, text: key },
                background === key ? 'selected' : 'muted',
              ),
            )
            .join('') +
          '</div>') +
      '<div class="provider-links"><a href="https://music.yandex.ru/" target="_blank" rel="noopener noreferrer">Плейлисты и Моя волна ↗</a><a href="https://radio.yandex.ru/" target="_blank" rel="noopener noreferrer">Радиостанции ↗</a></div>' +
      details('Как подключить Яндекс в Chrome', instructions),
    'console',
  )
}
function requestFile(id) {
  return form(
    'upload',
    field(
      'MP3 до 50 МБ',
      'file',
      'file',
      '',
      'accept="audio/mpeg,.mp3" required',
    ) +
      '<label><input required type="checkbox"> Есть право на воспроизведение</label>',
    id ? 'Прикрепить к заявке' : 'Загрузить',
    id ? { id } : {},
  )
}
function requestLink(url) {
  if (!url) return ''
  try {
    const link = new URL(url)
    if (
      link.origin === 'https://music.yandex.ru' &&
      !link.username &&
      !link.password
    )
      return (
        '<a href="' +
        esc(link.href) +
        '" target="_blank" rel="noopener noreferrer">Открыть в Яндекс Музыке ↗</a>'
      )
  } catch {}
  return text(esc(url))
}
function songs(dj) {
  const { mode } = S.mode[0]
  const track = (t) => {
    const paused = t.state === 'playing' && mode === 'yandex'
    return (
      row(
        '<b>' + esc(t.title) + '</b>',
        tag(paused ? 'На паузе' : t.playable ? labels[t.state] : 'Заявка DJ'),
      ) +
      text(
        [esc(t.author), t.mine ? 'Моя заявка' : ''].filter(Boolean).join(' · '),
      ) +
      (dj ? requestLink(t.source) : '') +
      '<div class="controls">' +
      (t.playable
        ? t.liked || !myVisit()
          ? tag('♥ ' + t.votes)
          : button('♥ ' + t.votes, 'like', { id: t.id })
        : '') +
      (dj
        ? (t.playable && t.state !== 'playing' && mode !== 'yandex'
            ? button('Играть', 'play', { id: t.id })
            : '') +
          (t.state === 'playing'
            ? button('Дальше', 'skip', { id: t.id })
            : t.state === 'queued'
              ? (t.playable
                  ? button('Вверх', 'raise', { id: t.id })
                  : button('Отметить исполненной', 'fulfilled', { id: t.id })) +
                button('Убрать', 'dismiss', { id: t.id })
              : '')
        : '') +
      '</div>' +
      (dj && !t.playable
        ? details('Добавить свой файл', requestFile(t.id))
        : '')
    )
  }
  const add = card(
    'Добавить трек',
    myVisit()
      ? text(
          'До двух заявок в очереди. Только файлы с разрешением на воспроизведение.',
        ) +
          requestFile() +
          form(
            'link',
            field('Название', 'text') +
              field('Ссылка на Яндекс Музыку или MP3', 'link', 'url') +
              text(
                'DJ получит ссылку и сможет прикрепить файл. В автоматическую очередь попадают только загруженные MP3.',
              ),
            'Предложить DJ',
          )
      : text('Добавлять треки и голосовать можно после посадки.'),
  )
  const queue = S.queue.filter((t) => t.state !== 'played' && t.playable)
  const waiting = S.queue.filter((t) => !t.playable)
  const recent = S.queue.filter((t) => t.state === 'played')
  return grid(
    stack(
      (dj ? consolePanel() : add) +
        card(
          'Очередь',
          list(
            queue,
            (t, i) =>
              (t.state === 'queued' ? text('№ ' + (i + 1)) : '') + track(t),
            'Очередь свободна',
          ),
        ) +
        (waiting.length ? card('Заявки по ссылкам', list(waiting, track)) : ''),
    ) +
      stack(
        card('Недавно звучали', list(recent.slice(0, 20), track)) +
          card(
            'Топ-100',
            list(
              S.queue
                .filter((t) => t.votes && t.playable && t.started)
                .sort(
                  (a, b) =>
                    b.votes - a.votes ||
                    Date.parse(b.started) - Date.parse(a.started) ||
                    b.id - a.id,
                )
                .slice(0, 100),
              track,
            ),
          ),
      ),
  )
}
function deckStatus(message, warn = false) {
  const out = document.querySelector('#air')
  out.textContent = message
  out.classList.toggle('warn', warn)
}
async function mixer(op, source = null) {
  if (path !== '/music' || !window.chrome?.runtime?.sendMessage) return null
  try {
    const result = await Promise.race([
      chrome.runtime.sendMessage(mixerID, { op, source }),
      new Promise((resolve) => setTimeout(() => resolve(null), 1800)),
    ])
    if (result) mixerSeen = true
    return result
  } catch {
    return null
  }
}
function resetPlayer() {
  player.pause()
  if (player.hasAttribute('src')) {
    player.removeAttribute('src')
    player.load()
  }
  player.dataset.id = ''
  failedTrack = 0
}
function leaseURL(stop = false) {
  const query = new URLSearchParams()
  if (stop) query.set('stop', '1')
  if (player.dataset.id && player.readyState && !player.ended) {
    query.set('id', player.dataset.id)
    query.set('ms', Math.floor(player.currentTime * 1000))
  }
  return '/api/lease?' + query
}
function disconnect() {
  if (connected) mixer('release')
  connected = false
  lastLease = 0
  resetPlayer()
  connectButton.textContent = 'Включить пульт'
  deckStatus('Пульт выключен')
}
async function stopDeck() {
  const url = leaseURL(true)
  disconnect()
  try {
    await request(url, {}, {}, true)
  } catch {}
}
function syncDeck() {
  if (!connected) return
  if (syncing) {
    needsSync = true
    return
  }
  syncing = true
  updateDeck()
    .catch((e) => deckStatus(e.message, true))
    .finally(() => {
      syncing = false
      if (needsSync) {
        needsSync = false
        syncDeck()
      }
    })
}
async function updateDeck() {
  if (!S?.dj || tab !== 'music' || Date.now() - lastLease >= 18000)
    return stopDeck()
  const { mode, background } = S.mode[0]
  const playing = S.queue.find((t) => t.state === 'playing')
  const next = S.queue.find((t) => t.state === 'queued' && t.playable)
  const guest = mode !== 'yandex' && (playing || next)
  if (!guest) {
    if (playing) {
      if (!player.paused) player.pause()
      player.hidden = true
    } else resetPlayer()
  }
  const source = !guest && mode !== 'guest' ? background : null
  const state = await mixer('mix', source)
  if (!connected || needsSync) return
  if (state?.error || (!state && mixerSeen)) {
    player.pause()
    return deckStatus('Проверьте подключение вкладок к расширению 2K', true)
  }
  if (source) {
    if (!state)
      return deckStatus(
        'Фон выключен. Подключите расширение 2K в Chrome.',
        true,
      )
    const name = backgrounds[source]
    if (state[source] === 'missing')
      return deckStatus(name + ' · выберите вкладку значком 2K', true)
    if (state[source] === 'silent')
      return deckStatus(name + ' · запустите звук на вкладке Яндекса', true)
    return deckStatus('В эфире · ' + name)
  }
  if (!guest) return deckStatus('Гостевая очередь пуста')
  if (busy) return
  if (!playing) {
    resetPlayer()
    await run({ op: 'play', id: next.id })
    return
  }
  const changed = +player.dataset.id !== playing.id
  const resume = player.hidden
  player.hidden = false
  if (changed) {
    resetPlayer()
    player.dataset.id = playing.id
    player.src = '/api/audio/' + playing.id + '?device=' + device
    if (playing.position_ms) player.currentTime = playing.position_ms / 1000
  }
  if (player.ended || failedTrack === playing.id) {
    if (failedTrack) notify('MP3 недоступен. Пропускаем запись.')
    return run({ op: 'skip', id: playing.id })
  }
  if (changed || resume) {
    player.play().catch((e) => {
      if (e.name === 'NotAllowedError')
        deckStatus('Нажмите ▶ на плеере для запуска MP3', true)
    })
  }
  deckStatus((player.paused ? 'На паузе · ' : 'В эфире · ') + playing.title)
}
connectButton.onclick = async () => {
  if (connecting) return
  connecting = true
  try {
    if (connected) return await stopDeck()
    await request('/api/lease', {})
    lastLease = Date.now()
    connected = true
    connectButton.textContent = 'Отключить'
    await load()
  } catch (e) {
    if (connected) await stopDeck()
    notify(e.message)
  } finally {
    connecting = false
  }
}
setInterval(async () => {
  if (!connected) return
  try {
    await request(leaseURL(), {})
    if (!connected) return
    lastLease = Date.now()
    syncDeck()
  } catch (e) {
    disconnect()
    notify(e.message)
  }
}, 6000)
setInterval(() => {
  if (connected && Date.now() - lastLease >= 18000) stopDeck()
}, 1000)
window.addEventListener('pagehide', () => {
  if (connected) stopDeck()
})
player.onended = syncDeck
player.onplaying = () => {
  if (connected) syncDeck()
}
player.onpause = () => {
  if (connected) syncDeck()
}
player.onerror = () => {
  if (player.dataset.id && player.hasAttribute('src')) {
    failedTrack = +player.dataset.id
    syncDeck()
  }
}
