// Package config memuat konfigurasi dari environment.
package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	BaseURL      string
	AdminUser    string
	PasswordHash string
	MaxUploadMB  int64
	DataDir      string
	Addr         string
}

func Load() (Config, error) {
	c := Config{
		BaseURL:      strings.TrimRight(os.Getenv("BASE_URL"), "/"),
		AdminUser:    os.Getenv("ADMIN_USER"),
		PasswordHash: os.Getenv("ADMIN_PASSWORD_HASH"),
		DataDir:      get("DATA_DIR", "data"),
		Addr:         get("ADDR", "127.0.0.1:8080"),
		MaxUploadMB:  20,
	}
	if v := os.Getenv("MAX_UPLOAD_MB"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n <= 0 {
			return c, fmt.Errorf("MAX_UPLOAD_MB tidak valid: %q", v)
		}
		c.MaxUploadMB = n
	}
	if c.BaseURL == "" || c.AdminUser == "" || c.PasswordHash == "" {
		return c, errors.New("BASE_URL, ADMIN_USER, dan ADMIN_PASSWORD_HASH wajib diisi")
	}
	return c, nil
}

func get(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
