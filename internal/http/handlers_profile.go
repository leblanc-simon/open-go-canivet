package http

import (
	"encoding/base64"
	"errors"
	"html/template"
	"net/http"
	"strings"
	"time"

	"github.com/pquerna/otp/totp"
	"rsc.io/qr"

	"github.com/sleblanc/open-go-canivet/internal/auth"
	"github.com/sleblanc/open-go-canivet/internal/models"
)

type profilePageData struct {
	Title           string
	User            *models.User
	Flash           string
	Error           string
	TOTPEnabled     bool
	EmailOTPEnabled bool
	MFASetupDone    bool
	MustChangePwd   bool
}

func (s *Server) handleProfileGET(w http.ResponseWriter, r *http.Request) {
	u := userFromCtx(r)
	if u == nil {
		redirectToLogin(w, r)
		return
	}
	s.renderPage(w, "profile.html", profilePageData{
		Title:           "Mon compte",
		User:            u,
		Flash:           r.URL.Query().Get("flash"),
		Error:           r.URL.Query().Get("error"),
		TOTPEnabled:     u.TOTPEnabled,
		EmailOTPEnabled: u.EmailOTPEnabled,
		MFASetupDone:    u.MFASetupDone,
		MustChangePwd:   u.MustChangePwd,
	})
}

type passwordPageData struct {
	Title    string
	User     *models.User
	Required bool
	Error    string
	Flash    string
}

func (s *Server) handlePasswordGET(w http.ResponseWriter, r *http.Request) {
	u := userFromCtx(r)
	s.renderPage(w, "profile_password.html", passwordPageData{
		Title:    "Changer le mot de passe",
		User:     u,
		Required: r.URL.Query().Get("required") == "1" || (u != nil && u.MustChangePwd),
		Flash:    r.URL.Query().Get("flash"),
		Error:    r.URL.Query().Get("error"),
	})
}

func (s *Server) handlePasswordPOST(w http.ResponseWriter, r *http.Request) {
	u := userFromCtx(r)
	if u == nil {
		redirectToLogin(w, r)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid form", http.StatusBadRequest)
		return
	}
	old := r.PostForm.Get("old_password")
	new1 := r.PostForm.Get("new_password")
	new2 := r.PostForm.Get("new_password_confirm")

	if err := auth.CheckPassword(u.PasswordHash, old); err != nil {
		http.Redirect(w, r, "/profile/password?error="+urlEncode("Mot de passe actuel invalide"), http.StatusSeeOther)
		return
	}
	if len(new1) < 10 {
		http.Redirect(w, r, "/profile/password?error="+urlEncode("Mot de passe trop court (10 caractères minimum)"), http.StatusSeeOther)
		return
	}
	if new1 != new2 {
		http.Redirect(w, r, "/profile/password?error="+urlEncode("Les deux saisies ne correspondent pas"), http.StatusSeeOther)
		return
	}
	hash, err := auth.HashPassword(new1)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if err := s.users.UpdatePassword(u.ID, hash, false); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	s.audit(r, u, "password_changed", u.Email, "")
	if !u.MFASetupDone {
		http.Redirect(w, r, "/profile/mfa-setup?flash="+urlEncode("Mot de passe enregistré"), http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/profile?flash="+urlEncode("Mot de passe modifié"), http.StatusSeeOther)
}

type mfaSetupPageData struct {
	Title           string
	User            *models.User
	Flash           string
	Error           string
	TOTPEnabled     bool
	EmailOTPEnabled bool
	HasSMTP         bool
	NeedsPassword   bool
}

func (s *Server) handleMFASetupGET(w http.ResponseWriter, r *http.Request) {
	u := userFromCtx(r)
	if u == nil {
		redirectToLogin(w, r)
		return
	}
	if u.HasMFAMethod() && !u.MFASetupDone {
		// Au moins une méthode active : on peut finaliser.
		_ = s.users.SetMFASetupDone(u.ID, true)
		// Élève la session setup en session auth.
		sess := sessionFromCtx(r)
		if sess != nil && sess.Purpose == sessionPurposeSetup {
			_ = s.sessions.Delete(sess.Token)
			if err := s.openSessionAndRedirect(w, r, u, "/profile?flash="+urlEncode("Configuration 2FA terminée")); err == nil {
				return
			}
		}
		http.Redirect(w, r, "/profile?flash="+urlEncode("Configuration 2FA terminée"), http.StatusSeeOther)
		return
	}
	s.renderPage(w, "mfa_setup.html", mfaSetupPageData{
		Title:           "Activer la double authentification",
		User:            u,
		Flash:           r.URL.Query().Get("flash"),
		Error:           r.URL.Query().Get("error"),
		TOTPEnabled:     u.TOTPEnabled,
		EmailOTPEnabled: u.EmailOTPEnabled,
		HasSMTP:         s.mail.Configured(),
		NeedsPassword:   u.MustChangePwd,
	})
}

type totpSetupPageData struct {
	Title  string
	User   *models.User
	Secret string
	QRData template.URL // data:image/png;base64,... — template.URL pour échapper au filtre d'URL de html/template (sinon data: → #ZgotmlZ)
	Flash  string
	Error  string
}

func (s *Server) handleTOTPSetupGET(w http.ResponseWriter, r *http.Request) {
	u := userFromCtx(r)
	if u == nil {
		redirectToLogin(w, r)
		return
	}
	// Génère un nouveau secret à chaque visite — l'utilisateur doit confirmer.
	key, err := totp.Generate(totp.GenerateOpts{
		Issuer:      s.cfg.AppIssuer,
		AccountName: u.Email,
	})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if err := s.users.SetTOTP(u.ID, key.Secret(), false); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	qrData := template.URL("")
	if code, err := qr.Encode(key.URL(), qr.M); err == nil {
		qrData = template.URL("data:image/png;base64," + base64.StdEncoding.EncodeToString(code.PNG()))
	}
	s.renderPage(w, "profile_totp_setup.html", totpSetupPageData{
		Title:  "Configurer TOTP",
		User:   u,
		Secret: key.Secret(),
		QRData: qrData,
	})
}

func (s *Server) handleTOTPEnablePOST(w http.ResponseWriter, r *http.Request) {
	u := userFromCtx(r)
	if u == nil {
		redirectToLogin(w, r)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid form", http.StatusBadRequest)
		return
	}
	code := strings.TrimSpace(r.PostForm.Get("code"))
	if u.TOTPSecret == "" {
		http.Redirect(w, r, "/profile/totp/setup", http.StatusSeeOther)
		return
	}
	if !totp.Validate(code, u.TOTPSecret) {
		http.Redirect(w, r, "/profile/totp/setup?error="+urlEncode("Code invalide, réessayez"), http.StatusSeeOther)
		return
	}
	if err := s.users.SetTOTP(u.ID, u.TOTPSecret, true); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	s.audit(r, u, "totp_enabled", u.Email, "")
	http.Redirect(w, r, "/profile/mfa-setup?flash="+urlEncode("TOTP activé"), http.StatusSeeOther)
}

func (s *Server) handleTOTPDisablePOST(w http.ResponseWriter, r *http.Request) {
	u := userFromCtx(r)
	if u == nil {
		redirectToLogin(w, r)
		return
	}
	if !u.EmailOTPEnabled {
		http.Redirect(w, r, "/profile?error="+urlEncode("Activez d'abord l'OTP par email avant de désactiver TOTP"), http.StatusSeeOther)
		return
	}
	if err := s.users.SetTOTP(u.ID, "", false); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	s.audit(r, u, "totp_disabled", u.Email, "")
	http.Redirect(w, r, "/profile?flash="+urlEncode("TOTP désactivé"), http.StatusSeeOther)
}

type emailOTPSetupPageData struct {
	Title    string
	User     *models.User
	CodeSent bool
	Error    string
	Flash    string
	HasSMTP  bool
}

func (s *Server) handleEmailOTPSetupGET(w http.ResponseWriter, r *http.Request) {
	u := userFromCtx(r)
	s.renderPage(w, "profile_email_otp.html", emailOTPSetupPageData{
		Title:    "OTP par email",
		User:     u,
		CodeSent: r.URL.Query().Get("sent") == "1",
		Flash:    r.URL.Query().Get("flash"),
		Error:    r.URL.Query().Get("error"),
		HasSMTP:  s.mail.Configured(),
	})
}

func (s *Server) handleEmailOTPSendPOST(w http.ResponseWriter, r *http.Request) {
	u := userFromCtx(r)
	if u == nil {
		redirectToLogin(w, r)
		return
	}
	if !s.mail.Configured() {
		http.Redirect(w, r, "/profile/email-otp?error="+urlEncode("SMTP non configuré"), http.StatusSeeOther)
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
	// On stocke le hash dans un challenge dédié à l'activation.
	tok, err := auth.RandomToken()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	exp := time.Now().Add(mfaChallengeTTL)
	if err := s.mfa.Create(&models.MFAChallenge{
		Token: tok, UserID: u.ID, Method: models.MFAMethodEmail,
		CodeHash: hash, ExpiresAt: exp,
	}); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: "ogc_email_setup", Value: tok, Path: "/", HttpOnly: true,
		Expires: exp, SameSite: http.SameSiteLaxMode,
		Secure: s.cookieSecure(r),
	})
	if err := s.mail.SendOTP(u.Email, code, int(mfaChallengeTTL.Minutes())); err != nil {
		http.Error(w, "Envoi mail impossible : "+err.Error(), http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/profile/email-otp?sent=1", http.StatusSeeOther)
}

func (s *Server) handleEmailOTPEnablePOST(w http.ResponseWriter, r *http.Request) {
	u := userFromCtx(r)
	if u == nil {
		redirectToLogin(w, r)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid form", http.StatusBadRequest)
		return
	}
	code := strings.TrimSpace(r.PostForm.Get("code"))
	c, err := r.Cookie("ogc_email_setup")
	if err != nil {
		http.Redirect(w, r, "/profile/email-otp?error="+urlEncode("Aucun code en cours, demandez-en un"), http.StatusSeeOther)
		return
	}
	ch, err := s.mfa.Get(c.Value)
	if err != nil || ch.UserID != u.ID || time.Now().After(ch.ExpiresAt) {
		http.Redirect(w, r, "/profile/email-otp?error="+urlEncode("Code expiré"), http.StatusSeeOther)
		return
	}
	if err := auth.CheckCode(ch.CodeHash, code); err != nil {
		_ = s.mfa.IncrAttempts(ch.Token)
		http.Redirect(w, r, "/profile/email-otp?sent=1&error="+urlEncode("Code invalide"), http.StatusSeeOther)
		return
	}
	_ = s.mfa.Delete(ch.Token)
	if err := s.users.SetEmailOTP(u.ID, true); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	s.audit(r, u, "email_otp_enabled", u.Email, "")
	http.SetCookie(w, &http.Cookie{
		Name: "ogc_email_setup", Path: "/", MaxAge: -1, HttpOnly: true,
		SameSite: http.SameSiteLaxMode, Secure: s.cookieSecure(r),
	})
	http.Redirect(w, r, "/profile/mfa-setup?flash="+urlEncode("OTP par email activé"), http.StatusSeeOther)
}

func (s *Server) handleEmailOTPDisablePOST(w http.ResponseWriter, r *http.Request) {
	u := userFromCtx(r)
	if u == nil {
		redirectToLogin(w, r)
		return
	}
	if !u.TOTPEnabled {
		http.Redirect(w, r, "/profile?error="+urlEncode("Activez d'abord TOTP avant de désactiver l'OTP email"), http.StatusSeeOther)
		return
	}
	if err := s.users.SetEmailOTP(u.ID, false); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	s.audit(r, u, "email_otp_disabled", u.Email, "")
	http.Redirect(w, r, "/profile?flash="+urlEncode("OTP par email désactivé"), http.StatusSeeOther)
}

var _ = errors.New
