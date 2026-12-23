package web

import (
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"

	"musik/internal/auth"
	"musik/internal/track"
)

const cookieName = "sid"

// admin membungkus handler yang butuh sesi: GET diarahkan ke /login, lainnya 401.
func (s *Server) admin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if c, err := r.Cookie(cookieName); err != nil || !s.auth.Valid(c.Value) {
			if r.Method == http.MethodGet {
				http.Redirect(w, r, "/login", http.StatusSeeOther)
			} else {
				http.Error(w, "belum login", http.StatusUnauthorized)
			}
			return
		}
		next(w, r)
	}
}

func (s *Server) loginPage(w http.ResponseWriter, r *http.Request) {
	s.tmpl.ExecuteTemplate(w, "login.html", nil)
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	tok, err := s.auth.Login(r.FormValue("username"), r.FormValue("password"), clientIP(r))
	if err != nil {
		code := http.StatusUnauthorized
		if errors.Is(err, auth.ErrRateLimited) {
			code = http.StatusTooManyRequests
		}
		w.WriteHeader(code)
		s.tmpl.ExecuteTemplate(w, "login.html", err.Error())
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: cookieName, Value: tok, Path: "/", MaxAge: int(auth.SessionTTL.Seconds()),
		HttpOnly: true, Secure: s.secure, SameSite: http.SameSiteLaxMode,
	})
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(cookieName); err == nil {
		s.auth.Logout(c.Value)
	}
	http.SetCookie(w, &http.Cookie{Name: cookieName, Path: "/", MaxAge: -1, HttpOnly: true, Secure: s.secure})
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

func (s *Server) index(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}
	list, total, err := s.tracks.List(r.Context(), q, page, perPage)
	if err != nil {
		serverError(w, err)
		return
	}
	s.tmpl.ExecuteTemplate(w, "index.html", map[string]any{
		"Tracks": list, "Query": q, "Page": page, "Total": total,
		"HasNext": page*perPage < total, "BaseURL": s.baseURL, "MaxMB": s.maxMB,
	})
}

func (s *Server) upload(w http.ResponseWriter, r *http.Request) {
	// Sisa 1 MB untuk overhead multipart; batas ukuran file sebenarnya dicek di service.
	r.Body = http.MaxBytesReader(w, r.Body, (s.maxMB+1)<<20)
	f, hdr, err := r.FormFile("file")
	if err != nil {
		http.Error(w, "file tidak terbaca atau terlalu besar", http.StatusRequestEntityTooLarge)
		return
	}
	defer f.Close()
	dur, _ := strconv.Atoi(r.FormValue("duration"))
	if !strings.HasSuffix(strings.ToLower(hdr.Filename), ".mp3") {
		http.Error(w, track.ErrInvalid.Error(), http.StatusUnsupportedMediaType)
		return
	}
	t, err := s.tracks.Upload(r.Context(), track.UploadInput{
		Title:    r.FormValue("title"),
		Fallback: strings.TrimSuffix(hdr.Filename, filepath.Ext(hdr.Filename)),
		Duration: dur,
		File:     f,
	})
	if err != nil {
		trackError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": t.ID, "filename": t.Filename})
}

func (s *Server) rename(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var body struct{ Title string }
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&body); err != nil {
		http.Error(w, "body tidak valid", http.StatusBadRequest)
		return
	}
	if err := s.tracks.Rename(r.Context(), id, body.Title); err != nil {
		trackError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) remove(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := s.tracks.Delete(r.Context(), id); err != nil {
		trackError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// serveMP3 publik; hanya melayani nama yang ada di database.
func (s *Server) serveMP3(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("file")
	if !strings.HasSuffix(name, ".mp3") {
		http.NotFound(w, r)
		return
	}
	t, f, err := s.tracks.Open(r.Context(), name)
	if err != nil {
		trackError(w, err)
		return
	}
	defer f.Close()
	h := w.Header()
	h.Set("Content-Type", "audio/mpeg")
	h.Set("Accept-Ranges", "bytes")
	h.Set("Cache-Control", "public, max-age=3600")
	http.ServeContent(w, r, name, t.CreatedAt, f)
}

func pathID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
	}
	return id, err == nil
}

func trackError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, track.ErrNotFound):
		http.Error(w, err.Error(), http.StatusNotFound)
	case errors.Is(err, track.ErrInvalid):
		http.Error(w, err.Error(), http.StatusUnsupportedMediaType)
	case errors.Is(err, track.ErrTooLarge):
		http.Error(w, err.Error(), http.StatusRequestEntityTooLarge)
	case errors.Is(err, track.ErrNoTitle):
		http.Error(w, err.Error(), http.StatusBadRequest)
	default:
		serverError(w, err)
	}
}

func serverError(w http.ResponseWriter, err error) {
	println("error:", err.Error())
	http.Error(w, "kesalahan server", http.StatusInternalServerError)
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

// clientIP memercayai CF-Connecting-IP karena app hanya listen di localhost di belakang tunnel.
func clientIP(r *http.Request) string {
	if ip := r.Header.Get("CF-Connecting-IP"); ip != "" {
		return ip
	}
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	return host
}
