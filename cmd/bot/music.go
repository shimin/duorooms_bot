package main

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/tcolgate/mp3"
)

const fileLimit = 50 << 20

var mediaLock sync.Mutex

func (a *App) canUpload(uid int64) bool {
	var yes bool
	e := a.db.QueryRow("select exists(select from visits where uid=$1 and ended is null) and (select count(*) from tracks where uid=$1 and state='queued')<2", uid).Scan(&yes)
	return e == nil && yes
}
func (a *App) music(tx *sql.Tx, u User, b Action, shift int64) error {
	if b.Op == "attach" {
		if !u.dj() || b.File == "" {
			return denied
		}
		return exec(tx, `update tracks set file=$2 where id=$1 and state='queued' and source<>'' and file is null
   and not exists(select from tracks where file=$2 and state in ('playing','queued'))`, b.ID, b.File)
	}
	if b.Op == "track" || b.Op == "link" {
		if shift == 0 || len(b.Text) > 180 || strings.TrimSpace(b.Text) == "" {
			return denied
		}
		if b.Op == "link" {
			parsed, e := url.Parse(b.Link)
			if e != nil || parsed.Scheme != "https" || parsed.Hostname() == "" || parsed.User != nil || strings.Contains(b.Link, "\\") || b.File != "" {
				return denied
			}
			if parsed.Host != "music.yandex.ru" && !strings.HasSuffix(strings.ToLower(parsed.Path), ".mp3") {
				return denied
			}
		} else if b.File == "" {
			return denied
		}
		return exec(tx, `insert into tracks(uid,shift_id,title,source,file)
 select $1,$2,$3,$4,nullif($5::text,'') where exists(select from visits where uid=$1 and ended is null)
 and (select count(*) from tracks where uid=$1 and state='queued')<2
 and not exists(select from tracks where file=$5 and state in ('queued','playing'))`, u.ID, shift, b.Text, b.Link, b.File)
	}
	if b.Op == "like" {
		return exec(tx, `insert into likes(track,uid) select id,$1 from tracks where id=$2 and state in ('queued','playing','played') and file is not null and exists(select from visits where uid=$1 and ended is null)
 and not exists(select from likes l join tracks v on v.id=l.track where l.uid=$1 and v.file=tracks.file)
 on conflict do nothing`, u.ID, b.ID)
	}
	if !u.dj() {
		return denied
	}
	switch b.Op {
	case "mode":
		if b.Value != "guest" && b.Value != "mixed" && b.Value != "yandex" {
			return denied
		}
		if b.Text != "" {
			if b.Text != "music" && b.Text != "radio" {
				return denied
			}
			if err := exec(tx, "insert into settings values('background',$1) on conflict(key) do update set val=$1", b.Text); err != nil {
				return err
			}
		}
		return exec(tx, "insert into settings values('mode',$1) on conflict(key) do update set val=$1", b.Value)
	case "fulfilled":
		return exec(tx, "update tracks set state='played',started=now() where id=$1 and state='queued' and file is null and source<>''", b.ID)
	case "dismiss":
		return exec(tx, "update tracks set state='rejected',file=null where id=$1 and state='queued'", b.ID)
	case "raise":
		return exec(tx, "update tracks set rank=(select max(rank)+1 from tracks) where id=$1 and state='queued'", b.ID)
	case "skip":
		if err := exec(tx, "update tracks set state='played',position_ms=0 where id=$1 and state='playing'", b.ID); err != nil {
			return err
		}
		return expireMusic(tx, 0)
	case "play":
		if _, e := tx.Exec("update tracks set state='played' where state='playing'"); e != nil {
			return e
		}
		return exec(tx, `update tracks set state='playing',started=now(),position_ms=0 where id=$1 and state in ('queued','played') and file is not null
  and not exists(select from settings where key='mode' and val='yandex')`, b.ID)
	}
	return denied
}
func expireMusic(tx *sql.Tx, shift int64) error {
	_, e := tx.Exec(`update tracks set state='expired',file=null where shift_id=$1 and state='queued'`, shift)
	if e != nil {
		return e
	}
	_, e = tx.Exec(`update tracks set file=null where state not in ('playing','queued') and file is not null
 and shift_id in(select id from shifts where closed is not null)
 and file not in(select file from music_rating where votes>0 and recent is not null order by votes desc,recent desc,last_id desc limit 100)
 and not exists(select from tracks x where x.file=tracks.file and x.state in ('playing','queued'))`)
	return e
}
func (a *App) cleanup() error {
	mediaLock.Lock()
	defer mediaLock.Unlock()
	tx, e := a.db.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if _, e = tx.Exec("select pg_advisory_xact_lock(206212)"); e != nil {
		return e
	}
	if e = expireMusic(tx, 0); e != nil {
		return e
	}
	if e = tx.Commit(); e != nil {
		return e
	}
	entries, e := os.ReadDir(a.media)
	if e != nil {
		return e
	}
	for _, f := range entries {
		if !strings.HasSuffix(f.Name(), ".mp3") && !strings.HasPrefix(f.Name(), ".upload-") {
			continue
		}
		var used bool
		if e = a.db.QueryRow("select exists(select from tracks where file=$1)", f.Name()).Scan(&used); e != nil {
			return e
		}
		if !used {
			if e = os.Remove(filepath.Join(a.media, f.Name())); e != nil {
				return e
			}
		}
	}
	return nil
}
func mp3valid(r io.Reader) (ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	d := mp3.NewDecoder(r)
	var frame mp3.Frame
	var duration time.Duration
	for i := 0; ; i++ {
		var skipped int
		err := d.Decode(&frame, &skipped)
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			return i > 10 && duration >= time.Second
		}
		if err != nil || frame.Header().Layer() != mp3.Layer3 || frame.Size() <= 0 || (i > 0 && skipped > 0) {
			return false
		}
		duration += frame.Duration()
		if duration > 30*time.Minute {
			return false
		}
	}
}
func (a *App) storeMP3(uid int64, title, key string, src io.Reader) error {
	return a.saveAudio(uid, Action{Op: "track", Key: key, Text: title}, src)
}
func (a *App) saveAudio(uid int64, b Action, src io.Reader) error {
	if !mediaLock.TryLock() {
		return problem("Дождитесь окончания другой загрузки")
	}
	defer mediaLock.Unlock()
	entries, e := os.ReadDir(a.media)
	if e != nil {
		return e
	}
	limit := int64(a.cfg.Club.MediaMB) << 20
	if limit <= 0 {
		limit = 512 << 20
	}
	for _, x := range entries {
		info, e := x.Info()
		if e != nil {
			return e
		}
		limit -= info.Size()
	}
	f, e := os.CreateTemp(a.media, ".upload-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	defer f.Close()
	h := sha256.New()
	size, e := io.Copy(io.MultiWriter(f, h), io.LimitReader(src, fileLimit+1))
	if e != nil || size > fileLimit || size > limit {
		return problem("Превышен размер файла или квота")
	}
	if _, e = f.Seek(0, 0); e != nil || !mp3valid(f) {
		return problem("Нужен корректный MP3 длительностью до 30 минут")
	}
	name := hex.EncodeToString(h.Sum(nil)) + ".mp3"
	if e = os.Rename(f.Name(), filepath.Join(a.media, name)); e != nil {
		return e
	}
	if b.Text == "" {
		b.Text = "Мой трек"
	}
	b.File = name
	return a.perform(uid, b)
}
func (a *App) upload(w http.ResponseWriter, r *http.Request, u User) {
	b := Action{Op: "track", Key: secret(), Text: r.URL.Query().Get("title")}
	if r.URL.Query().Has("request") {
		b.Op = "attach"
		b.ID, _ = strconv.ParseInt(r.URL.Query().Get("request"), 10, 64)
	}
	if r.Header.Get("X-Rights") != "yes" || (b.Op == "track" && !a.canUpload(u.ID)) || (b.Op == "attach" && (!u.dj() || b.ID <= 0)) {
		http.Error(w, "Проверьте права на трек, визит и лимит очереди", 403)
		return
	}
	e := a.saveAudio(u.ID, b, http.MaxBytesReader(w, r.Body, fileLimit+1))
	if e != nil {
		msg := "Проверьте MP3 и очередь"
		var p problem
		if errors.As(e, &p) {
			msg = string(p)
		}
		http.Error(w, msg, 409)
		return
	}
	reply(w, true)
}
func (a *App) audio(w http.ResponseWriter, r *http.Request, u User) {
	var file string
	if !u.dj() || !a.controls(r, r.URL.Query().Get("device")) || a.db.QueryRow("select file from tracks where id=$1 and state='playing'", r.PathValue("id")).Scan(&file) != nil || filepath.Base(file) != file {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "audio/mpeg")
	w.Header().Set("Content-Disposition", fmt.Sprintf("inline; filename=%q", "track.mp3"))
	http.ServeFile(w, r, filepath.Join(a.media, file))
}

func (a *App) lease(w http.ResponseWriter, r *http.Request, u User) {
	c, _ := r.Cookie(a.cookie())
	key := digest(c.Value)
	tab := r.Header.Get("X-Device")
	if !u.dj() || len(tab) != 36 {
		http.Error(w, "Нет доступа", 403)
		return
	}
	if id, err := strconv.ParseInt(r.URL.Query().Get("id"), 10, 64); err == nil && id > 0 {
		pos, err := strconv.Atoi(r.URL.Query().Get("ms"))
		if err == nil && pos >= 0 && pos <= 1800000 {
			if _, err = a.db.Exec(`update tracks set position_ms=$3 where id=$1 and state='playing'
    and exists(select from dj_lease where tab=$2 and session=$4 and expires>now())`, id, tab, pos, key); err != nil {
				http.Error(w, "Не удалось сохранить позицию", 500)
				return
			}
		}
	}
	if r.URL.Query().Has("stop") {
		a.db.Exec("delete from dj_lease where session=$1 and tab=$2", key, tab)
		reply(w, true)
		return
	}
	var ok bool
	e := a.db.QueryRow(`insert into dj_lease(session,tab,expires) values ($1,$2,now()+interval '20 seconds')
 on conflict(singleton) do update set session=$1,tab=$2,expires=excluded.expires
 where dj_lease.expires<now() or (dj_lease.session=$1 and dj_lease.tab=$2) returning true`, key, tab).Scan(&ok)
	if e != nil {
		http.Error(w, "Пульт уже занят на другом устройстве", 409)
		return
	}
	reply(w, ok)
}
func (a *App) controls(r *http.Request, tab string) bool {
	c, e := r.Cookie(a.cookie())
	if e != nil {
		return false
	}
	var ok bool
	e = a.db.QueryRow("select exists(select from dj_lease where session=$1 and tab=$2 and expires>now())", digest(c.Value), tab).Scan(&ok)
	return e == nil && ok
}
