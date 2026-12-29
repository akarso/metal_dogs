package httpapi

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"io/fs"
	"net/http"
	"net/url"
	"strings"

	"github.com/akarso/shopanda/pkg/storefrontsession"
)

// CustomizerPreviewCookie holds the SHA-256 hex of the preview token, never the token itself.
const CustomizerPreviewCookie = "md_customizer_preview"

const customizerPrefix = "/customize"

// CustomizerCSP is the page's Content-Security-Policy. Images come from the page itself, data:
// URLs and https://<host> for each host the storage signs preview links for (S4); hosts must
// already be validated host names.
func CustomizerCSP(imageHosts []string) string {
	img := "img-src 'self' data:"
	for _, h := range imageHosts {
		img += " https://" + h
	}
	return "default-src 'self'; " + img + "; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'"
}

// CustomizerGate decides who may load the customizer page (ADR-0002).
// Public opens it to everyone; otherwise a matching ?preview= token or preview cookie is needed.
// An empty PreviewToken never grants access.
type CustomizerGate struct {
	Public       bool
	PreviewToken string
	// ImageHosts go into the CSP img-src (see CustomizerCSP).
	ImageHosts []string
}

// CustomizerPage serves the embedded page files under /customize behind the gate.
// Every response, 404 included, carries the CSP and nosniff headers.
// A valid ?preview= sets the cookie and answers 303 to the same URL without the token
// (in public mode any preview parameter is just stripped, without a cookie),
// so it does not stay in the address bar, history or proxy logs of later requests.
// The preview cookie is Secure when the platform marks the request https (proxy-aware).
func CustomizerPage(files fs.FS, gate CustomizerGate) http.Handler {
	var tokenHash string
	if gate.PreviewToken != "" {
		tokenHash = hashHex(gate.PreviewToken)
	}
	csp := CustomizerCSP(gate.ImageHosts)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", csp)
		h.Set("X-Content-Type-Options", "nosniff")
		if r.URL.Path != customizerPrefix && !strings.HasPrefix(r.URL.Path, customizerPrefix+"/") {
			customizerNotFound(w)
			return
		}
		if gate.Public {
			// Open page: no cookie needed, but never leave a token in the address bar.
			if r.URL.Query().Has("preview") {
				http.Redirect(w, r, withoutPreview(r.URL), http.StatusSeeOther)
				return
			}
		} else {
			switch previewDecision(r, tokenHash) {
			case previewLink:
				http.SetCookie(w, &http.Cookie{
					Name:     CustomizerPreviewCookie,
					Value:    tokenHash,
					Path:     customizerPrefix,
					HttpOnly: true,
					Secure:   storefrontsession.CookieSecure(r.Context(), r),
					SameSite: http.SameSiteLaxMode,
				})
				http.Redirect(w, r, withoutPreview(r.URL), http.StatusSeeOther)
				return
			case previewCookie:
				// Valid cookie: fall through to serving the file.
			case previewDenied:
				customizerNotFound(w)
				return
			}
		}
		name, ok := customizerFileName(files, r.URL.Path)
		if !ok {
			customizerNotFound(w)
			return
		}
		http.ServeFileFS(w, r, files, name)
	})
}

type preview int

const (
	previewDenied preview = iota
	previewCookie
	previewLink
)

// previewDecision compares SHA-256 hex digests in constant time, so the token's length does not leak.
// A wrong ?preview= still falls back to a valid cookie (a tester holding an old link).
func previewDecision(r *http.Request, tokenHash string) preview {
	if tokenHash == "" {
		return previewDenied
	}
	if v := r.URL.Query().Get("preview"); v != "" && sameHash(hashHex(v), tokenHash) {
		return previewLink
	}
	if c, err := r.Cookie(CustomizerPreviewCookie); err == nil && sameHash(c.Value, tokenHash) {
		return previewCookie
	}
	return previewDenied
}

func hashHex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func sameHash(a, b string) bool {
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

// withoutPreview is the request URL minus every preview parameter. The query is re-encoded
// (sorted keys; malformed pairs are dropped). The handler has already
// checked that the path starts with /customize, so the redirect stays on this site.
func withoutPreview(u *url.URL) string {
	q := u.Query()
	q.Del("preview")
	out := url.URL{Path: u.Path, RawPath: u.RawPath, RawQuery: q.Encode()}
	return out.String()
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
