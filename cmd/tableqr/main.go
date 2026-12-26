// Command tableqr builds the offline, single-page A4 table cards.
package main

import (
	_ "embed"
	"fmt"
	"html/template"
	"log"
	"os"
	"strings"

	"github.com/skip2/go-qrcode"
)

//go:embed sheet.html
var sheet string

type card struct {
	Number, Size int
	PS           bool
	Address      string
	Path         string
}

func makeCard(n int) (card, error) {
	c := card{Number: n, PS: n <= 3, Address: fmt.Sprintf("2k.partyhard.su/t/%02d", n)}
	q, err := qrcode.New("https://"+c.Address, qrcode.High)
	if err != nil {
		return card{}, err
	}
	// Keep the quiet zone and draw horizontal runs as vectors for sharp printing.
	m := q.Bitmap()
	c.Size = len(m)
	var path strings.Builder
	for y, row := range m {
		for x := 0; x < len(row); {
			if !row[x] {
				x++
				continue
			}
			start := x
			for x < len(row) && row[x] {
				x++
			}
			fmt.Fprintf(&path, "M%d %dh%dv1H%dz", start, y, x-start, start)
		}
	}
	c.Path = path.String()
	return c, nil
}

func main() {
	var cards []card
	for n := 1; n <= 11; n++ {
		c, err := makeCard(n)
		if err != nil {
			log.Fatal(err)
		}
		cards = append(cards, c)
	}
	t := template.Must(template.New("sheet").Parse(sheet))
	if err := t.Execute(os.Stdout, cards); err != nil {
		log.Fatal(err)
	}
}
