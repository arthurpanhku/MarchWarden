package workbench

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/arthurpanhku/Warden/internal/desktopclient"
	"github.com/arthurpanhku/Warden/internal/mobilelink"
)

// configImportRequest sends a JSON request with an optional trusted-view
// proof, so a handler's trust check can be exercised from both sides.
func configImportRequest(s *Server, method, path, body string, trusted bool) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, s.origin+path, strings.NewReader(body))
	r.Header.Set("Origin", s.origin)
	r.Header.Set("Content-Type", "application/json")
	r.AddCookie(&http.Cookie{Name: s.cookieName(), Value: s.session})
	if trusted {
		r.AddCookie(&http.Cookie{Name: s.cookieName() + "-desktop", Value: desktopclient.TrustedViewProof(s.token)})
	}
	w := httptest.NewRecorder()
	s.handler().ServeHTTP(w, r)
	return w
}

// desktopRequestForTest sends a JSON request as the trusted local MarchWarden window.
func desktopRequestForTest(s *Server, method, path string, body []byte) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, s.origin+path, bytes.NewReader(body))
	r.Header.Set("Origin", s.origin)
	r.Header.Set("Content-Type", "application/json")
	r.AddCookie(&http.Cookie{Name: s.cookieName(), Value: s.session})
	r.AddCookie(&http.Cookie{Name: s.cookieName() + "-desktop", Value: desktopclient.TrustedViewProof(s.token)})
	w := httptest.NewRecorder()
	s.handler().ServeHTTP(w, r)
	return w
}

// phoneRequestForTest sends a JSON request carrying a paired phone's room proof.
func phoneRequestForTest(t *testing.T, s *Server, method, path, body, proof string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(method, s.origin+path, strings.NewReader(body))
	r.Header.Set("Origin", s.origin)
	r.Header.Set("Content-Type", "application/json")
	r.AddCookie(&http.Cookie{Name: s.cookieName(), Value: s.session})
	if proof != "" {
		r.Header.Set(mobilelink.PhoneRoomHeader, proof)
	}
	w := httptest.NewRecorder()
	s.handler().ServeHTTP(w, r)
	return w
}
