package app

import (
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestMobileSessionRequiresPrivateCredential(t *testing.T) {
	const token = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	handler := mobileSession(token, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }))
	for _, tt := range []struct {
		name, host, origin, bearer, cookie string
		want                               int
	}{
		{"unrelated app", "127.0.0.1:12345", "", "", "", 403},
		{"bad credential", "127.0.0.1:12345", "", "wrong", "", 403},
		{"initial WebView", "127.0.0.1:12345", "", token, "", 204},
		{"authenticated asset", "127.0.0.1:12345", "", "", token, 204},
		{"cross origin", "127.0.0.1:12345", "https://example.com", token, token, 403},
		{"host rebinding", "example.com", "", token, token, 403},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest("GET", "http://"+tt.host+"/", nil)
			if tt.origin != "" {
				r.Header.Set("Origin", tt.origin)
			}
			if tt.bearer != "" {
				r.Header.Set("Authorization", "Bearer "+tt.bearer)
			}
			if tt.cookie != "" {
				r.AddCookie(&http.Cookie{Name: "keytop_session", Value: tt.cookie})
			}
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, r)
			if w.Code != tt.want {
				t.Fatalf("status %d, want %d", w.Code, tt.want)
			}
			if tt.name == "initial WebView" {
				cookies := w.Result().Cookies()
				if len(cookies) != 1 || !cookies[0].HttpOnly || cookies[0].SameSite != http.SameSiteStrictMode {
					t.Fatal("session cookie is not isolated")
				}
				if w.Header().Get("Content-Security-Policy") == "" {
					t.Fatal("missing WebView content policy")
				}
			}
		})
	}
}

func TestMobileServiceUsesEphemeralPort(t *testing.T) {
	service := newService(t.TempDir(), log.New(io.Discard, "", 0))
	service.mobileToken = "private-mobile-session"
	if err := service.Start(0); err != nil {
		t.Fatal(err)
	}
	defer service.Close()
	res, err := http.Get(service.snapshot().URL + "api/settings")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 403 {
		t.Fatalf("unauthenticated service status %d", res.StatusCode)
	}
	r, _ := http.NewRequest("GET", service.snapshot().URL+"api/settings", nil)
	r.Header.Set("Authorization", "Bearer "+service.mobileToken)
	res, err = http.DefaultClient.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		t.Fatalf("authenticated service status %d", res.StatusCode)
	}
}
