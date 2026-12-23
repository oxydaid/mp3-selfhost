// Package web: handler HTTP, template, dan aset statis.
package web

import (
	"embed"
	"fmt"
	"html/template"
	"io/fs"
	"net/http"

	"musik/internal/auth"
	"musik/internal/track"
)

//go:embed templates/*.html
var templateFS embed.FS

//go:embed static
var staticFS embed.FS

const perPage = 20

type Server struct {
	tracks  *track.Service
	auth    *auth.Auth
	baseURL string
	secure  bool
	maxMB   int64
	tmpl    *template.Template
}

func New(tracks *track.Service, a *auth.Auth, baseURL string, maxMB int64) *Server {
	return &Server{
		tracks: tracks, auth: a, baseURL: baseURL, maxMB: maxMB,
		secure: len(baseURL) >= 8 && baseURL[:8] == "https://",
		tmpl:   template.Must(template.New("").Funcs(funcs).ParseFS(templateFS, "templates/*.html")),
	}
}

// Handler merangkai route; CSRF ditangani CrossOriginProtection.
func (s *Server) Handler() http.Handler {
	static, _ := fs.Sub(staticFS, "static")
	mux := http.NewServeMux()
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServerFS(static)))
	mux.HandleFunc("GET /m/{file}", s.serveMP3)
	mux.HandleFunc("GET /login", s.loginPage)
	mux.HandleFunc("POST /login", s.login)
	mux.HandleFunc("POST /logout", s.logout)
	mux.HandleFunc("GET /{$}", s.admin(s.index))
	mux.HandleFunc("POST /tracks", s.admin(s.upload))
	mux.HandleFunc("PATCH /tracks/{id}", s.admin(s.rename))
	mux.HandleFunc("DELETE /tracks/{id}", s.admin(s.remove))
	return http.NewCrossOriginProtection().Handler(mux)
}

var funcs = template.FuncMap{
	"duration": func(sec int) string {
		if sec <= 0 {
			return "-"
		}
		return fmt.Sprintf("%d:%02d", sec/60, sec%60)
	},
	"size": func(b int64) string { return fmt.Sprintf("%.1f MB", float64(b)/(1<<20)) },
	"add":  func(a, b int) int { return a + b },
}
