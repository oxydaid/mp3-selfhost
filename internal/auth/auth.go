// Package auth: login admin tunggal, sesi, dan pembatas percobaan gagal.
package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"
)

const (
	SessionTTL  = 7 * 24 * time.Hour
	maxFailures = 5
	window      = time.Minute
)

var (
	ErrBadCredentials = errors.New("username atau password salah")
	ErrRateLimited    = errors.New("terlalu banyak percobaan, coba lagi sebentar")
)

// Auth menyimpan sesi di memori (shortcut: sesi hilang saat restart, admin login ulang).
type Auth struct {
	user string
	hash []byte

	mu       sync.Mutex
	sessions map[string]time.Time
	fails    map[string][]time.Time
}

func New(user, hash string) *Auth {
	return &Auth{user: user, hash: []byte(hash), sessions: map[string]time.Time{}, fails: map[string][]time.Time{}}
}

// Login mengembalikan token sesi baru.
func (a *Auth) Login(user, pass, ip string) (string, error) {
	a.mu.Lock()
	recent := a.recentFails(ip)
	a.mu.Unlock()
	if recent >= maxFailures {
		return "", ErrRateLimited
	}

	userOK := subtle.ConstantTimeCompare([]byte(user), []byte(a.user)) == 1
	passOK := bcrypt.CompareHashAndPassword(a.hash, []byte(pass)) == nil // selalu dijalankan
	a.mu.Lock()
	defer a.mu.Unlock()
	if !userOK || !passOK {
		a.fails[ip] = append(a.fails[ip], time.Now())
		return "", ErrBadCredentials
	}
	delete(a.fails, ip)
	b := make([]byte, 32)
	rand.Read(b)
	tok := hex.EncodeToString(b)
	a.sessions[tok] = time.Now().Add(SessionTTL)
	return tok, nil
}

func (a *Auth) Valid(token string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	exp, ok := a.sessions[token]
	if ok && time.Now().After(exp) {
		delete(a.sessions, token)
		return false
	}
	return ok
}

func (a *Auth) Logout(token string) {
	a.mu.Lock()
	delete(a.sessions, token)
	a.mu.Unlock()
}

// recentFails memangkas catatan lama; harus dipanggil dengan a.mu terkunci.
func (a *Auth) recentFails(ip string) int {
	cut := time.Now().Add(-window)
	kept := a.fails[ip][:0]
	for _, t := range a.fails[ip] {
		if t.After(cut) {
			kept = append(kept, t)
		}
	}
	if len(kept) == 0 {
		delete(a.fails, ip)
	} else {
		a.fails[ip] = kept
	}
	return len(kept)
}
