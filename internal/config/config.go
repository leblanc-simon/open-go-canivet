// Package config définit la configuration de l'application chargée via
// fichier YAML et/ou variables d'environnement (cleanenv). Préfixe d'env : OGC_.
package config

import "time"

type Config struct {
	Server    ServerConfig    `yaml:"server"`
	Database  DatabaseConfig  `yaml:"database"`
	SMTP      SMTPConfig      `yaml:"smtp"`
	Bootstrap BootstrapConfig `yaml:"bootstrap"`
}

type ServerConfig struct {
	Addr         string        `yaml:"addr" env:"OGC_ADDR" env-default:":8080" env-description:"Adresse HTTP d'écoute (host:port)"`
	BaseURL      string        `yaml:"base_url" env:"OGC_BASE_URL" env-default:"http://localhost:8080" env-description:"URL publique du service (générée dans les liens et QR)"`
	SessionTTL   time.Duration `yaml:"session_ttl" env:"OGC_SESSION_TTL" env-default:"12h" env-description:"Durée de vie d'une session glissante"`
	AppIssuer    string        `yaml:"app_issuer" env:"OGC_APP_ISSUER" env-default:"Open-Go-Canivet" env-description:"Issuer affiché dans les apps TOTP"`
	CookieSecure string        `yaml:"cookie_secure" env:"OGC_COOKIE_SECURE" env-default:"auto" env-description:"Attribut Secure des cookies : auto|on|off"`
	LoginRPM     int           `yaml:"login_rpm" env:"OGC_LOGIN_RPM" env-default:"30" env-description:"Rate-limit /login + /login/2fa : requêtes/minute par IP (0 = désactivé)"`
	LoginBurst   int           `yaml:"login_burst" env:"OGC_LOGIN_BURST" env-default:"5" env-description:"Rate-limit /login + /login/2fa : capacité de burst par IP"`
}

type DatabaseConfig struct {
	Path string `yaml:"path" env:"OGC_DB_PATH" env-default:"./canicross.db" env-description:"Chemin du fichier SQLite"`
}

type SMTPConfig struct {
	Host               string `yaml:"host" env:"OGC_SMTP_HOST" env-description:"Hôte SMTP (ex: smtp.example.fr) — vide = OTP et envoi MDP désactivés"`
	Port               int    `yaml:"port" env:"OGC_SMTP_PORT" env-default:"587" env-description:"Port SMTP"`
	Username           string `yaml:"username" env:"OGC_SMTP_USER" env-description:"Utilisateur SMTP"`
	Password           string `yaml:"password" env:"OGC_SMTP_PASS" env-description:"Mot de passe SMTP"`
	From               string `yaml:"from" env:"OGC_MAIL_FROM" env-description:"Adresse expéditrice (obligatoire avec host)"`
	Security           string `yaml:"security" env:"OGC_SMTP_SECURITY" env-default:"auto" env-description:"Sécurité SMTP : auto|starttls|tls|none"`
	InsecureSkipVerify bool   `yaml:"insecure_skip_verify" env:"OGC_SMTP_INSECURE_SKIP_VERIFY" env-default:"false" env-description:"DEV uniquement : accepte les certificats SMTP invalides"`
}

// BootstrapConfig contient les valeurs utilisées au premier démarrage si la
// table users est vide. Ignoré si un compte existe déjà.
type BootstrapConfig struct {
	AdminEmail    string `yaml:"admin_email" env:"OGC_ADMIN_EMAIL" env-description:"Email du compte admin créé au 1er démarrage"`
	AdminPassword string `yaml:"admin_password" env:"OGC_ADMIN_PASSWORD" env-description:"Mot de passe initial admin (à changer au 1er login)"`
}
