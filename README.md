# DuoRooms Bot

Telegram-бот на Go с PostgreSQL, Redis и встроенной админкой на Vue.
Бот получает сообщения через long polling. Для каждого токена запускайте один экземпляр.

## Локальный запуск

Нужны Go 1.25+, Node.js 22, Yarn Classic и Docker Compose.

```sh
docker compose up -d
make prepare
# Укажите bot.access_token тестового бота в config.bot.yml.
make test
make bot
```

Команда `make prepare` сохраняет существующий конфиг. Для сборки со статикой
используйте `make bot_full_build`, затем `BOT_CONFIG=config.bot.yml ./bot`.
Админка находится на `http://127.0.0.1:12050/admin`. Логин `admin`,
пароль задаётся в `web.admin_password`. При пустом пароле вход закрыт.

## Доставка на VPS

GitHub Actions проверяет pull requests и пуши в main, собирает фронтенд и Linux amd64.
Только пуш в main публикует исполняемый файл как предварительный релиз.
Ключей от VPS и токена Telegram в GitHub нет.

Таймер `duorooms-update.timer` проверяет main раз в три минуты. Скрипт
`deploy/systemd/update` сверяет идентификатор репозитория, SHA коммита, успешный
запуск ci.yml, автора релиза и SHA-256 файла из GitHub API. После перезапуска
он проверяет SHA в `/build-info`. При неудаче восстанавливает предыдущий бинарный
файл. Миграции БД применяются при старте и автоматически не откатываются.

Для новой выделенной установки на Debian 13 нужны PostgreSQL 17 и Redis
с локальными портами, Python 3, sudo и openssl. Скрипт `deploy/systemd/provision`
рассчитан на чистые службы и устанавливает пароль Redis для всего экземпляра.
Запускайте его один раз от root из каталога `deploy/systemd`, подав токен
одной строкой через stdin. При переносе в другой репозиторий обновите REPO и REPO_ID.
Системные файлы в deploy/systemd устанавливаются отдельно от релизов приложения.

```sh
systemctl status duorooms duorooms-update.timer
journalctl -u duorooms -u duorooms-update -n 50
curl -fsS http://127.0.0.1:12050/build-info
```

Конфиг на сервере хранится в `/etc/duorooms/config.yml` с правами 0600.
После смены токена выполните `systemctl restart duorooms`.
Для доступа к админке с компьютера используйте SSH-туннель
`ssh -N -L 12050:127.0.0.1:12050 user@server`.
