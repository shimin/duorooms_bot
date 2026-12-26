package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/shimin/tbot"
)

// The sender and the calendar share one immutable copy of the approved content.
// A subsequent edit or reassignment must not change what an earlier job publishes.
type shiftPost struct {
	ID, Revision               int64
	Author, Intro, Photo, Link string
}

const approvedPostSQL = `select p.id,s.revision,m.name,p.intro,p.photo,p.link
 from shift_posts p join shifts s on s.id=p.id join member m on m.id=s.worker
 where p.approved and p.photo<>'' and p.intro<>'' and p.starts>now()
 and m.registered is not null and s.closed is null`

func (p *shiftPost) scan(r *sql.Row) error {
	return r.Scan(&p.ID, &p.Revision, &p.Author, &p.Intro, &p.Photo, &p.Link)
}

func (p shiftPost) prepare(tx *sql.Tx, simulate bool) (string, error) {
	body, _ := json.Marshal(p)
	fingerprint := digest(string(body))
	_, err := tx.Exec(`insert into calendar_posts(shift_id,revision,fingerprint,author,intro,photo,link,published_at)
 values ($1,$2,$3,$4,$5,$6,$7,case when $8 then clock_timestamp() end)
 on conflict(shift_id,fingerprint) do update set published_at=excluded.published_at
 where $8`, p.ID, p.Revision, fingerprint, p.Author, p.Intro, p.Photo, p.Link, simulate)
	return fingerprint, err
}

func (a *App) demoPublication(tx *sql.Tx, u User, b Action) error {
	if !a.demo || !u.staff() || u.Paused {
		return denied
	}
	var p shiftPost
	if err := p.scan(tx.QueryRow(approvedPostSQL+" and s.id=$1 and s.worker=$2 and s.revision=$3", b.ID, u.ID, b.Revision)); err != nil {
		return problem("Сначала сохраните и одобрите анонс своей смены")
	}
	_, err := p.prepare(tx, true)
	return err
}

// Publish only after Telegram accepts the send/edit. A failed, pending or
// obsolete delivery must not expose the new text or photo.
func (a *App) completeJob(key string, messageID int64) error {
	_, err := a.db.Exec(`with delivered as (
   update jobs set state='sent',result=$2,body='{}'
   where key=$1 and state='sending' returning key,fingerprint
 )
 update calendar_posts p set published_at=clock_timestamp()
 from delivered d where d.key like 'post:%' and p.fingerprint=d.fingerprint
 and p.shift_id::text=split_part(d.key,':',2) and $2>0`, key, messageID)
	return err
}

func (a *App) calendarPhoto(w http.ResponseWriter, r *http.Request, _ User) {
	var photo string
	var data []byte
	err := a.db.QueryRow(`select p.photo,f.data from published_posts p
 left join shift_photos f on f.ref=p.photo and f.owner=p.worker where p.photo_key=$1`, r.PathValue("key")).Scan(&photo, &data)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	// Never redirect a browser to the token-bearing Telegram download URL.
	if !strings.HasPrefix(photo, "local:") && a.tg != nil {
		data, err = a.telegramPhoto(r, photo)
	}
	kind := http.DetectContentType(data)
	if err != nil || (kind != "image/jpeg" && kind != "image/png") {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", kind)
	w.Write(data)
}

func (a *App) telegramPhoto(r *http.Request, photo string) ([]byte, error) {
	url, err := a.tg.GetFileLink(&tbot.RequestGetFile{FileID: photo})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	client := http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	const limit = 10 << 20
	if res.StatusCode != http.StatusOK || res.ContentLength > limit {
		return nil, fmt.Errorf("photo unavailable")
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if len(data) > limit {
		return nil, fmt.Errorf("photo too large")
	}
	return data, err
}
