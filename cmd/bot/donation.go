package main

import (
	"errors"
	"log"
	"os"
	"regexp"
	"strconv"

	"github.com/joho/godotenv"
	"github.com/skip2/go-qrcode"
)

type donation struct {
	Phone string `json:"phone"`
	URL   string `json:"url"`
	QR    []byte `json:"qr"`
}

// Read only these settings. The process environment overrides the local file.
func loadDonation(path string) *donation {
	values, err := godotenv.Read(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		log.Print("Cannot read donation settings, donations disabled")
		return nil
	}
	get := func(key string) string {
		if value, ok := os.LookupEnv(key); ok {
			return value
		}
		return values[key]
	}
	enabled, _ := strconv.ParseBool(get("DONATIONS_ENABLED"))
	if !enabled {
		return nil
	}
	d := &donation{Phone: get("DONATION_PHONE"), URL: get("DONATION_URL")}
	if !regexp.MustCompile(`^\+7[0-9]{10}$`).MatchString(d.Phone) ||
		!regexp.MustCompile(`^https://t\.tb\.ru/pm_short/[A-Za-z0-9_-]+$`).MatchString(d.URL) {
		log.Print("Invalid donation settings, donations disabled")
		return nil
	}
	d.QR, err = qrcode.Encode(d.URL, qrcode.Medium, 440)
	if err != nil {
		log.Print("Cannot create donation QR, donations disabled")
		return nil
	}
	return d
}

func (a *App) canDonate(u User) bool {
	return a.donation != nil && (u.manager() || u.Role == "staff" ||
		u.Role == "guest" && (u.Tier == "top" || u.Tier == "vip"))
}
