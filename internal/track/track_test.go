package track_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"musik/internal/store"
	"musik/internal/track"
)

func newService(t *testing.T) (*track.Service, string) {
	t.Helper()
	dir := t.TempDir()
	db, err := store.Open(filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return track.NewService(db, dir, 1<<20), dir
}

func TestUploadRejectsNonMP3(t *testing.T) {
	svc, _ := newService(t)
	_, err := svc.Upload(context.Background(), track.UploadInput{Title: "x", File: strings.NewReader("<html>bukan mp3</html>")})
	if !errors.Is(err, track.ErrInvalid) {
		t.Fatalf("want ErrInvalid, got %v", err)
	}
}

func TestUploadRejectsTooLarge(t *testing.T) {
	svc, _ := newService(t)
	big := append([]byte("ID3"), make([]byte, 2<<20)...)
	if _, err := svc.Upload(context.Background(), track.UploadInput{Title: "x", File: bytes.NewReader(big)}); !errors.Is(err, track.ErrTooLarge) {
		t.Fatalf("want ErrTooLarge, got %v", err)
	}
}

func TestDeleteRemovesFileAndRow(t *testing.T) {
	svc, dir := newService(t)
	ctx := context.Background()
	tr, err := svc.Upload(ctx, track.UploadInput{Title: "Lagu Uji!", Duration: 10, File: strings.NewReader("ID3\x04rest")})
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`^lagu-uji-[a-z0-9]{6}\.mp3$`).MatchString(tr.Filename) {
		t.Fatalf("nama file tak sesuai aturan: %s", tr.Filename)
	}
	if err := svc.Delete(ctx, tr.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, tr.Filename)); !os.IsNotExist(err) {
		t.Fatal("file masih ada di disk")
	}
	if _, _, err := svc.Open(ctx, tr.Filename); !errors.Is(err, track.ErrNotFound) {
		t.Fatalf("baris masih ada: %v", err)
	}
}

func TestIsMP3(t *testing.T) {
	for in, want := range map[string]bool{
		"ID3\x03": true, "\xff\xfb\x90\x00": true, "\xff\xe1\x90\x00": false, "RIFF": false, "": false,
	} {
		if got := track.IsMP3([]byte(in)); got != want {
			t.Errorf("IsMP3(%q)=%v want %v", in, got, want)
		}
	}
}

// id3v23 membuat tag ID3v2.3 minimal dengan frame teks (encoding ISO-8859-1).
func id3v23(frames map[string]string) []byte {
	var body []byte
	for id, text := range frames {
		n := len(text) + 1
		body = append(body, id...)
		body = append(body, byte(n>>24), byte(n>>16), byte(n>>8), byte(n), 0, 0, 0)
		body = append(body, text...)
	}
	n := len(body)
	hdr := []byte{'I', 'D', '3', 3, 0, 0, byte(n >> 21 & 0x7f), byte(n >> 14 & 0x7f), byte(n >> 7 & 0x7f), byte(n & 0x7f)}
	return append(append(hdr, body...), make([]byte, 100)...)
}

func TestUploadReadsID3Tags(t *testing.T) {
	svc, _ := newService(t)
	ctx := context.Background()
	file := id3v23(map[string]string{"TIT2": "Judul Tag", "TPE1": "Si Artis", "TALB": "Album Satu"})

	tr, err := svc.Upload(ctx, track.UploadInput{Fallback: "nama-file", File: bytes.NewReader(file)})
	if err != nil {
		t.Fatal(err)
	}
	if tr.Title != "Judul Tag" || tr.Artist != "Si Artis" || tr.Album != "Album Satu" {
		t.Fatalf("metadata salah: %+v", tr)
	}
	// Pencarian ikut mencari artis dan album.
	for _, q := range []string{"artis", "satu"} {
		if _, n, _ := svc.List(ctx, q, 1, 20); n != 1 {
			t.Errorf("cari %q: %d hasil", q, n)
		}
	}
	// Tanpa tag: pakai fallback.
	tr, err = svc.Upload(ctx, track.UploadInput{Fallback: "nama-file", File: strings.NewReader("ID3\x04rest")})
	if err != nil || tr.Title != "nama-file" || tr.Artist != "" {
		t.Fatalf("fallback salah: %+v %v", tr, err)
	}
}
