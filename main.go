// Command musik (AlexMusic): hosting MP3 sederhana untuk GTA RP.
package main

import (
	"bufio"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"musik/internal/auth"
	"musik/internal/config"
	"musik/internal/store"
	"musik/internal/track"
	"musik/internal/web"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "hash-password" {
		hashPassword()
		return
	}
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(cfg.DataDir, "mp3"), 0o755); err != nil {
		return err
	}
	db, err := store.Open(filepath.Join(cfg.DataDir, "musik.db"))
	if err != nil {
		return err
	}
	defer db.Close()

	svc := track.NewService(db, filepath.Join(cfg.DataDir, "mp3"), cfg.MaxUploadMB<<20)
	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           web.New(svc, auth.New(cfg.AdminUser, cfg.PasswordHash), cfg.BaseURL, cfg.MaxUploadMB).Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
	log.Println("listen di", cfg.Addr)
	return srv.ListenAndServe()
}

func hashPassword() {
	fmt.Fprint(os.Stderr, "Password: ")
	line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	h, err := bcrypt.GenerateFromPassword([]byte(strings.TrimRight(line, "\r\n")), bcrypt.DefaultCost)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(string(h))
}
