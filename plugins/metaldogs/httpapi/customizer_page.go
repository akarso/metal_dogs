package httpapi

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"io/fs"
	"net/http"
	"strings"

	"github.com/akarso/shopanda/pkg/storefrontsession"
)

// CustomizerPreviewCookie holds the SHA-256 hex of the preview token, never the token itself.
const CustomizerPreviewCookie = "md_customizer_preview"

const (
	customizerPrefix = "/customize"
	customizerCSP    = "default-src 'self'; img-src 'self' data: https:; object-src 'none'; base-uri 'none'; frame-ancestors 'none'"
)

// CustomizerGate decides who may load the customizer page (ADR-0002).
// Public opens it to everyone; otherwise a matching ?preview= token or preview cookie is needed.
// An empty PreviewToken never grants access. The preview cookie is Secure when the
// platform marks the request https (proxy-aware, storefrontsession.CookieSecure) or
// SecureCookie forces it.
type CustomizerGate struct {
	Public       bool
	PreviewToken string
	SecureCookie bool
}

// CustomizerPage serves the embedded page files under /customize behind the gate.
// Every response, 404 included, carries the CSP and nosniff headers.
func CustomizerPage(files fs.FS, gate CustomizerGate) http.Handler {
	var tokenHash string
	if gate.PreviewToken != "" {
		sum := sha256.Sum256([]byte(gate.PreviewToken))
		tokenHash = hex.EncodeToString(sum[:])
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", customizerCSP)
		h.Set("X-Content-Type-Options", "nosniff")
		if !gate.allow(w, r, tokenHash) {
			customizerNotFound(w)
			return
		}
		name, ok := customizerFileName(files, r.URL.Path)
		if !ok {
			customizerNotFound(w)
			return
		}
		http.ServeFileFS(w, r, files, name)
	})
}

func (g CustomizerGate) allow(w http.ResponseWriter, r *http.Request, tokenHash string) bool {
	if g.Public {
		return true
	}
	if tokenHash == "" {
		return false
	}
	if preview := r.URL.Query().Get("preview"); preview != "" {
		if subtle.ConstantTimeCompare([]byte(preview), []byte(g.PreviewToken)) != 1 {
			return false
		}
		http.SetCookie(w, &http.Cookie{
			Name:     CustomizerPreviewCookie,
			Value:    tokenHash,
			Path:     customizerPrefix,
			HttpOnly: true,
			Secure:   g.SecureCookie || storefrontsession.CookieSecure(r.Context(), r),
			SameSite: http.SameSiteLaxMode,
		})
		return true
	}
	c, err := r.Cookie(CustomizerPreviewCookie)
	if err != nil {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(c.Value), []byte(tokenHash)) == 1
}

// customizerFileName maps a request path to a file in files; directories and invalid paths are refused.
func customizerFileName(files fs.FS, urlPath string) (string, bool) {
	rest, ok := strings.CutPrefix(urlPath, customizerPrefix)
	if !ok {
		return "", false
	}
	if rest == "" || rest == "/" {
		return "index.html", true
	}
	name, ok := strings.CutPrefix(rest, "/")
	if !ok || !fs.ValidPath(name) {
		return "", false
	}
	info, err := fs.Stat(files, name)
	if err != nil || info.IsDir() {
		return "", false
	}
	return name, true
}

func customizerNotFound(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
	writeJSONError(w, http.StatusNotFound, "not_found")
}
