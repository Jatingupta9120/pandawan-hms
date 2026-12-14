package booking

import (
	_ "embed"
	"html/template"
)

//go:embed booking.html
var bookingHTML []byte

type sheetData struct {
	HotelName string
	Codes     []QrCode
	AuthToken string
}

// sheetTmpl is the printable A4 standee sheet: 6 cards per page.
var sheetTmpl = template.Must(template.New("sheet").Parse(`<!DOCTYPE html>
<html lang="en"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>QR codes — {{.HotelName}}</title>
<style>
@page { size: A4; margin: 10mm; }
* { box-sizing: border-box; }
body { margin: 0; font-family: system-ui, -apple-system, "Segoe UI", Roboto, sans-serif; color: #1a1a1a; }
.grid { display: grid; grid-template-columns: 1fr 1fr; gap: 6mm; }
.card { border: 1.5px solid #1E5B3F; border-radius: 4mm; padding: 5mm; text-align: center;
        height: 88mm; display: flex; flex-direction: column; align-items: center; justify-content: space-between;
        break-inside: avoid; page-break-inside: avoid; }
.label { font-size: 22pt; font-weight: 800; color: #1E5B3F; }
.card img { width: 52mm; height: 52mm; image-rendering: pixelated; }
.cta { font-size: 11pt; font-weight: 600; }
.hotel { font-size: 9pt; color: #555; letter-spacing: .04em; text-transform: uppercase; }
.noprint { padding: 8px; text-align: center; }
@media print { .noprint { display: none; } }
</style></head><body>
<div class="noprint"><button onclick="window.print()">Print</button></div>
<div class="grid">
{{- range .Codes}}
<div class="card">
  <div class="label">{{.Label}}</div>
  <img src="/api/qr/{{.Token}}.png?token={{$.AuthToken}}" alt="QR code for {{.Label}}">
  <div class="cta">Scan to order food &amp; request service</div>
  <div class="hotel">{{$.HotelName}}</div>
</div>
{{- end}}
</div>
</body></html>
`))
