package main

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/shimin/tbot"
)

const homeText = "<b>Две комнаты · Чебоксары</b>\nЧто планируем сегодня?"
const helpText = "Здесь можно узнать свой номер, войти с компьютера и настроить уведомления."

func inline(rows ...[]object) object         { return object{"inline_keyboard": rows} }
func actionButton(label, data string) object { return object{"text": label, "callback_data": data} }
func primary(button object) object {
	button["style"] = "primary"
	return button
}

// Queue a stable asset name, not an image or a public download URL.
func menuBody(page, caption string, markup object) object {
	return object{"photo": "menu:" + page, "caption": caption, "parse_mode": "HTML", "reply_markup": markup}
}

func menuLink(label, page string, desk int) object {
	return actionButton(label, "menu:"+page+":"+strconv.Itoa(desk))
}

// Keep the original notification available when opening the menu.
func notificationButtons(button object) object {
	return inline([]object{primary(button)}, []object{actionButton("🏠 Главное меню", "menu:open")})
}

func copyMenu(page, caption, value string, desk int) object {
	return menuBody(page, caption, inline(
		[]object{primary(object{"text": "📋 Скопировать", "copy_text": object{"text": value}})},
		[]object{menuLink("⬅️ Назад", "help", desk), menuLink("🏠 Главное меню", "home", desk)},
	))
}

func (a *App) menuPage(u User, desk int, help bool) object {
	base := a.cfg.Club.URL
	login := menuLink("💻 Вход с ПК", "login", desk)
	if help {
		return menuBody("help", helpText, inline(
			[]object{menuLink("🪪 Мой номер", "id", desk), login},
			[]object{appButton("⚙️ Профиль и подписки", base+"/app?view=profile")},
			[]object{menuLink("⬅️ Назад", "home", desk)},
		))
	}
	book := appButton("🛋️ Бронь", base+"/app?view=book")
	menu := appButton("🍵 Меню", base+"/app?view=menu")
	if desk > 0 {
		menu = primary(appButton(fmt.Sprintf("🪑 Стол %d", desk), fmt.Sprintf("%s/app?table=%d&view=menu", base, desk)))
	} else {
		primary(book)
	}
	songs := appButton("🎵 Музыка", base+"/app?view=songs")
	visits := appButton("🧾 Визиты", base+"/app?view=profile")
	calendar := appButton("📅 График", base+"/app?view=shifts")
	hint := menuLink("❓ Помощь", "help", desk)
	shift := appButton("🛎️ Смена", base+"/staff")
	dj := appButton("🎧 DJ-пульт", base+"/music")
	var work []object
	switch u.Role {
	case "owner":
		work = []object{shift, dj}
	case "staff", "admin":
		work = []object{shift, appButton("📊 Отчёты", base+"/staff?view=reports")}
	case "dj":
		work = []object{dj, login}
	}
	rows := [][]object{{book, menu}, {songs, visits}, {calendar, hint}}
	if len(work) > 0 {
		rows = [][]object{{book, menu, songs}, {visits, calendar, hint}, work}
	}
	if a.canDonate(u) {
		rows = append(rows, []object{appButton("🍜 Подать разработчику на еду", base+"/app?view=donate")})
	}
	return menuBody("home", homeText, inline(rows...))
}

func agePrompt() object {
	return menuBody("signup", "<b>Две комнаты · Чебоксары</b>\nПодтвердите, что вам уже есть 18 лет.", inline(
		[]object{primary(actionButton("🔞 Мне есть 18 лет", "signup:age"))},
		[]object{menuLink("❓ Помощь", "help", 0)},
	))
}

func (a *App) consentPrompt(version string) object {
	base := a.cfg.Club.URL
	return menuBody("consent", "Вы согласны на обработку персональных данных?\nОтзыв согласия остановит членство и отменит брони без посадки.", inline(
		[]object{{"text": "📄 Согласие", "url": base + "/consent"}, {"text": "🔐 Политика", "url": base + "/policy"}},
		[]object{primary(actionButton("✅ Согласен", "signup:agree:"+version[:12]))},
		[]object{actionButton("✖️ Отказаться", "signup:decline")},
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
	case "menu:id": // Old inline keyboards did not include a table number.
		m.Text = "/id"
	case "menu:login":
		m.Text = "/login"
	case "signup:age":
		m.Text = "Мне есть 18 лет"
		editID = q.Message.ID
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
		if !ok || err != nil || d < 0 || d > 11 {
			return nil
		}
		switch view {
		case "home":
			m.Text = "/start"
		case "help", "id", "login":
			m.Text = "/" + view
		default:
			return nil
		}
		desk = d
		editID = q.Message.ID
	}
	return a.telegramMessage(updateID, m, editID, desk)
}
