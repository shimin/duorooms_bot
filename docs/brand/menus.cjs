// Regenerate artwork with playwright-core and Chrome on macOS.
// The Go binary embeds the resulting JPEGs. Building it needs no browser.
const fs = require('node:fs')
const path = require('node:path')
const { chromium } = require('playwright-core')

const pages = {
  home: 'Главное меню',
  help: 'Помощь',
  number: 'Мой номер',
  login: 'Вход с ПК',
  signup: 'Регистрация',
  consent: 'Согласие',
  phone: 'Телефон',
  order: 'Заказ',
  music: 'Музыка',
  shift: 'Анонс смены',
  profile: 'Профиль',
}

async function render() {
  const bg = fs.readFileSync(path.join(__dirname, 'smoke.jpg'), 'base64')
  const target = path.join(__dirname, '../../cmd/bot/menus')
  fs.mkdirSync(target, { recursive: true })
  const browser = await chromium.launch({ channel: 'chrome' })
  try {
    const page = await browser.newPage({
      viewport: { width: 1200, height: 400 },
    })
    await page.setContent(`<!doctype html><html lang="ru"><meta charset="utf-8">
      <style>
        body { margin: 0; height: 100vh; background: #02051b url(data:image/jpeg;base64,${bg}) center / cover no-repeat;
               color: #fffaf1; font-family: "Helvetica Neue", Arial, sans-serif; }
        header { position: absolute; top: 62px; left: 80px; }
        b { display: block; font: 900 102px/1 "Arial Black", sans-serif; letter-spacing: -.085em; }
        h1 { margin: 30px 0 0; font-size: 104px; line-height: 1.06; letter-spacing: -.055em; }
      </style><header><b>2k</b><h1></h1></header></html>`)
    for (const [file, title] of Object.entries(pages)) {
      const width = await page.locator('h1').evaluate((h, label) => {
        h.textContent = label
        return h.getBoundingClientRect().width
      }, title)
      if (width > 760) throw new Error('Title too long: ' + title)
      await page.screenshot({
        path: path.join(target, file + '.jpg'),
        quality: 92,
      })
    }
  } finally {
    await browser.close()
  }
}
render().catch((e) => {
  console.error(e)
  process.exitCode = 1
})
