package router

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
)

type originalURIContextKey struct{}

// OriginalRequestURIContextKey carries the public request URI (including the
// base path) from NewPathPrefixHandler into handlers such as the NoRoute
// redirect that need the URL as the browser sent it.
var OriginalRequestURIContextKey originalURIContextKey

// OriginalRequestURI returns the public request URI (including the base path)
// that NewPathPrefixHandler received, falling back to the current request URI
// when the request did not pass through the prefix handler.
func OriginalRequestURI(r *http.Request) string {
	if v, ok := r.Context().Value(OriginalRequestURIContextKey).(string); ok && v != "" {
		return v
	}
	return r.RequestURI
}

// NormalizeBasePath converts an environment-provided path prefix into a
// canonical form such as "/new-api". An empty result disables prefix handling.
func NormalizeBasePath(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "/" {
		return ""
	}
	raw = strings.TrimRight(raw, "/")
	if !strings.HasPrefix(raw, "/") {
		raw = "/" + raw
	}
	if raw == "/" {
		return ""
	}
	return raw
}

// NewPathPrefixHandler strips prefix from the incoming request before it is
// handled by the gin engine. Stripping here (instead of a gin middleware)
// matters because gin selects its route from the original request path.
func NewPathPrefixHandler(next http.Handler, rawPrefix string) http.Handler {
	prefix := NormalizeBasePath(rawPrefix)
	if prefix == "" {
		return next
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		originalURI := r.RequestURI
		strip := func(raw string) (string, bool) {
			if raw == prefix {
				return "/", true
			}
			if strings.HasPrefix(raw, prefix+"/") {
				return strings.TrimPrefix(raw, prefix), true
			}
			return raw, false
		}

		if path, ok := strip(r.URL.Path); ok {
			r.URL.Path = path
			if r.URL.RawPath != "" {
				if rawPath, rawOK := strip(r.URL.RawPath); rawOK {
					r.URL.RawPath = rawPath
				} else {
					r.URL.RawPath = ""
				}
			}
			r.RequestURI = r.URL.RequestURI()
		}

		r = r.WithContext(
			context.WithValue(r.Context(), OriginalRequestURIContextKey, originalURI),
		)
		next.ServeHTTP(&prefixResponseWriter{
			ResponseWriter: w,
			prefix:         prefix,
			requestHost:    r.Host,
		}, r)
	})
}

// prefixResponseWriter rewrites redirect Location headers emitted by the
// stripped application so the browser stays under the public path prefix.
type prefixResponseWriter struct {
	http.ResponseWriter
	prefix      string
	requestHost string
	wroteHeader bool
}

func (w *prefixResponseWriter) WriteHeader(statusCode int) {
	if !w.wroteHeader {
		if statusCode >= 300 && statusCode < 400 {
			if location, ok := w.rewriteLocation(w.Header().Get("Location")); ok {
				w.Header().Set("Location", location)
			}
			w.Header().Set("Cache-Control", "no-store")
		}
		w.rewriteSetCookies()
	}
	w.wroteHeader = true
	w.ResponseWriter.WriteHeader(statusCode)
}

func (w *prefixResponseWriter) Write(body []byte) (int, error) {
	if !w.wroteHeader {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(body)
}

func (w *prefixResponseWriter) Flush() {
	if flusher, ok := w.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}

func (w *prefixResponseWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	hijacker, ok := w.ResponseWriter.(http.Hijacker)
	if !ok {
		return nil, nil, fmt.Errorf("prefixResponseWriter: hijacking not supported")
	}
	return hijacker.Hijack()
}

func (w *prefixResponseWriter) rewriteLocation(location string) (string, bool) {
	if location == "" {
		return location, false
	}

	absolute, err := url.Parse(location)
	if err == nil && absolute.IsAbs() {
		if w.requestHost != "" && !strings.EqualFold(absolute.Host, w.requestHost) {
			// External redirect targets (upstream media URLs, OAuth endpoints,
			// a separately hosted frontend) must not receive the app prefix.
			return location, false
		}
		if absolute.Path == "" ||
			absolute.Path == w.prefix ||
			strings.HasPrefix(absolute.Path, w.prefix+"/") {
			return location, false
		}
		absolute.Path = w.prefix + absolute.Path
		return absolute.String(), true
	}

	if strings.HasPrefix(location, "/") &&
		location != w.prefix &&
		!strings.HasPrefix(location, w.prefix+"/") {
		return w.prefix + location, true
	}
	return location, false
}

func (w *prefixResponseWriter) rewriteSetCookies() {
	values := w.Header().Values("Set-Cookie")
	if len(values) == 0 {
		return
	}
	w.Header().Del("Set-Cookie")
	for _, raw := range values {
		cookie, err := http.ParseSetCookie(raw)
		if err != nil {
			w.Header().Add("Set-Cookie", raw)
			continue
		}
		cookie.Path = w.prefixedCookiePath(cookie.Path)
		w.Header().Add("Set-Cookie", cookie.String())
	}
}

func (w *prefixResponseWriter) prefixedCookiePath(path string) string {
	if path == "" || path == "/" || path == w.prefix ||
		strings.HasPrefix(path, w.prefix+"/") {
		return path
	}
	if strings.HasPrefix(path, "/") {
		return w.prefix + path
	}
	return path
}
