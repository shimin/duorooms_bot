package repo

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

type Date int64 // 31.05.2022 -> 2022_05_31, 01.12.2022 -> 2022_12_1

func (date Date) String() string {
	d, m, y := date%100, (date % 10000 / 100), date/10000
	return fmt.Sprintf("%02d.%02d.%d", d, m, y)
}

func (date Date) Day() int {
	return int(date % 100)
}

func (date Date) Time() time.Time {
	d, m, y := date%100, (date % 10000 / 100), date/10000
	return time.Date(int(y), time.Month(m), int(d), 12, 0, 0, 0, time.Local)
}

func (date Date) AddDays(count int64) Date {
	return date
}

func ParseDate(s string) (date Date, ok bool) {
	words := strings.Split(s, ".")
	if len(words) != 3 {
		return
	}
	var vals [3]int
	for i, w := range words {
		val, err := strconv.Atoi(w)
		if err != nil {
			return
		}
		vals[i] = val
	}
	if vals[0] >= 100 || vals[1] >= 100 {
		return
	}
	date = Date(vals[0] + vals[1]*100 + vals[2]*10000)
	ok = true
	return
}

func DateFromTime(t time.Time) Date {
	y, m, d := t.Year(), int(t.Month()), t.Day()
	return Date(d + m*100 + y*10000)
}

func DateFromUnix(sec int64) Date {
	t := time.Unix(sec, 0)
	return DateFromTime(t)
}

type Time int64 // 05:14 -> 514, 13:50 -> 1350

func (t Time) String() string {
	m, h := t%100, t/100
	return fmt.Sprintf("%02d:%02d", h, m)
}

func (t Time) DaySeconds() int {
	m, h := t%100, t/100
	return int(m*60 + h*3600)
}

func (t Time) Duration() time.Duration {
	return time.Second * time.Duration(t.DaySeconds())
}

func TimeFromSeconds(t int) Time {
	h, m := t/3600, (t%3600)/60
	return Time(h*100 + m)
}

func TimeFromTime(t time.Time) Time {
	h, m := t.Hour(), t.Minute()
	return Time(h*100 + m)
}

func ParseTime(s string) (time Time, ok bool) {
	words := strings.Split(s, ":")
	if len(words) != 2 {
		return
	}
	var vals [2]int
	for i, w := range words {
		val, err := strconv.Atoi(w)
		if err != nil {
			return
		}
		vals[i] = val
	}
	if vals[0] >= 24 || vals[1] >= 60 {
		return
	}
	time = Time(vals[0]*100 + vals[1])
	ok = true
	return
}

type Price int64 // 123.45 -> 12345, 54.00 -> 5400

func (p Price) String() string {
	i, f := p/100, p%100
	return fmt.Sprintf("%d.%02d", i, f)
}

func ParsePrice(s string) (p Price, ok bool) {
	words := strings.Split(s, ".")
	if len(words) > 2 {
		return
	}
	var vals [2]int64
	for i, w := range words {
		val, err := strconv.ParseInt(w, 10, 64)
		if err != nil {
			return
		}
		vals[i] = val
	}
	if vals[1] >= 100 {
		return
	}
	p = Price(vals[0]*100 + vals[1])
	ok = true
	return
}

// Unix time
type Unix int64

func (t Unix) Int64() int64 { return int64(t) }

func (t Unix) Time() time.Time { return time.Unix(int64(t), 0) }

// SetNow time
func (t *Unix) SetNow() {
	*t = Unix(time.Now().Unix())
}

// Password bcrypt
type Password string

// NewPassword with bcrypt
func NewPassword(rawPassword string) Password {
	var p Password
	p.Set(rawPassword)
	return p
}

// Match crypted password
func (p Password) Match(rawPassword string) bool {
	return bcrypt.CompareHashAndPassword([]byte(p), []byte(rawPassword)) == nil
}

// Set password
func (p *Password) Set(rawPassword string) {
	if len(rawPassword) == 0 {
		panic("empty password")
	}
	hash, _ := bcrypt.GenerateFromPassword([]byte(rawPassword), bcrypt.DefaultCost)
	*p = Password(hash)
}
