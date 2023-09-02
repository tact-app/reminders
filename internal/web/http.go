package web

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"go.octolab.org/tact/reminders/internal/assistant"

	"go.octolab.org/tact/reminders/internal/core"
)

//go:embed static
var assets embed.FS

func Handler(store *core.Store) http.Handler {
	mux := http.NewServeMux()
	agentRoutes(mux, assistant.New(store))
	mux.HandleFunc("GET /api/reminders", func(w http.ResponseWriter, r *http.Request) {
		l, err := store.List(r.URL.Query().Get("view"))
		respond(w, l, 200, err)
	})
	mux.HandleFunc("GET /api/notifications", func(w http.ResponseWriter, r *http.Request) {
		l, err := store.List("notifications")
		respond(w, l, 200, err)
	})
	mux.HandleFunc("GET /api/reminders/{id}", func(w http.ResponseWriter, r *http.Request) {
		item, err := store.Get(r.PathValue("id"))
		respond(w, item, 200, err)
	})
	mux.HandleFunc("POST /api/reminders", func(w http.ResponseWriter, r *http.Request) {
		p, ok := readPatch(w, r)
		if !ok {
			return
		}
		item, err := store.Create(p)
		if err == nil {
			w.Header().Set("Location", "/api/reminders/"+item.ID)
		}
		respond(w, item, 201, err)
	})
	mux.HandleFunc("PATCH /api/reminders/{id}", func(w http.ResponseWriter, r *http.Request) {
		p, ok := readPatch(w, r)
		if !ok {
			return
		}
		item, err := store.Update(r.PathValue("id"), revision(r), p)
		respond(w, item, 200, err)
	})
	mux.HandleFunc("DELETE /api/reminders/{id}", func(w http.ResponseWriter, r *http.Request) {
		respond(w, nil, 204, store.Delete(r.PathValue("id"), revision(r)))
	})
	mux.HandleFunc("GET /api/", func(w http.ResponseWriter, _ *http.Request) { writeError(w, 404, "unknown API endpoint") })
	sub, _ := fs.Sub(assets, "static")
	mux.Handle("GET /", http.FileServerFS(sub))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; object-src 'none'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
		host, port, err := net.SplitHostPort(r.Host)
		if err != nil || !localHost(host) {
			writeError(w, 403, "use the local reminders address")
			return
		}
		if a, ok := r.Context().Value(http.LocalAddrContextKey).(net.Addr); ok {
			_, listening, err := net.SplitHostPort(a.String())
			if err != nil || listening != port {
				writeError(w, 403, "unexpected service port")
				return
			}
		}
		if origin := r.Header.Get("Origin"); origin != "" && origin != "http://"+r.Host {
			writeError(w, 403, "unexpected origin")
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/") && r.Header.Get("Sec-Fetch-Site") == "cross-site" {
			writeError(w, 403, "use the local hub")
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func agentRoutes(mux *http.ServeMux, agent *assistant.Service) {
	mux.HandleFunc("GET /api/agent/providers", func(w http.ResponseWriter, r *http.Request) {
		respond(w, map[string]any{"providers": agent.Providers()}, http.StatusOK, nil)
	})
	mux.HandleFunc("GET /api/agent/screens/{tab}", func(w http.ResponseWriter, r *http.Request) {
		screen, err := agent.Screen(r.PathValue("tab"))
		respond(w, screen, http.StatusOK, err)
	})
	mux.HandleFunc("PUT /api/agent/screens/{tab}", func(w http.ResponseWriter, r *http.Request) {
		screen, ok := readJSON[assistant.Screen](w, r, 32<<10)
		if !ok {
			return
		}
		out, err := agent.SetScreen(r.PathValue("tab"), screen)
		respond(w, out, http.StatusOK, err)
	})
	mux.HandleFunc("POST /api/agent/screens/{tab}/ask", func(w http.ResponseWriter, r *http.Request) {
		q, ok := readJSON[assistant.Question](w, r, 64<<10)
		if !ok {
			return
		}
		// Keep the ordinary short server deadline for assets and CRUD.
		_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(assistant.TurnTimeout + 5*time.Second))
		reply, err := agent.Ask(r.Context(), r.PathValue("tab"), q)
		respond(w, reply, http.StatusOK, err)
	})
	mux.HandleFunc("POST /api/agent/screens/{tab}/decisions", func(w http.ResponseWriter, r *http.Request) {
		d, ok := readJSON[assistant.Decision](w, r, 4096)
		if !ok {
			return
		}
		result, err := agent.Decide(r.PathValue("tab"), d)
		respond(w, result, http.StatusOK, err)
	})
}

func localHost(host string) bool {
	switch strings.ToLower(host) {
	case "reminders.localhost", "localhost":
		return true
	default:
		ip := net.ParseIP(host)
		return ip != nil && ip.IsLoopback()
	}
}

func revision(r *http.Request) string {
	v := r.Header.Get("If-Match")
	if unquoted, err := strconv.Unquote(v); err == nil {
		return unquoted
	}
	return v
}

func readPatch(w http.ResponseWriter, r *http.Request) (core.Patch, bool) {
	return readJSON[core.Patch](w, r, 2<<20)
}

func readJSON[T any](w http.ResponseWriter, r *http.Request, limit int64) (T, bool) {
	var zero T
	var p *T
	mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if mt != "application/json" {
		writeError(w, 415, "use Content-Type: application/json")
		return zero, false
	}
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&p); err != nil {
		writeError(w, 400, fmt.Sprintf("invalid JSON: %v", err))
		return zero, false
	}
	if p == nil || dec.Decode(new(any)) != io.EOF {
		writeError(w, 400, "expected one JSON object")
		return zero, false
	}
	return *p, true
}

func respond(w http.ResponseWriter, value any, status int, err error) {
	if err != nil {
		switch {
		case errors.Is(err, assistant.ErrBusy):
			status = http.StatusTooManyRequests
		case errors.Is(err, assistant.ErrUnavailable):
			status = http.StatusServiceUnavailable
		case errors.Is(err, assistant.ErrProvider):
			status = http.StatusBadGateway
		case errors.Is(err, context.DeadlineExceeded):
			status = http.StatusGatewayTimeout
		case errors.Is(err, context.Canceled):
			status = http.StatusRequestTimeout
		case errors.Is(err, core.ErrInvalid):
			status = 400
		case errors.Is(err, core.ErrMissing):
			status = 404
		case errors.Is(err, core.ErrConflict):
			status = 409
		case errors.Is(err, core.ErrRevision):
			status = 428
		default:
			status = 500
		}
		writeError(w, status, err.Error())
		return
	}
	if item, ok := value.(core.Item); ok {
		w.Header().Set("ETag", strconv.Quote(item.Revision))
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if status != 204 {
		_ = json.NewEncoder(w).Encode(value)
	}
}

func writeError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
}
