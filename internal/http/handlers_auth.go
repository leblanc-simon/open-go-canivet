package http

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/pquerna/otp/totp"

	"github.com/sleblanc/open-go-canivet/internal/auth"
	"github.com/sleblanc/open-go-canivet/internal/models"
)

const (
	mfaChallengeTTL    = 10 * time.Minute
	emailOTPCodeLen    = 6
	mfaMaxAttempts     = 5
	mfaChallengeCookie = "ogc_mfa_challenge"
)

type loginPageData struct {
	Title string
	Next  string
	Error string
	Email string
}

func (s *Server) handleLoginGET(w http.ResponseWriter, r *http.Request) {
	if userFromCtx(r) != nil {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	s.renderPage(w, "login.html", loginPageData{
		Title: "Connexion",
		Next:  r.URL.Query().Get("next"),
	})
}

func (s *Server) handleLoginPOST(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid form", http.StatusBadRequest)
		return
	}
	email := strings.TrimSpace(strings.ToLower(r.PostForm.Get("email")))
	password := r.PostForm.Get("password")
	next := r.PostForm.Get("next")

	user, err := s.users.GetByEmail(email)
	if err != nil || !user.IsActive {
		s.renderPage(w, "login.html", loginPageData{
			Title: "Connexion",
			Next:  next,
			Email: email,
			Error: "Identifiants invalides",
		})
		return
	}
	if err := auth.CheckPassword(user.PasswordHash, password); err != nil {
		s.audit(r, user, "login_failed", email, "")
		s.renderPage(w, "login.html", loginPageData{
			Title: "Connexion",
			Next:  next,
			Email: email,
			Error: "Identifiants invalides",
		})
		return
	}

	// MDP OK. Si MFA pas encore configurée → session purpose=setup directe.
	if !user.MFASetupDone {
		token, err := auth.RandomToken()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		exp := time.Now().Add(15 * time.Minute)
		err = s.sessions.Create(&models.Session{
			Token: token, UserID: user.ID, Purpose: sessionPurposeSetup,
			ExpiresAt: exp, UserAgent: r.UserAgent(), IP: clientIP(r),
		})
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		s.setSessionCookie(w, r, token, exp)
		s.audit(r, user, "login_mfa_setup_pending", email, "")
		http.Redirect(w, r, "/profile/mfa-setup", http.StatusSeeOther)
		return
	}

	// MFA configurée → créer un challenge MFA. La méthode TOTP est silencieuse,
	// la méthode email nécessite un click "Envoyer le code" qui pose le hash.
	if !user.HasMFAMethod() {
		// État incohérent : MFASetupDone=1 mais aucune méthode active. Sécuriser.
		_ = s.users.SetMFASetupDone(user.ID, false)
		s.renderPage(w, "login.html", loginPageData{
			Title: "Connexion",
			Next:  next,
			Email: email,
			Error: "Configuration 2FA invalide — contactez un administrateur.",
		})
		return
	}

	chTok, err := auth.RandomToken()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if err := s.mfa.Create(&models.MFAChallenge{
		Token: chTok, UserID: user.ID,
		Method:    models.MFAMethodTOTP, // valeur initiale, sera ajustée si email
		ExpiresAt: time.Now().Add(mfaChallengeTTL),
	}); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	// Cookie temporaire HttpOnly pour transporter le challenge token (évite l'URL).
	http.SetCookie(w, &http.Cookie{
		Name: mfaChallengeCookie, Value: chTok, Path: "/", HttpOnly: true,
		Expires: time.Now().Add(mfaChallengeTTL), SameSite: http.SameSiteLaxMode,
		Secure: s.cookieSecure(r),
	})
	dest := "/login/2fa"
	if next != "" {
		dest += "?next=" + escapeQuery(next)
	}
	http.Redirect(w, r, dest, http.StatusSeeOther)
}

type twoFAPageData struct {
	Title        string
	Next         string
	Error        string
	Flash        string
	TOTPEnabled  bool
	EmailEnabled bool
	EmailMasked  string
	CodeSent     bool
}

func (s *Server) handle2FAGET(w http.ResponseWriter, r *http.Request) {
	user, _, ok := s.loadMFAChallenge(r)
	if !ok {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	s.renderPage(w, "login_2fa.html", twoFAPageData{
		Title:        "Vérification 2FA",
		Next:         r.URL.Query().Get("next"),
		Flash:        r.URL.Query().Get("flash"),
		TOTPEnabled:  user.TOTPEnabled,
		EmailEnabled: user.EmailOTPEnabled,
		EmailMasked:  maskEmail(user.Email),
		CodeSent:     r.URL.Query().Get("sent") == "1",
	})
}

func (s *Server) handle2FAPOST(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid form", http.StatusBadRequest)
		return
	}
	user, ch, ok := s.loadMFAChallenge(r)
	if !ok {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	method := r.PostForm.Get("method")
	code := strings.TrimSpace(r.PostForm.Get("code"))
	next := r.PostForm.Get("next")

	if ch.Attempts >= mfaMaxAttempts {
		_ = s.mfa.Delete(ch.Token)
		s.clearMFACookie(w, r)
		s.audit(r, user, "mfa_attempts_exhausted", user.Email, "")
		http.Redirect(w, r, "/login?err=2fa_exhausted", http.StatusSeeOther)
		return
	}
	_ = s.mfa.IncrAttempts(ch.Token)

	verified := false
	switch method {
	case string(models.MFAMethodTOTP):
		if !user.TOTPEnabled || user.TOTPSecret == "" {
			s.render2FAErr(w, r, user, "TOTP non configuré")
			return
		}
		verified = totp.Validate(code, user.TOTPSecret)
	case string(models.MFAMethodEmail):
		if !user.EmailOTPEnabled || ch.CodeHash == "" {
			s.render2FAErr(w, r, user, "Code mail non envoyé")
			return
		}
		if time.Now().After(ch.ExpiresAt) {
			s.render2FAErr(w, r, user, "Code expiré — renvoyez-en un")
			return
		}
		if err := auth.CheckCode(ch.CodeHash, code); err == nil {
			verified = true
		}
	default:
		s.render2FAErr(w, r, user, "Méthode invalide")
		return
	}

	if !verified {
		s.audit(r, user, "mfa_failed", method, "")
		s.render2FAErr(w, r, user, "Code invalide")
		return
	}

	// Succès : crée la session auth, supprime le challenge.
	_ = s.mfa.Delete(ch.Token)
	s.clearMFACookie(w, r)
	if err := s.openSessionAndRedirect(w, r, user, next); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func (s *Server) render2FAErr(w http.ResponseWriter, r *http.Request, user *models.User, msg string) {
	w.WriteHeader(http.StatusUnauthorized)
	s.renderPage(w, "login_2fa.html", twoFAPageData{
		Title:        "Vérification 2FA",
		Error:        msg,
		TOTPEnabled:  user.TOTPEnabled,
		EmailEnabled: user.EmailOTPEnabled,
		EmailMasked:  maskEmail(user.Email),
	})
}

func (s *Server) handle2FASendMail(w http.ResponseWriter, r *http.Request) {
	user, ch, ok := s.loadMFAChallenge(r)
	if !ok {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	if !user.EmailOTPEnabled {
		http.Error(w, "Méthode email non activée", http.StatusBadRequest)
		return
	}
	if !s.mail.Configured() {
		http.Error(w, "SMTP non configuré sur le serveur", http.StatusServiceUnavailable)
		return
	}
	code, err := auth.RandomNumericCode(emailOTPCodeLen)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	hash, err := auth.HashCode(code)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	exp := time.Now().Add(mfaChallengeTTL)
	if err := s.mfa.UpdateCodeHash(ch.Token, hash, exp); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if err := s.mail.SendOTP(user.Email, code, int(mfaChallengeTTL.Minutes())); err != nil {
		http.Error(w, "Envoi mail impossible : "+err.Error(), http.StatusInternalServerError)
		return
	}
	s.audit(r, user, "mfa_email_sent", user.Email, "")
	http.Redirect(w, r, "/login/2fa?sent=1", http.StatusSeeOther)
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	sess := sessionFromCtx(r)
	if sess != nil {
		_ = s.sessions.Delete(sess.Token)
	}
	s.clearSessionCookie(w, r)
	s.clearMFACookie(w, r)
	if u := userFromCtx(r); u != nil {
		s.audit(r, u, "logout", u.Email, "")
	}
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

// loadMFAChallenge récupère le challenge en cours depuis le cookie + DB.
func (s *Server) loadMFAChallenge(r *http.Request) (*models.User, *models.MFAChallenge, bool) {
	c, err := r.Cookie(mfaChallengeCookie)
	if err != nil || c.Value == "" {
		return nil, nil, false
	}
	ch, err := s.mfa.Get(c.Value)
	if err != nil {
		return nil, nil, false
	}
	if time.Now().After(ch.ExpiresAt.Add(time.Hour)) {
		// Sécurité : trop vieux, refuser.
		_ = s.mfa.Delete(ch.Token)
		return nil, nil, false
	}
	user, err := s.users.GetByID(ch.UserID)
	if err != nil || !user.IsActive {
		return nil, nil, false
	}
	return user, ch, true
}

func (s *Server) openSessionAndRedirect(w http.ResponseWriter, r *http.Request, user *models.User, next string) error {
	token, err := auth.RandomToken()
	if err != nil {
		return err
	}
	exp := time.Now().Add(s.cfg.SessionTTL)
	if err := s.sessions.Create(&models.Session{
		Token: token, UserID: user.ID, Purpose: sessionPurposeAuth,
		ExpiresAt: exp, UserAgent: r.UserAgent(), IP: clientIP(r),
	}); err != nil {
		return err
	}
	s.setSessionCookie(w, r, token, exp)
	_ = s.users.UpdateLastLogin(user.ID)
	s.audit(r, user, "login_success", user.Email, "")
	dest := next
	if dest == "" || !strings.HasPrefix(dest, "/") {
		dest = "/"
	}
	http.Redirect(w, r, dest, http.StatusSeeOther)
	return nil
}

func (s *Server) clearMFACookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name: mfaChallengeCookie, Value: "", Path: "/", MaxAge: -1, HttpOnly: true,
		Secure: s.cookieSecure(r), SameSite: http.SameSiteLaxMode,
	})
}

func maskEmail(e string) string {
	at := strings.Index(e, "@")
	if at <= 0 {
		return e
	}
	local := e[:at]
	if len(local) <= 2 {
		return "***" + e[at:]
	}
	return local[:1] + strings.Repeat("*", len(local)-2) + local[len(local)-1:] + e[at:]
}

func escapeQuery(s string) string {
	// petit helper pour ne pas dépendre de net/url ici
	return strings.NewReplacer(" ", "+", "&", "%26").Replace(s)
}

// ensure we use errors import
var _ = errors.Is

// ensure fmt
var _ = fmt.Sprintf
