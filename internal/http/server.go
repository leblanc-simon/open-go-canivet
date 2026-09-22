package http

import (
	"database/sql"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/sleblanc/open-go-canivet/internal/checks"
	"github.com/sleblanc/open-go-canivet/internal/mailer"
	"github.com/sleblanc/open-go-canivet/internal/models"
	"github.com/sleblanc/open-go-canivet/internal/renderer"
)

type Config struct {
	BaseURL    string
	Static     fs.FS
	Template   fs.FS
	SessionTTL time.Duration // durée d'une session glissante
	AppIssuer  string        // issuer TOTP (ex: "Open-Go-Canivet")

	// CookieSecure pilote l'attribut Secure des cookies (§16.10).
	//   "auto" (défaut) — true si r.TLS != nil OU X-Forwarded-Proto=https
	//   "on"            — toujours true (production derrière TLS, sans header)
	//   "off"           — toujours false (dev HTTP local uniquement)
	CookieSecure string

	// LoginRateLimit borne les POST /login et /login/2fa par IP.
	// 0 = désactivé. Valeurs raisonnables : 5 req/min en burst de 5.
	LoginRPM   int // requêtes/minute autorisées en régime permanent
	LoginBurst int // capacité de burst initial
}

type Server struct {
	cfg          Config
	db           *sql.DB
	events       *models.EventStore
	inscriptions *models.InscriptionStore
	races        *models.RaceScheduleStore
	breeds       *models.BreedStore
	biting       *models.BitingDogStore
	consignation *models.ConsignationStore
	licensees    *models.LicenseeStore
	youth        *models.YouthStore
	rules        *models.BusinessRuleStore
	overrides    *models.OverrideStore
	states       *models.ReportStateStore
	users        *models.UserStore
	sessions     *models.SessionStore
	mfa          *models.MFAChallengeStore
	auditStore   *models.AuditStore
	mail         *mailer.Mailer
	hub          *Hub
	runner       *checks.Runner
	render       *renderer.Renderer
	router       http.Handler
	loginLimiter *ipLimiter
}

func NewServer(db *sql.DB, cfg Config, mail *mailer.Mailer) (*Server, error) {
	rend, err := renderer.New(cfg.Template, cfg.Static)
	if err != nil {
		return nil, err
	}
	if cfg.SessionTTL == 0 {
		cfg.SessionTTL = 12 * time.Hour
	}
	if cfg.AppIssuer == "" {
		cfg.AppIssuer = "Open-Go-Canivet"
	}
	switch cfg.CookieSecure {
	case "", "auto", "on", "off":
	default:
		return nil, fmt.Errorf("CookieSecure: must be auto, on or off (got %q)", cfg.CookieSecure)
	}
	if cfg.CookieSecure == "" {
		cfg.CookieSecure = "auto"
	}
	s := &Server{
		cfg:          cfg,
		db:           db,
		events:       models.NewEventStore(db),
		inscriptions: models.NewInscriptionStore(db),
		races:        models.NewRaceScheduleStore(db),
		breeds:       models.NewBreedStore(db),
		biting:       models.NewBitingDogStore(db),
		consignation: models.NewConsignationStore(db),
		licensees:    models.NewLicenseeStore(db),
		youth:        models.NewYouthStore(db),
		rules:        models.NewBusinessRuleStore(db),
		overrides:    models.NewOverrideStore(db),
		states:       models.NewReportStateStore(db),
		users:        models.NewUserStore(db),
		sessions:     models.NewSessionStore(db),
		mfa:          models.NewMFAChallengeStore(db),
		auditStore:   models.NewAuditStore(db),
		mail:         mail,
		hub:          NewHub(),
		runner:       checks.NewRunner(db),
		render:       rend,
		loginLimiter: newIPLimiter(cfg.LoginRPM, cfg.LoginBurst),
	}
	s.router = s.routes()
	return s, nil
}

// StartCleanup lance une goroutine qui purge périodiquement les sessions et
// les challenges MFA expirés (1/h), et les fiches Cahier de consignation /
// biting_dogs dont la durée de conservation RGPD est dépassée (1/jour, plus
// un passage au démarrage pour rattraper un downtime). À appeler depuis main.
func (s *Server) StartCleanup(stop <-chan struct{}) {
	go func() {
		hourly := time.NewTicker(time.Hour)
		defer hourly.Stop()
		daily := time.NewTicker(24 * time.Hour)
		defer daily.Stop()

		// Passage au démarrage : si le serveur a redémarré, on rattrape la purge
		// quotidienne sans attendre 24 h.
		if _, err := s.RunPurgeExpired(); err != nil {
			log.Printf("⚠ purge RGPD initiale: %v", err)
		}

		for {
			select {
			case <-stop:
				return
			case <-hourly.C:
				_, _ = s.sessions.PurgeExpired()
				_, _ = s.mfa.PurgeExpired()
			case <-daily.C:
				if _, err := s.RunPurgeExpired(); err != nil {
					log.Printf("⚠ purge RGPD: %v", err)
				}
			}
		}
	}()
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.router.ServeHTTP(w, r)
}

func (s *Server) routes() http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(s.securityHeaders)
	r.Use(s.loadSession)

	staticSub, err := fs.Sub(s.cfg.Static, "static")
	if err == nil {
		files := http.StripPrefix("/static/", http.FileServer(http.FS(staticSub)))
		r.Handle("/static/*", http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			// L'URL versionnée par le helper `asset` change à chaque modification
			// du fichier : son contenu peut donc être caché sans limite.
			if req.URL.Query().Get("v") != "" {
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			}
			files.ServeHTTP(w, req)
		}))
	}

	// === Routes publiques ===
	r.Get("/legal", s.handleLegalPage)
	r.Get("/login", s.handleLoginGET)
	r.Get("/login/2fa", s.handle2FAGET)
	r.Post("/logout", s.handleLogout)

	// Routes login POST protégées par rate-limit IP (§16.10).
	r.Group(func(r chi.Router) {
		r.Use(s.rateLimitLogin)
		r.Post("/login", s.handleLoginPOST)
		r.Post("/login/2fa", s.handle2FAPOST)
		r.Post("/login/2fa/send-mail", s.handle2FASendMail)
	})

	// URL publique du rapport (miroir sans admin, ouverte par décision Sylvain)
	r.Get("/public/{token}", s.handlePublicReport)
	r.Get("/public/{token}/report", s.apiPublicReport)
	r.Post("/public/{token}/report/state", s.handleReportStatePublic)
	r.Get("/ws/public/{token}", s.handleWSPublic)

	// === Routes authentifiées (admin + judge) ===
	r.Group(func(r chi.Router) {
		r.Use(s.requireAuth(models.RoleAdmin, models.RoleJudge))

		r.Get("/", s.handleIndex)
		r.Get("/events/{id}", s.handleEventShow)
		r.Get("/events/{id}/schedule", s.handleEventSchedule)
		r.Get("/events/{id}/inscriptions", s.handleEventInscriptions)
		r.Get("/events/{id}/inscriptions/{dossard}/consigner", s.handleConsignerGET)
		r.Post("/events/{id}/inscriptions/{dossard}/consigner", s.handleConsignerPOST)
		r.Get("/events/{id}/report", s.handleEventReport)
		r.Get("/events/{id}/share", s.handleEventShare)
		r.Post("/events/{id}/accompagnateur/{dossard}", s.handleAccompagnateurOverride)
		r.Post("/events/{id}/report/state", s.handleReportStateAdmin)
		r.Get("/ws/events/{id}", s.handleWSAdmin)

		// Profile (pour tous les users authentifiés)
		r.Get("/profile", s.handleProfileGET)
		r.Get("/profile/password", s.handlePasswordGET)
		r.Post("/profile/password", s.handlePasswordPOST)
		r.Get("/profile/mfa-setup", s.handleMFASetupGET)
		r.Get("/profile/totp/setup", s.handleTOTPSetupGET)
		r.Post("/profile/totp/enable", s.handleTOTPEnablePOST)
		r.Post("/profile/totp/disable", s.handleTOTPDisablePOST)
		r.Get("/profile/email-otp", s.handleEmailOTPSetupGET)
		r.Post("/profile/email-otp/send", s.handleEmailOTPSendPOST)
		r.Post("/profile/email-otp/enable", s.handleEmailOTPEnablePOST)
		r.Post("/profile/email-otp/disable", s.handleEmailOTPDisablePOST)
	})

	// === Routes admin uniquement ===
	r.Group(func(r chi.Router) {
		r.Use(s.requireAuth(models.RoleAdmin))

		r.Get("/events/new", s.handleEventNewForm)
		r.Post("/events", s.handleEventCreate)
		r.Post("/events/{id}/delete", s.handleEventDelete)
		r.Post("/events/{id}/import", s.handleEventImport)
		r.Post("/events/{id}/import/inspect", s.handleEventImportInspect)
		r.Post("/events/{id}/import/renumber-plan", s.handleEventImportRenumberPlan)
		r.Post("/events/{id}/temp-dossards/reset", s.handleTempDossardsReset)
		r.Post("/events/{id}/races", s.handleRacesBulkUpdate)
		r.Post("/events/{id}/races/{code}/long-course", s.handleRaceOptionToggle("long"))
		r.Post("/events/{id}/races/{code}/cadet-watch", s.handleRaceOptionToggle("cadet"))

		// Référentiels
		r.Get("/referentiels/breeds", s.handleBreedsPage)
		r.Post("/referentiels/breeds", s.handleBreedsCreate)
		r.Post("/referentiels/breeds/{id}/delete", s.handleBreedsDelete)
		r.Get("/referentiels/biting-dogs", s.handleBitingPage)
		r.Post("/referentiels/biting-dogs", s.handleBitingCreate)
		r.Post("/referentiels/biting-dogs/{id}/delete", s.handleBitingDelete)
		r.Get("/referentiels/consignation", s.handleConsignationPage)
		r.Post("/referentiels/consignation", s.handleConsignationCreate)
		r.Post("/referentiels/consignation/import", s.handleConsignationImportXLSX)
		r.Post("/referentiels/consignation/{id}/delete", s.handleConsignationDelete)
		r.Get("/referentiels/licensees", s.handleLicenseesPage)
		r.Post("/referentiels/licensees", s.handleLicenseesCreate)
		r.Post("/referentiels/licensees/import", s.handleLicenseesImportCSV)
		r.Post("/referentiels/licensees/{id}/delete", s.handleLicenseesDelete)
		r.Get("/referentiels/youth-categories", s.handleYouthPage)
		r.Post("/referentiels/youth-categories", s.handleYouthUpsert)
		r.Post("/referentiels/youth-categories/{code}/delete", s.handleYouthDelete)

		// Règles métier
		r.Get("/business-rules", s.handleBusinessRulesPage)
		r.Post("/business-rules/{key}", s.handleBusinessRuleUpdate)

		// Gestion utilisateurs + audit
		r.Get("/admin/users", s.handleAdminUsersGET)
		r.Post("/admin/users", s.handleAdminUserCreate)
		r.Post("/admin/users/{id}/update", s.handleAdminUserUpdate)
		r.Post("/admin/users/{id}/delete", s.handleAdminUserDelete)
		r.Post("/admin/users/{id}/reset-password", s.handleAdminUserResetPwd)
		r.Post("/admin/users/{id}/mfa-reset", s.handleAdminUserMFAReset)
		r.Get("/admin/audit", s.handleAdminAuditGET)
		r.Get("/admin/dpo-export", s.handleDPOExportPage)
	})

	// === API JSON ===
	r.Route("/api", func(r chi.Router) {
		// API admin+judge
		r.Group(func(r chi.Router) {
			r.Use(s.requireAuth(models.RoleAdmin, models.RoleJudge))

			r.Get("/events", s.apiEventsList)
			r.Get("/events/{id}", s.apiEventsGet)
			r.Get("/events/{id}/inscriptions", s.apiInscriptionsList)
			r.Get("/events/{id}/races", s.apiRacesList)
			r.Get("/events/{id}/report", s.apiEventReport)
			r.Post("/events/{id}/report/state", s.handleReportStateAdmin)
			r.Post("/events/{id}/accompagnateur/{dossard}", s.apiAccompagnateurOverride)
		})
		// API admin uniquement
		r.Group(func(r chi.Router) {
			r.Use(s.requireAuth(models.RoleAdmin))

			r.Post("/events", s.apiEventsCreate)
			r.Delete("/events/{id}", s.apiEventsDelete)
			r.Post("/events/{id}/import", s.apiEventsImport)
			r.Post("/events/{id}/import/inspect", s.handleEventImportInspect)
			r.Post("/events/{id}/import/renumber-plan", s.handleEventImportRenumberPlan)
			r.Post("/events/{id}/import/renumber-plan", s.handleEventImportRenumberPlan)
			r.Get("/dpo/export", s.apiDPOExport)
			r.Put("/events/{id}/races/{code}", s.apiRaceUpdate)
			r.Put("/events/{id}/races/{code}/long-course", s.apiRaceLongCourse)
			r.Put("/events/{id}/races/{code}/cadet-watch", s.apiRaceCadetWatch)
			r.Get("/business-rules", s.apiBusinessRulesList)
			r.Put("/business-rules/{key}", s.apiBusinessRuleUpdate)
		})
	})

	return r
}
