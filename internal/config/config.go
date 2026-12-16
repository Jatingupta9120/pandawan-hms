// Package config loads all runtime settings from env in one place.
package config

import (
	"os"
	"strconv"
)

type Config struct {
	Addr          string // HTTP listen address
	DataDir       string // SQLite DB + KYC images live here
	PublicBaseURL string // used to build QR code URLs, e.g. https://hms.pandawanresort.in
	HotelName     string
	HotelGSTIN    string
	HotelAddress  string
	StateCode     string // GST state code; UP = 09 (intra-state => CGST+SGST)
	SeedDemo      bool   // seed demo rooms/menu/staff on empty DB
	// ClientIPHeader is a proxy-set header holding the real client IP (Render:
	// CF-Connecting-IP). Empty means use the TCP peer address.
	ClientIPHeader string
}

func Load() Config {
	return Config{
		Addr:    env("ADDR", ":8080"),
		DataDir: env("DATA_DIR", "./data"),
		// Render injects RENDER_EXTERNAL_URL (https://<service>.onrender.com).
		PublicBaseURL:  env("PUBLIC_BASE_URL", env("RENDER_EXTERNAL_URL", "http://localhost:8080")),
		HotelName:      env("HOTEL_NAME", "The Pandawan Resort"),
		HotelGSTIN:     env("HOTEL_GSTIN", "09AAAAA0000A1Z5"),
		HotelAddress:   env("HOTEL_ADDRESS", "Hastinapur, Meerut, Uttar Pradesh"),
		StateCode:      env("GST_STATE_CODE", "09"),
		SeedDemo:       envBool("SEED_DEMO", true),
		ClientIPHeader: env("CLIENT_IP_HEADER", ""),
	}
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func envBool(k string, def bool) bool {
	if v, err := strconv.ParseBool(os.Getenv(k)); err == nil {
		return v
	}
	return def
}
