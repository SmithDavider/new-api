package router

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func TestNormalizeBasePath(t *testing.T) {
	tests := map[string]string{
		"":              "",
		"/":             "",
		"new-api":       "/new-api",
		"/new-api":      "/new-api",
		"/new-api/":     "/new-api",
		" /new-api/// ": "/new-api",
	}
	for input, want := range tests {
		t.Run(input, func(t *testing.T) {
			if got := NormalizeBasePath(input); got != want {
				t.Fatalf("NormalizeBasePath(%q) = %q, want %q", input, got, want)
			}
		})
	}
}

func TestNewPathPrefixHandler(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, r.URL.Path)
		if r.URL.RawQuery != "" {
			fmt.Fprintf(w, "?%s", r.URL.RawQuery)
		}
	})

	handler := NewPathPrefixHandler(next, "/new-api")

	tests := []struct {
		requestPath string
		want        string
	}{
		{"/new-api", "/"},
		{"/new-api/", "/"},
		{"/new-api/api/status", "/api/status"},
		{"/new-api/v1/chat/completions?x=1", "/v1/chat/completions?x=1"},
		{"/api/status", "/api/status"},
		{"/newapi", "/newapi"},
	}

	for _, tt := range tests {
		t.Run(tt.requestPath, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tt.requestPath, nil)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if got := rec.Body.String(); got != tt.want {
				t.Fatalf("path %q = %q, want %q", tt.requestPath, got, tt.want)
			}
		})
	}
}

func TestNewPathPrefixHandlerRewritesRedirectLocation(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, r.URL.Query().Get("loc"), http.StatusMovedPermanently)
	})
	handler := NewPathPrefixHandler(next, "/new-api")

	tests := []struct {
		name     string
		location string
		want     string
	}{
		{
			name:     "relative redirect gets prefixed",
			location: "/api/channel/",
			want:     "/new-api/api/channel/",
		},
		{
			name:     "already prefixed redirect is kept",
			location: "/new-api/api/channel/",
			want:     "/new-api/api/channel/",
		},
		{
			name:     "absolute redirect path gets prefixed",
			location: "https://example.com/api/channel/",
			want:     "https://example.com/new-api/api/channel/",
		},
		{
			name:     "absolute redirect to external host stays untouched",
			location: "https://cdn.example.net/audio.mp3",
			want:     "https://cdn.example.net/audio.mp3",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(
				http.MethodGet,
				"/new-api/api/channel?loc="+url.QueryEscape(tt.location),
				nil,
			)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if got := rec.Header().Get("Location"); got != tt.want {
				t.Fatalf("Location = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestNewPathPrefixHandlerRewritesSetCookiePath(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{
			Name:     "new_api_refresh",
			Value:    "abcdef",
			Path:     "/api/user/auth",
			HttpOnly: true,
			SameSite: http.SameSiteStrictMode,
		})
		w.WriteHeader(http.StatusOK)
	})

	handler := NewPathPrefixHandler(next, "/new-api")
	req := httptest.NewRequest(http.MethodGet, "/new-api/api/user/auth/refresh", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	cookies := rec.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("got %d cookies, want 1", len(cookies))
	}
	if got := cookies[0].Path; got != "/new-api/api/user/auth" {
		t.Fatalf("cookie Path = %q, want %q", got, "/new-api/api/user/auth")
	}
}

func TestNewPathPrefixHandlerPreservesOriginalURIForRedirect(t *testing.T) {
	// Simulates the FRONTEND_BASE_URL NoRoute behavior: handlers need the
	// public request URI (including the base path) so the redirect target
	// stays intact instead of being prefixed by the Location rewriter twice.
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		target := fmt.Sprintf("https://frontend.example.com%s", OriginalRequestURI(r))
		http.Redirect(w, r, target, http.StatusMovedPermanently)
	})
	handler := NewPathPrefixHandler(next, "/new-api")

	tests := []struct {
		name string
		path string
		want string
	}{
		{
			name: "prefixed request preserved exactly once",
			path: "/new-api/some/page?q=1",
			want: "https://frontend.example.com/new-api/some/page?q=1",
		},
		{
			name: "externally hosted frontend stays untouched",
			path: "/some/page?q=1",
			want: "https://frontend.example.com/some/page?q=1",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tt.path, nil)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if got := rec.Header().Get("Location"); got != tt.want {
				t.Fatalf("Location = %q, want %q", got, tt.want)
			}
		})
	}
}
