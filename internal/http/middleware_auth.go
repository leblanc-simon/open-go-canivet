package http

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/sleblanc/open-go-canivet/internal/models"
)

const (
	sessionCookieName   = "ogc_session"
	sessionPurposeAuth  = "auth"
	sessionPurposeSetup = "setup"
)

type ctxKey int

const (
	ctxKeyUser ctxKey = iota
	ctxKeySession
)

// userFromCtx récupère l'utilisateur courant attaché au request, ou nil.
func userFromCtx(r *http.Request) *models.User {
	if v, ok := r.Context().Value(ctxKeyUser).(*models.User); ok {
		return v
	}
	return nil
}

func sessionFromCtx(r *http.Request) *models.Session {
	if v, ok := r.Context().Value(ctxKeySession).(*models.Session); ok {
		return v
	}
	return nil
}

// loadSession lit le cookie de session, charge l'utilisateur, l'attache au
// context, et glisse l'expiration. Ne refuse pas les requêtes sans session ;
// c'est requireAuth qui le fait.
func (s *Server) loadSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(sessionCookieName)
		if err != nil || c.Value == "" {
			next.ServeHTTP(w, r)
			return
		}
		sess, err := s.sessions.Get(c.Value)
		if err != nil || sess.ExpiresAt.Before(time.Now()) {
			s.clearSessionCookie(w, r)
			next.ServeHTTP(w, r)
			return
		}
		user, err := s.users.GetByID(sess.UserID)
		if err != nil || !user.IsActive {
			_ = s.sessions.Delete(sess.Token)
			s.clearSessionCookie(w, r)
			next.ServeHTTP(w, r)
			return
		}
		// Glisse l'expiration (12h) à chaque accès, mais pas pour les sessions setup.
		if sess.Purpose == sessionPurposeAuth {
			newExp := time.Now().Add(s.cfg.SessionTTL)
			_ = s.sessions.Touch(sess.Token, newExp)
			s.setSessionCookie(w, r, sess.Token, newExp)
		}
		ctx := context.WithValue(r.Context(), ctxKeyUser, user)
		ctx = context.WithValue(ctx, ctxKeySession, sess)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// requireAuth redirige vers /login si la requête n'est pas authentifiée. Si
// roles est non vide, vérifie aussi que l'utilisateur a un des rôles listés.
// Une session de purpose=setup ne donne accès qu'à /profile/mfa-setup et
// /profile/password (premier login).
func (s *Server) requireAuth(roles ...models.Role) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			user := userFromCtx(r)
			if user == nil {
				redirectToLogin(w, r)
				return
			}
			sess := sessionFromCtx(r)
			if sess != nil && sess.Purpose == sessionPurposeSetup {
				// Autorise uniquement les pages de setup post-login.
				if !isSetupAllowedPath(r.URL.Path) {
					http.Redirect(w, r, "/profile/mfa-setup", http.StatusSeeOther)
					return
				}
			} else if user.MustChangePwd {
				if !strings.HasPrefix(r.URL.Path, "/profile/password") && !strings.HasPrefix(r.URL.Path, "/logout") {
					http.Redirect(w, r, "/profile/password?required=1", http.StatusSeeOther)
					return
				}
			} else if !user.MFASetupDone {
				if !strings.HasPrefix(r.URL.Path, "/profile") && !strings.HasPrefix(r.URL.Path, "/logout") {
					http.Redirect(w, r, "/profile/mfa-setup", http.StatusSeeOther)
					return
				}
			}
			if len(roles) > 0 {
				ok := false
				for _, role := range roles {
					if user.Role == role {
						ok = true
						break
					}
				}
				if !ok {
					http.Error(w, "Accès interdit", http.StatusForbidden)
					return
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

func isSetupAllowedPath(p string) bool {
	switch {
	case strings.HasPrefix(p, "/profile/password"):
		return true
	case strings.HasPrefix(p, "/profile/mfa-setup"):
		return true
	case strings.HasPrefix(p, "/profile/totp"):
		return true
	case strings.HasPrefix(p, "/profile/email-otp"):
		return true
	case strings.HasPrefix(p, "/logout"):
		return true
	}
	return false
}

func redirectToLogin(w http.ResponseWriter, r *http.Request) {
	next := r.URL.Path
	if r.URL.RawQuery != "" {
		next += "?" + r.URL.RawQuery
	}
	target := "/login"
	if next != "/" && next != "/login" {
		target += "?next=" + url.QueryEscape(next)
	}
	http.Redirect(w, r, target, http.StatusSeeOther)
}

// cookieSecure renvoie la valeur de l'attribut Secure pour la requête courante,
// selon Config.CookieSecure (§16.10). En mode "auto", true ssi r.TLS != nil OU
// X-Forwarded-Proto = https (terminaison TLS derrière reverse-proxy).
func (s *Server) cookieSecure(r *http.Request) bool {
	switch s.cfg.CookieSecure {
	case "on":
		return true
	case "off":
		return false
	}
	if r != nil && r.TLS != nil {
		return true
	}
	if r != nil && strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
		return true
	}
	return false
}

func (s *Server) setSessionCookie(w http.ResponseWriter, r *http.Request, token string, expiry time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    token,
		Path:     "/",
		Expires:  expiry,
		HttpOnly: true,
		Secure:   s.cookieSecure(r),
		SameSite: http.SameSiteLaxMode,
	})
}

func (s *Server) clearSessionCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		Expires:  time.Unix(0, 0),
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   s.cookieSecure(r),
		SameSite: http.SameSiteLaxMode,
	})
}

// audit log helper.
func (s *Server) audit(r *http.Request, user *models.User, action, target, details string) {
	var uid int64
	if user != nil {
		uid = user.ID
	}
	ip := clientIP(r)
	if err := s.auditStore.Log(uid, action, target, details, ip); err != nil {
		// Ne casse pas la requête si le log échoue.
		_ = err
	}
}

// clientIP retourne l'IP (sans port) du client. Préfère X-Forwarded-For si
// présent (premier hop) sinon RemoteAddr nettoyé du port éphémère — critique
// pour que le rate-limiter et le journal d'audit gardent une clé stable.
func clientIP(r *http.Request) string {
	if v := r.Header.Get("X-Forwarded-For"); v != "" {
		if i := strings.Index(v, ","); i >= 0 {
			v = v[:i]
		}
		return strings.TrimSpace(v)
	}
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return host
	}
	return r.RemoteAddr
}

// ensureNotErrSessionNotFound est un helper pour ignorer ErrSessionNotFound.
func ensureNotErrSessionNotFound(err error) error {
	if errors.Is(err, models.ErrSessionNotFound) {
		return nil
	}
	return err
}
