const days = ['Воскресенье', 'Понедельник', 'Вторник', 'Среда', 'Четверг', 'Пятница', 'Суббота']
const dayShorts = ['ВС', 'ПН', 'ВТ', 'СР', 'ЧТ', 'ПТ', 'СБ']
const months = [
  'января',
  'февраля',
  'марта',
  'апреля',
  'мая',
  'июня',
  'июля',
  'августа',
  'сентября',
  'октября',
  'ноября',
  'декабря'
]

const secondsInDay = 86400
const secondsInHour = 60 * 60

const fmtUnixTime = unix => {
  if (!unix) return ''
  const d = new Date(unix * 1000)
  let hour = d.getHours()
  if (hour < 10) hour = `0${hour}`
  let min = d.getMinutes()
  if (min < 10) min = `0${min}`
  return `${hour}:${min}`
}

const fmtUnixDate = unix => {
  if (!unix) return ''
  const d = new Date(unix * 1000)
  const date = d.getDate()
  const month = months[d.getMonth()]
  return `${date} ${month} ${d.getFullYear()}`
}

const fmtUnixTimedate = unix => {
  if (!unix) return ''
  const d = new Date(unix * 1000)
  let date = d.getDate()
  if (date < 10) date = `0${date}`
  let month = d.getMonth() + 1
  if (month < 10) month = `0${month}`
  let hour = d.getHours()
  if (hour < 10) hour = `0${hour}`
  let min = d.getMinutes()
  if (min < 10) min = `0${min}`
  return `${date}.${month}.${d.getFullYear()} ${hour}:${min}`
}

const fmtUnixDelta = delta => {
  const d = Math.floor(delta / secondsInDay)
  const h = Math.floor((delta % secondsInDay) / secondsInHour)
  const m = Math.floor((delta % secondsInHour) / 60)
  const s = Math.floor(delta % 60)
  if (d == 0) return `${h} ч ${m} мин ${s} сек`
  return `${d} д ${h} ч ${m} мин ${s} сек`
}

const fmtUnixDeltaTime = delta => {
  const h = Math.floor((delta % secondsInDay) / secondsInHour)
  let m = Math.floor((delta % secondsInHour) / 60)
  if (m < 10) m = `0${m}`
  let s = Math.floor(delta % 60)
  if (s < 10) s = `0${s}`
  return `${h}:${m}:${s}`
}

const unixToDate = unix => new Date(unix * 1000)

const nowUnix = () => dateToUnix(new Date())

const dateToUnix = d => {
  return Math.floor(d.getTime() / 1000)
}

const timeOffset = new Date().getTimezoneOffset() * 60
const removeOffset = unix => unix + timeOffset

export default {
  days,
  dayShorts,
  months,
  secondsInDay,
  secondsInHour,
  fmtUnixTime,
  fmtUnixDate,
  fmtUnixTimedate,
  fmtUnixDelta,
  fmtUnixDeltaTime,
  dateToUnix,
  unixToDate,
  nowUnix,
  removeOffset
}
