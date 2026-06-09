package http

import (
	"net/http"
	"strings"
)

// securityHeaders ajoute les en-têtes de durcissement (§16.10) à toute
// réponse HTML. La CSP est stricte (script-src 'self') ; les styles inline
// restent permis car de nombreux templates utilisent style="…". HSTS n'est
// posé qu'en présence de TLS (direct ou X-Forwarded-Proto=https).
func (s *Server) securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()

		// CSP : 'self' pour scripts/connect, data: pour les QR codes en
		// data: URL, 'unsafe-inline' pour les style="…" inline (cf. templates).
		// ws: / wss: nécessaires pour le hub WebSocket même origine.
		h.Set("Content-Security-Policy", strings.Join([]string{
			"default-src 'self'",
			"img-src 'self' data:",
			"style-src 'self' 'unsafe-inline'",
			"script-src 'self'",
			"connect-src 'self' ws: wss:",
			"frame-ancestors 'none'",
			"base-uri 'self'",
			"form-action 'self'",
			"object-src 'none'",
		}, "; "))

		h.Set("X-Frame-Options", "DENY")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		// Permissions-Policy défensif : aucun device/sensor n'est nécessaire.
		h.Set("Permissions-Policy", "geolocation=(), microphone=(), camera=(), payment=()")

		if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
			// 2 ans, sous-domaines inclus — à n'activer qu'une fois TLS confirmé.
			h.Set("Strict-Transport-Security", "max-age=63072000; includeSubDomains")
		}

		next.ServeHTTP(w, r)
	})
}
