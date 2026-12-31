package web

import (
	"os"
	"strconv"
	"time"
)

// Config holds every setting. All come from environment variables.
type Config struct {
	DatabaseURL string
	PublicURL   string // https://... used to set Secure cookies
	Listen      string

	MaxFileMB         int
	MaxPagesPerReport int
	MaxUploadsPerDay  int // per account
	GlobalOCRPagesDay int // Document Intelligence pages per day, all accounts
	GlobalUploadsDay  int
	SignupsPerIPHour  int
	GlobalSignupsDay  int
	SignupsDisabled   bool // kill switch
	ReadOnly          bool // kill switch: no new uploads
	RetentionDays     int
	DocIntelEndpoint  string
	DocIntelKey       string
	SessionDays       int
}

func envInt(k string, d int) int {
	if v := os.Getenv(k); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return d
}

func envBool(k string) bool { v := os.Getenv(k); return v == "1" || v == "true" }

func envStr(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

// LoadConfig reads the environment.
func LoadConfig() Config {
	listen := os.Getenv("LISTEN")
	if listen == "" {
		listen = ":" + envStr("PORT", "8080")
	}
	return Config{
		DatabaseURL: os.Getenv("DATABASE_URL"), PublicURL: os.Getenv("PUBLIC_URL"), Listen: listen,
		MaxFileMB: envInt("MAX_FILE_MB", 20), MaxPagesPerReport: envInt("MAX_PAGES_PER_REPORT", 60),
		MaxUploadsPerDay: envInt("MAX_UPLOADS_PER_DAY", 5), GlobalOCRPagesDay: envInt("GLOBAL_OCR_PAGES_PER_DAY", 200),
		GlobalUploadsDay: envInt("GLOBAL_UPLOADS_PER_DAY", 150), SignupsPerIPHour: envInt("SIGNUPS_PER_IP_HOUR", 5),
		GlobalSignupsDay: envInt("GLOBAL_SIGNUPS_PER_DAY", 100), SignupsDisabled: envBool("SIGNUPS_DISABLED"), ReadOnly: envBool("READ_ONLY"),
		RetentionDays: envInt("RETENTION_DAYS", 7), DocIntelEndpoint: os.Getenv("DOCINTEL_ENDPOINT"), DocIntelKey: os.Getenv("DOCINTEL_KEY"),
		SessionDays: envInt("SESSION_DAYS", 14),
	}
}

func (c Config) sessionTTL() time.Duration { return time.Duration(c.SessionDays) * 24 * time.Hour }
