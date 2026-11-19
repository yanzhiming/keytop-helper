package app

import (
	"crypto/subtle"
	"net/http"
	"strings"
)

// Loopback is shared with other Android apps; require a private WebView session.
func mobileSession(token string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		valid := func(value string) bool {
			return token != "" && subtle.ConstantTimeCompare([]byte(value), []byte(token)) == 1
		}
		bearer := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		cookie, err := r.Cookie("keytop_session")
		if !localRequest(r) || (!valid(bearer) && (err != nil || !valid(cookie.Value))) {
			sendJSON(w, fail("FORBIDDEN"), http.StatusForbidden)
			return
		}
		if valid(bearer) {
			http.SetCookie(w, &http.Cookie{Name: "keytop_session", Value: token, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
		}
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self'; frame-src 'none'; object-src 'none'; base-uri 'self'; frame-ancestors 'none'")
		w.Header().Set("Referrer-Policy", "no-referrer")
		next.ServeHTTP(w, r)
	})
}
