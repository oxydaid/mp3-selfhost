// Package track berisi entitas lagu dan aturan bisnisnya. Tidak bergantung pada HTTP maupun SQL.
package track

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/dhowden/tag"
)

var (
	ErrNotFound = errors.New("lagu tidak ditemukan")
	ErrInvalid  = errors.New("file bukan MP3 yang valid")
	ErrTooLarge = errors.New("file melebihi batas ukuran")
	ErrNoTitle  = errors.New("judul kosong")
)

type Track struct {
	ID              int64
	Title           string
	Artist          string
	Album           string
	Filename        string
	SizeBytes       int64
	DurationSeconds int // 0 = tidak diketahui
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

// Repository adalah port penyimpanan metadata; implementasinya ada di package store.
type Repository interface {
	Create(ctx context.Context, t *Track) error
	List(ctx context.Context, query string, limit, offset int) ([]Track, int, error)
	UpdateTitle(ctx context.Context, id int64, title string) error
	// Delete menghapus baris dan mengembalikan nama file-nya.
	Delete(ctx context.Context, id int64) (string, error)
	ByFilename(ctx context.Context, filename string) (Track, error)
}

type Service struct {
	repo     Repository
	dir      string
	maxBytes int64
}

func NewService(repo Repository, dir string, maxBytes int64) *Service {
	return &Service{repo: repo, dir: dir, maxBytes: maxBytes}
}

// UploadInput: Title kosong -> judul dari tag ID3 -> Fallback (mis. nama file asli).
type UploadInput struct {
	Title, Fallback string
	Duration        int
	File            io.Reader
}

func (s *Service) Upload(ctx context.Context, in UploadInput) (Track, error) {
	data, err := io.ReadAll(io.LimitReader(in.File, s.maxBytes+1))
	if err != nil {
		return Track{}, err
	}
	if int64(len(data)) > s.maxBytes {
		return Track{}, ErrTooLarge
	}
	if !IsMP3(data) {
		return Track{}, ErrInvalid
	}
	artist, album, tagTitle := readTags(data)
	title := firstNonEmpty(in.Title, tagTitle, in.Fallback)
	if title == "" {
		return Track{}, ErrNoTitle
	}
	duration := max(in.Duration, 0)

	name := Filename(title)
	path := filepath.Join(s.dir, name)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return Track{}, err
	}
	t := Track{Title: title, Artist: artist, Album: album, Filename: name, SizeBytes: int64(len(data)), DurationSeconds: duration}
	if err := s.repo.Create(ctx, &t); err != nil {
		os.Remove(path)
		return Track{}, err
	}
	return t, nil
}

func (s *Service) List(ctx context.Context, query string, page, perPage int) ([]Track, int, error) {
	if page < 1 {
		page = 1
	}
	return s.repo.List(ctx, query, perPage, (page-1)*perPage)
}

func (s *Service) Rename(ctx context.Context, id int64, title string) error {
	title = strings.TrimSpace(title)
	if title == "" {
		return ErrNoTitle
	}
	return s.repo.UpdateTitle(ctx, id, title)
}

func (s *Service) Delete(ctx context.Context, id int64) error {
	name, err := s.repo.Delete(ctx, id)
	if err != nil {
		return err
	}
	if err := os.Remove(filepath.Join(s.dir, name)); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// Open hanya melayani nama yang tercatat di database, sehingga tidak ada path traversal.
func (s *Service) Open(ctx context.Context, filename string) (Track, *os.File, error) {
	t, err := s.repo.ByFilename(ctx, filename)
	if err != nil {
		return Track{}, nil, err
	}
	f, err := os.Open(filepath.Join(s.dir, t.Filename))
	if os.IsNotExist(err) {
		return Track{}, nil, ErrNotFound
	}
	return t, f, err
}

// Filename membuat nama unik: slug judul (maks 40) + 6 karakter acak + ".mp3".
func Filename(title string) string {
	const alnum = "abcdefghijklmnopqrstuvwxyz0123456789"
	var b strings.Builder
	dash := true // hindari awalan "-"
	for _, r := range strings.ToLower(title) {
		if b.Len() >= 40 {
			break
		}
		if strings.ContainsRune(alnum, r) {
			b.WriteRune(r)
			dash = false
		} else if !dash {
			b.WriteByte('-')
			dash = true
		}
	}
	slug := strings.Trim(b.String(), "-")
	if slug == "" {
		slug = "track"
	}
	rnd := make([]byte, 6)
	rand.Read(rnd)
	for i := range rnd {
		rnd[i] = alnum[int(rnd[i])%len(alnum)]
	}
	return fmt.Sprintf("%s-%s.mp3", slug, rnd)
}

// IsMP3 memeriksa tag ID3 atau header frame MPEG audio (sync 11 bit, versi dan layer sah).
func IsMP3(b []byte) bool {
	if len(b) < 4 {
		return false
	}
	if string(b[:3]) == "ID3" {
		return true
	}
	return b[0] == 0xFF && b[1]&0xE0 == 0xE0 && b[1]>>3&3 != 1 && b[1]>>1&3 != 0
}

// readTags membaca tag ID3 bila ada; file tanpa tag menghasilkan string kosong.
func readTags(data []byte) (artist, album, title string) {
	m, err := tag.ReadFrom(bytes.NewReader(data))
	if err != nil {
		return
	}
	return strings.TrimSpace(m.Artist()), strings.TrimSpace(m.Album()), strings.TrimSpace(m.Title())
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v = strings.TrimSpace(v); v != "" {
			return v
		}
	}
	return ""
}
