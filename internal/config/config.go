// Package config reads the app's settings from the environment.
// The names match the old SvelteKit app, so production needs no changes.
package config

import (
	"os"
	"strconv"
	"strings"
)

type Config struct {
	Addr        string // listen address, from PORT (default 3000) and HOST
	DatabaseURL string
	Origin      string // public origin without a trailing slash
	AdminEmails []string
	DevLogin    bool

	GitHubID, GitHubSecret string
	GoogleID, GoogleSecret string

	AIKey, AIBaseURL, AIModel string
	AIPriceIn, AIPriceCached  float64
	AIPriceOut                float64
	AIFake                    bool
	Autopilot                 bool     // AUTOPILOT=1 forces it on
	AutopilotSubjects         []string // AUTOPILOT_SUBJECTS=oracle,git: only these subjects (empty: all)

	VMDir       string
	VMImagePath string
	VMMemoryMiB int
	LabNode     string // node binary for the lab helper

	// Oracle SQL subject: oracle://sys:PASSWORD@host:1521/FREE. Empty: off.
	OracleURL, OracleLabPDB, OracleRemotePDB string
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func num(k string, def float64) float64 {
	if f, err := strconv.ParseFloat(os.Getenv(k), 64); err == nil {
		return f
	}
	return def
}

func Load() Config {
	host := env("HOST", "0.0.0.0")
	c := Config{
		Addr:            host + ":" + env("PORT", "3000"),
		DatabaseURL:     os.Getenv("DATABASE_URL"),
		Origin:          strings.TrimRight(env("ORIGIN", "http://localhost:3000"), "/"),
		DevLogin:        os.Getenv("DEV_LOGIN") == "1",
		GitHubID:        os.Getenv("GITHUB_CLIENT_ID"),
		GitHubSecret:    os.Getenv("GITHUB_CLIENT_SECRET"),
		GoogleID:        os.Getenv("GOOGLE_CLIENT_ID"),
		GoogleSecret:    os.Getenv("GOOGLE_CLIENT_SECRET"),
		AIKey:           os.Getenv("AI_API_KEY"),
		AIBaseURL:       strings.TrimRight(env("AI_BASE_URL", "https://api.deepseek.com"), "/"),
		AIModel:         env("AI_MODEL", "deepseek-flash"),
		AIPriceIn:       num("AI_PRICE_IN", 0.15),
		AIPriceCached:   num("AI_PRICE_CACHED", 0.003),
		AIPriceOut:      num("AI_PRICE_OUT", 0.6),
		AIFake:          os.Getenv("AI_FAKE") == "1",
		Autopilot:       os.Getenv("AUTOPILOT") == "1",
		VMDir:           env("VM_DIR", "vm"),
		VMImagePath:     os.Getenv("VM_IMAGE_PATH"),
		VMMemoryMiB:     int(num("VM_MEMORY_MIB", 640)),
		LabNode:         env("LAB_NODE", "node"),
		OracleURL:       os.Getenv("ORACLE_URL"),
		OracleLabPDB:    os.Getenv("ORACLE_LAB_PDB"),
		OracleRemotePDB: os.Getenv("ORACLE_REMOTE_PDB"),
	}
	for _, e := range strings.Split(os.Getenv("AUTOPILOT_SUBJECTS"), ",") {
		if e = strings.ToLower(strings.TrimSpace(e)); e != "" {
			c.AutopilotSubjects = append(c.AutopilotSubjects, e)
		}
	}
	for _, e := range strings.Split(os.Getenv("ADMIN_EMAILS"), ",") {
		if e = strings.ToLower(strings.TrimSpace(e)); e != "" {
			c.AdminEmails = append(c.AdminEmails, e)
		}
	}
	return c
}

func (c Config) Secure() bool { return strings.HasPrefix(c.Origin, "https") }

func (c Config) IsAdminEmail(email string) bool {
	email = strings.ToLower(email)
	for _, e := range c.AdminEmails {
		if e == email {
			return true
		}
	}
	return false
}
