package main

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/shimin/tbot"
)

const homeText = "<b>Две комнаты · Чебоксары</b>\n\nЧто планируем сегодня?"

const helpText = `<b>Помощь</b>

<b>Меню и вход</b>
/start — главное меню
/id — номер гостя
/login — код для входа с компьютера

<b>Уведомления</b>
/stop — отключить анонсы и акции

<b>Членство</b>
<code>/revoke</code> — отозвать согласие и остановить членство. Брони без посадки отменятся. После новой регистрации будет действовать базовая категория.`

func inline(rows ...[]object) object         { return object{"inline_keyboard": rows} }
func actionButton(label, data string) object { return object{"text": label, "callback_data": data} }
func menuBody(text string, markup object) object {
	return object{"text": text, "parse_mode": "HTML", "reply_markup": markup, "link_preview_options": object{"is_disabled": true}}
}

func (a *App) menuPage(role string, desk int, help bool) object {
	base := a.cfg.Club.URL
	if help {
		return menuBody(helpText, inline(
			[]object{actionButton("🪪 Мой номер", "menu:id"), actionButton("💻 Код входа", "menu:login")},
			[]object{appButton("⚙️ Профиль", base+"/app?view=profile"), actionButton("⬅️ Назад", "menu:home:"+strconv.Itoa(desk))},
		))
	}
	menu := appButton("🍵 Меню", base+"/app?view=menu")
	if desk > 0 {
		menu = appButton(fmt.Sprintf("🪑 Стол №%d", desk), fmt.Sprintf("%s/app?table=%d&view=menu", base, desk))
	}
	rows := [][]object{
		{appButton("🛋️ Бронь", base+"/app?view=book"), menu},
		{appButton("🎵 Музыка", base+"/app?view=songs"), appButton("🧾 Мои визиты", base+"/app?view=profile")},
	}
	shift := appButton("🛎️ Смена", base+"/staff")
	dj := appButton("🎧 DJ-пульт", base+"/music")
	switch role {
	case "owner":
		rows = append(rows, []object{shift, dj})
	case "staff", "admin":
		rows = append(rows, []object{shift, appButton("📊 Отчёты", base+"/staff?view=reports")})
	case "dj":
		rows = append(rows, []object{dj, actionButton("💻 Вход на ПК", "menu:login")})
	}
	rows = append(rows, []object{appButton("📅 График", base+"/app?view=shifts"), actionButton("❓ Помощь", "menu:help:"+strconv.Itoa(desk))})
	return menuBody(homeText, inline(rows...))
}

func agePrompt() object {
	return menuBody("<b>Две комнаты · Чебоксары</b>\n\nДля регистрации подтвердите, что вам уже исполнилось 18 лет.", inline([]object{actionButton("🔞 Мне есть 18 лет", "signup:age")}))
}

func (a *App) consentPrompt(version string) object {
	base := a.cfg.Club.URL
	return menuBody(`<b>Обработка персональных данных</b>

Прочитайте согласие и политику, затем выберите ответ.

Отзыв согласия остановит членство и отменит брони без посадки. При повторной регистрации будет действовать базовая категория.`,
		inline(
			[]object{{"text": "📄 Согласие", "url": base + "/consent"}, {"text": "🔐 Политика", "url": base + "/policy"}},
			[]object{actionButton("✅ Согласен", "signup:agree:"+version[:12]), actionButton("✖️ Отказаться", "signup:decline")},
		))
}

// Only allow known actions. Never treat arbitrary callback data or the bot's
// original message as a command from the guest.
func (a *App) menuCallback(updateID int64, q *tbot.CallbackQuery) error {
	if a.tg != nil {
		if err := a.tg.Do("answerCallbackQuery", object{"callback_query_id": q.ID}, nil); err != nil {
			a.OnTBotError(err)
		}
	}
	m := &tbot.Message{From: q.From, Chat: q.Message.Chat}
	var editID int64
	var desk int
	switch q.Data {
	case "menu:open":
		m.Text = "/start"
	case "menu:id":
		m.Text = "/id"
	case "menu:login":
		m.Text = "/login"
	case "signup:age":
		m.Text = "Мне есть 18 лет"
	case "signup:decline":
		m.Text = "Отказаться"
	case "signup:agree:" + a.cfg.documentVersion()[:12]:
		m.Text = "Согласен · " + a.cfg.documentVersion()[:12]
	default:
		if strings.HasPrefix(q.Data, "signup:agree:") {
			// A button from an older document must restart the age/consent flow.
			m.Text = "/start"
			break
		}
		view, n, ok := strings.Cut(strings.TrimPrefix(q.Data, "menu:"), ":")
		d, err := strconv.Atoi(n)
		if !ok || err != nil || d < 0 || d > 11 || (view != "home" && view != "help") {
			return nil
		}
		desk = d
		editID = q.Message.ID
		if view == "help" {
			m.Text = "/help"
		} else {
			m.Text = "/start"
		}
	}
	return a.telegramMessage(updateID, m, editID, desk)
}
