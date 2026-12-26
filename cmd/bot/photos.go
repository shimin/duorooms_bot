package main

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
)

const maxPhoto = 8 << 20

func readPhoto(r *http.Request, w http.ResponseWriter, b *Action) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxPhoto+16384)
	if err := r.ParseMultipartForm(maxPhoto + 16384); err != nil {
		return problem("Выберите JPEG или PNG до 8 МБ")
	}
	defer r.MultipartForm.RemoveAll()
	if json.Unmarshal([]byte(r.FormValue("action")), b) != nil || b.Op != "intro" {
		return denied
	}
	f, _, err := r.FormFile("picture")
	if err != nil {
		return denied
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxPhoto+1))
	if err != nil || len(data) > maxPhoto {
		return problem("Максимальный размер фото — 8 МБ")
	}
	cfg, kind, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || (kind != "jpeg" && kind != "png") || cfg.Width < 1 || cfg.Height < 1 || cfg.Width+cfg.Height > 10000 || max(cfg.Width, cfg.Height) > 20*min(cfg.Width, cfg.Height) || cfg.Width*cfg.Height > 20000000 {
		return problem("Выберите фото JPEG или PNG до 20 мегапикселей")
	}
	if _, _, err = image.Decode(bytes.NewReader(data)); err != nil {
		return problem("Не удалось прочитать фото")
	}
	b.picture = data
	return nil
}

func savePost(tx *sql.Tx, u User, b Action) error {
	if !u.staff() {
		return denied
	}
	if !validLink(b.Link) {
		return problem("Нужна ссылка на Telegram или Instagram с https://")
	}
	b.Text = strings.TrimSpace(b.Text)
	if len([]rune(plainCaption(u.Name, b.Text))) > 1024 || len(b.Link) > 2048 {
		return problem("Сократите текст или ссылку в анонсе")
	}
	var photo string
	if err := tx.QueryRow("select photo from shift_posts where id=$1 and worker=$2 and starts>now()", b.ID, u.ID).Scan(&photo); err != nil {
		return denied
	}
	if len(b.picture) > 0 {
		photo = fmt.Sprintf("local:%d:%x", u.ID, sha256.Sum256(b.picture))
		if _, err := tx.Exec("insert into shift_photos values($1,$2,$3) on conflict do nothing", photo, u.ID, b.picture); err != nil {
			return err
		}
	}
	if b.PS && (photo == "" || b.Text == "") {
		return problem("Для публикации нужны текст и фото")
	}
	if _, err := tx.Exec("update jobs set state='cancelled' where key like $1 and state='pending'", fmt.Sprintf("post:%d:%%", b.ID)); err != nil {
		return err
	}
	return exec(tx, `update shifts set intro=$2,link=$3,approved=$4,photo=$6,custom_post=true
 where id=$1 and worker=$5 and starts>now()`, b.ID, b.Text, b.Link, b.PS, u.ID, photo)
}

func (a *App) postPhoto(w http.ResponseWriter, r *http.Request, u User) {
	var data []byte
	if !u.staff() || a.db.QueryRow(`select p.data from shift_posts s join shift_photos p on p.ref=s.photo and p.owner=s.worker
 where s.id=$1 and s.worker=$2`, r.PathValue("id"), u.ID).Scan(&data) != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", http.DetectContentType(data))
	w.Write(data)
}

// tbot supports multipart calls for both sendPhoto and editMessageMedia.
type photoRequest struct {
	fields object
	data   []byte
}

func (photoRequest) IsMultipart() bool { return true }
func (p photoRequest) MultipartForm() ([]byte, string, error) {
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	name := "photo"
	if p.fields["media"] != nil {
		name = "image"
	}
	for k, v := range p.fields {
		value := fmt.Sprint(v)
		if k == "media" || k == "reply_markup" {
			raw, err := json.Marshal(v)
			if err != nil {
				return nil, "", err
			}
			value = string(raw)
		}
		if err := writer.WriteField(k, value); err != nil {
			return nil, "", err
		}
	}
	filename := "photo.jpg"
	if http.DetectContentType(p.data) == "image/png" {
		filename = "photo.png"
	}
	file, err := writer.CreateFormFile(name, filename)
	if err != nil {
		return nil, "", err
	}
	if _, err = file.Write(p.data); err != nil {
		return nil, "", err
	}
	if err = writer.Close(); err != nil {
		return nil, "", err
	}
	return buf.Bytes(), writer.FormDataContentType(), nil
}

func (a *App) sendTelegram(method string, msg object, res any) error {
	photo, _ := msg["photo"].(string)
	var data []byte
	if page, ok := strings.CutPrefix(photo, "menu:"); ok {
		var err error
		data, err = files.ReadFile("menus/" + page + ".jpg")
		if err != nil {
			return err
		}
	} else if strings.HasPrefix(photo, "local:") {
		if e := a.db.QueryRow("select data from shift_photos where ref=$1", photo).Scan(&data); e != nil {
			return e
		}
	}
	if data != nil {
		delete(msg, "photo")
		photo = "attach://image"
	}
	if method == "editMessageMedia" {
		media := object{"type": "photo", "media": photo, "caption": msg["caption"]}
		if mode, ok := msg["parse_mode"]; ok {
			media["parse_mode"] = mode
			delete(msg, "parse_mode")
		}
		msg["media"] = media
		delete(msg, "caption")
		delete(msg, "photo")
	}
	if data != nil {
		return a.tg.Do(method, photoRequest{msg, data}, res)
	}
	return a.tg.Do(method, msg, res)
}
