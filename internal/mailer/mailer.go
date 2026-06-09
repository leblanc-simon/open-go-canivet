// Package mailer envoie les codes OTP par mail via SMTP.
package mailer

import (
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/smtp"
	"strings"
	"time"
)

// SecurityMode contrôle le chiffrement de la connexion SMTP.
//
//	auto     : STARTTLS opportuniste (comportement de net/smtp.SendMail).
//	starttls : STARTTLS exigé ; échec si le serveur ne l'annonce pas.
//	tls      : TLS implicite dès la connexion (SMTPS, typiquement port 465).
//	none     : aucun chiffrement (déconseillé, dev uniquement).
const (
	SecurityAuto     = "auto"
	SecurityStartTLS = "starttls"
	SecurityTLS      = "tls"
	SecurityNone     = "none"
)

type Config struct {
	Host               string
	Port               int
	Username           string
	Password           string
	From               string
	Security           string // auto (défaut) | starttls | tls | none
	InsecureSkipVerify bool   // dev uniquement : accepte les certificats invalides
}

type Mailer struct {
	cfg Config
}

func New(cfg Config) *Mailer {
	if cfg.Security == "" {
		cfg.Security = SecurityAuto
	}
	return &Mailer{cfg: cfg}
}

// Configured renvoie true si le SMTP est utilisable (host + from non vides).
func (m *Mailer) Configured() bool {
	return m.cfg.Host != "" && m.cfg.From != ""
}

var (
	ErrNotConfigured     = errors.New("smtp non configuré (-smtp-host et -mail-from requis)")
	ErrUnknownSecurity   = errors.New("mode de sécurité SMTP inconnu (valeurs : auto, starttls, tls, none)")
	ErrStartTLSUnsupport = errors.New("le serveur SMTP n'annonce pas STARTTLS")
)

// SendOTP envoie un mail contenant le code de confirmation 2FA.
func (m *Mailer) SendOTP(to, code string, expiryMinutes int) error {
	if !m.Configured() {
		return ErrNotConfigured
	}
	subject := "Open-Go-Canivet — Code de connexion"
	body := fmt.Sprintf(
		"Votre code de connexion : %s\r\n\r\n"+
			"Ce code est valable %d minutes. Si vous n'avez pas demandé ce code, ignorez ce message.\r\n",
		code, expiryMinutes,
	)
	return m.send(to, subject, body)
}

// SendWelcome envoie le mot de passe initial à un nouvel utilisateur.
func (m *Mailer) SendWelcome(to, tempPassword, baseURL string) error {
	if !m.Configured() {
		return ErrNotConfigured
	}
	subject := "Open-Go-Canivet — Votre compte"
	body := fmt.Sprintf(
		"Un compte vient d'être créé pour vous.\r\n\r\n"+
			"Adresse : %s\r\n"+
			"Mot de passe initial : %s\r\n\r\n"+
			"Connectez-vous sur %s/login et changez votre mot de passe au premier accès.\r\n",
		to, tempPassword, baseURL,
	)
	return m.send(to, subject, body)
}

// SendPasswordReset envoie un nouveau MDP temporaire après reset admin.
func (m *Mailer) SendPasswordReset(to, tempPassword, baseURL string) error {
	if !m.Configured() {
		return ErrNotConfigured
	}
	subject := "Open-Go-Canivet — Mot de passe réinitialisé"
	body := fmt.Sprintf(
		"Votre mot de passe a été réinitialisé par un administrateur.\r\n\r\n"+
			"Nouveau mot de passe temporaire : %s\r\n\r\n"+
			"Connectez-vous sur %s/login et changez-le immédiatement.\r\n",
		tempPassword, baseURL,
	)
	return m.send(to, subject, body)
}

func (m *Mailer) send(to, subject, body string) error {
	addr := fmt.Sprintf("%s:%d", m.cfg.Host, m.cfg.Port)
	headers := []string{
		"From: " + m.cfg.From,
		"To: " + to,
		"Subject: " + subject,
		"MIME-Version: 1.0",
		"Content-Type: text/plain; charset=UTF-8",
	}
	msg := []byte(strings.Join(headers, "\r\n") + "\r\n\r\n" + body)

	switch strings.ToLower(m.cfg.Security) {
	case SecurityAuto, "":
		// Comportement historique : net/smtp.SendMail négocie STARTTLS si annoncé.
		var auth smtp.Auth
		if m.cfg.Username != "" {
			auth = smtp.PlainAuth("", m.cfg.Username, m.cfg.Password, m.cfg.Host)
		}
		return smtp.SendMail(addr, auth, m.cfg.From, []string{to}, msg)
	case SecurityStartTLS, SecurityTLS, SecurityNone:
		return m.sendExplicit(addr, to, msg)
	default:
		return fmt.Errorf("%w: %q", ErrUnknownSecurity, m.cfg.Security)
	}
}

// sendExplicit ouvre la connexion en gérant explicitement le mode TLS.
func (m *Mailer) sendExplicit(addr, to string, msg []byte) error {
	tlsCfg := &tls.Config{
		ServerName:         m.cfg.Host,
		InsecureSkipVerify: m.cfg.InsecureSkipVerify, //nolint:gosec // option de dev seulement
		MinVersion:         tls.VersionTLS12,
	}

	var (
		conn net.Conn
		err  error
	)
	dialer := &net.Dialer{Timeout: 30 * time.Second}
	mode := strings.ToLower(m.cfg.Security)
	if mode == SecurityTLS {
		conn, err = tls.DialWithDialer(dialer, "tcp", addr, tlsCfg)
	} else {
		conn, err = dialer.Dial("tcp", addr)
	}
	if err != nil {
		return fmt.Errorf("smtp dial: %w", err)
	}

	client, err := smtp.NewClient(conn, m.cfg.Host)
	if err != nil {
		conn.Close()
		return fmt.Errorf("smtp client: %w", err)
	}
	defer client.Close()

	if mode == SecurityStartTLS {
		if ok, _ := client.Extension("STARTTLS"); !ok {
			return ErrStartTLSUnsupport
		}
		if err := client.StartTLS(tlsCfg); err != nil {
			return fmt.Errorf("smtp starttls: %w", err)
		}
	}

	if m.cfg.Username != "" {
		auth := smtp.PlainAuth("", m.cfg.Username, m.cfg.Password, m.cfg.Host)
		if err := client.Auth(auth); err != nil {
			return fmt.Errorf("smtp auth: %w", err)
		}
	}
	if err := client.Mail(m.cfg.From); err != nil {
		return fmt.Errorf("smtp mail from: %w", err)
	}
	if err := client.Rcpt(to); err != nil {
		return fmt.Errorf("smtp rcpt to: %w", err)
	}
	w, err := client.Data()
	if err != nil {
		return fmt.Errorf("smtp data: %w", err)
	}
	if _, err := w.Write(msg); err != nil {
		return fmt.Errorf("smtp write: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("smtp data close: %w", err)
	}
	return client.Quit()
}
