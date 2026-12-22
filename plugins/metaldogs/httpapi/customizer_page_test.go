package httpapi_test

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/akarso/shopanda/pkg/storefrontsession"
	"github.com/akarso/shopanda/plugins/metaldogs/httpapi"
)

const wantCSP = "default-src 'self'; img-src 'self' data: https:; object-src 'none'; base-uri 'none'; frame-ancestors 'none'"

func TestCustomizerPage_Gate(t *testing.T) {
	t.Parallel()
	files := fstest.MapFS{
		"index.html": {Data: []byte("<!doctype html><p>page</p>")},
		"js/main.js": {Data: []byte("console.log(1)")},
	}
	token := strings.Repeat("t", 32)
	sum := sha256.Sum256([]byte(token))
	goodHash := hex.EncodeToString(sum[:])
	public := httpapi.CustomizerGate{Public: true}
	gated := httpapi.CustomizerGate{PreviewToken: token}
	cases := []struct {
		name       string
		gate       httpapi.CustomizerGate
		target     string
		cookie     string
		wantStatus int
		wantBody   string
		wantType   string
		wantCookie bool
		wantSecure bool
	}{
		{name: "public page", gate: public, target: "/customize", wantStatus: 200, wantBody: "<!doctype html><p>page</p>"},
		{name: "public page slash", gate: public, target: "/customize/", wantStatus: 200, wantBody: "<!doctype html><p>page</p>"},
		{name: "public asset", gate: public, target: "/customize/js/main.js", wantStatus: 200, wantType: "text/javascript"},
		{name: "gated no token", gate: gated, target: "/customize", wantStatus: 404},
		{name: "gated preview", gate: gated, target: "/customize?preview=" + token, wantStatus: 200, wantCookie: true},
		{name: "gated preview secure", gate: httpapi.CustomizerGate{PreviewToken: token, SecureCookie: true}, target: "/customize?preview=" + token, wantStatus: 200, wantCookie: true, wantSecure: true},
		{name: "gated asset with cookie", gate: gated, target: "/customize/js/main.js", cookie: goodHash, wantStatus: 200},
		{name: "gated wrong preview", gate: gated, target: "/customize?preview=wrong", wantStatus: 404},
		{name: "gated wrong cookie", gate: gated, target: "/customize", cookie: strings.Repeat("0", 64), wantStatus: 404},
		{name: "empty token never allows", gate: httpapi.CustomizerGate{}, target: "/customize?preview=" + strings.Repeat("x", 32), wantStatus: 404},
		{name: "empty token ignores empty-hash cookie", gate: httpapi.CustomizerGate{}, target: "/customize", cookie: emptyHash(), wantStatus: 404},
		{name: "no listing", gate: public, target: "/customize/js/", wantStatus: 404},
		{name: "dir without slash", gate: public, target: "/customize/js", wantStatus: 404},
		{name: "traversal", gate: public, target: "/customize/../go.mod", wantStatus: 404},
		{name: "encoded traversal", gate: public, target: "/customize/..%2fgo.mod", wantStatus: 404},
		{name: "missing", gate: public, target: "/customize/missing.css", wantStatus: 404},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			req := httptest.NewRequest(http.MethodGet, tc.target, nil)
			if tc.cookie != "" {
				req.AddCookie(&http.Cookie{Name: httpapi.CustomizerPreviewCookie, Value: tc.cookie})
			}
			rec := httptest.NewRecorder()
			httpapi.CustomizerPage(files, tc.gate).ServeHTTP(rec, req)
			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d (body %q)", rec.Code, tc.wantStatus, rec.Body.String())
			}
			if got := rec.Header().Get("Content-Security-Policy"); got != wantCSP {
				t.Fatalf("CSP = %q", got)
			}
			if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
				t.Fatalf("nosniff = %q", got)
			}
			if tc.wantStatus == 404 {
				if strings.TrimSpace(rec.Body.String()) != `{"error":"not_found"}` {
					t.Fatalf("404 body = %q", rec.Body.String())
				}
				if strings.Contains(rec.Body.String(), token) || rec.Header().Get("Set-Cookie") != "" {
					t.Fatal("404 must not leak the token or set a cookie")
				}
			}
			if tc.wantBody != "" && rec.Body.String() != tc.wantBody {
				t.Fatalf("body = %q", rec.Body.String())
			}
			if tc.wantType != "" && !strings.HasPrefix(rec.Header().Get("Content-Type"), tc.wantType) {
				t.Fatalf("Content-Type = %q", rec.Header().Get("Content-Type"))
			}
			set := rec.Header().Get("Set-Cookie")
			if !tc.wantCookie {
				if set != "" {
					t.Fatalf("unexpected Set-Cookie %q", set)
				}
				return
			}
			for _, part := range []string{httpapi.CustomizerPreviewCookie + "=" + goodHash, "Path=/customize", "HttpOnly", "SameSite=Lax"} {
				if !strings.Contains(set, part) {
					t.Fatalf("Set-Cookie %q missing %q", set, part)
				}
			}
			if strings.Contains(set, token) {
				t.Fatal("cookie must carry the hash, not the token")
			}
			if strings.Contains(set, "Secure") != tc.wantSecure {
				t.Fatalf("Set-Cookie %q, want Secure=%v", set, tc.wantSecure)
			}
		})
	}
}

func emptyHash() string {
	sum := sha256.Sum256(nil)
	return hex.EncodeToString(sum[:])
}

// The platform's proxy-aware secure bit (SecurityHeadersMiddleware) decides Secure per request.
func TestCustomizerPage_SecureFromRequest(t *testing.T) {
	t.Parallel()
	files := fstest.MapFS{"index.html": {Data: []byte("x")}}
	token := strings.Repeat("t", 32)
	page := httpapi.CustomizerPage(files, httpapi.CustomizerGate{PreviewToken: token})
	for _, secure := range []bool{true, false} {
		req := httptest.NewRequest(http.MethodGet, "/customize?preview="+token, nil)
		req = req.WithContext(storefrontsession.WithCookieSecure(req.Context(), secure))
		rec := httptest.NewRecorder()
		page.ServeHTTP(rec, req)
		set := rec.Header().Get("Set-Cookie")
		if rec.Code != 200 || strings.Contains(set, "Secure") != secure {
			t.Fatalf("secure=%v: status %d, Set-Cookie %q", secure, rec.Code, set)
		}
	}
}
