package main

import (
	"context"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"log"
	nethttp "net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/ilyakaznacheev/cleanenv"

	"github.com/sleblanc/open-go-canivet/internal/auth"
	"github.com/sleblanc/open-go-canivet/internal/config"
	"github.com/sleblanc/open-go-canivet/internal/db"
	httpapp "github.com/sleblanc/open-go-canivet/internal/http"
	"github.com/sleblanc/open-go-canivet/internal/mailer"
	"github.com/sleblanc/open-go-canivet/internal/models"
	"github.com/sleblanc/open-go-canivet/web"
)

type cliArgs struct {
	ConfigPath string
	Subcommand string
}

// processArgs parse les arguments CLI. Forme :
//
//	canicross [-c config.yaml] [purge]
//
// La sous-commande `purge` applique la purge RGPD et termine (cron).
func processArgs(cfg any) cliArgs {
	var a cliArgs

	fs := flag.NewFlagSet("canicross", flag.ExitOnError)
	fs.StringVar(&a.ConfigPath, "c", "config.yaml", "Chemin du fichier de configuration YAML")

	defaultUsage := fs.Usage
	fs.Usage = func() {
		defaultUsage()
		fmt.Fprintln(fs.Output(), "\nSous-commandes :")
		fmt.Fprintln(fs.Output(), "  purge    Applique la purge RGPD du Cahier de consignation et termine (cron)")
		envHelp, _ := cleanenv.GetDescription(cfg, nil)
		fmt.Fprintln(fs.Output())
		fmt.Fprintln(fs.Output(), envHelp)
	}

	_ = fs.Parse(os.Args[1:])

	if fs.NArg() > 0 {
		a.Subcommand = fs.Arg(0)
	}
	return a
}

func main() {
	var cfg config.Config
	args := processArgs(&cfg)

	if _, err := os.Stat(args.ConfigPath); errors.Is(err, os.ErrNotExist) {
		if err := cleanenv.ReadEnv(&cfg); err != nil {
			fmt.Fprintf(os.Stderr, "config (env): %v\n", err)
			os.Exit(2)
		}
	} else {
		if err := cleanenv.ReadConfig(args.ConfigPath, &cfg); err != nil {
			fmt.Fprintf(os.Stderr, "config (%s): %v\n", args.ConfigPath, err)
			os.Exit(2)
		}
	}

	conn, err := db.Open(cfg.Database.Path)
	if err != nil {
		log.Fatalf("db: %v", err)
	}
	defer conn.Close()

	if err := bootstrapAdmin(conn, cfg.Bootstrap.AdminEmail, cfg.Bootstrap.AdminPassword); err != nil {
		log.Fatalf("bootstrap: %v", err)
	}

	mail := mailer.New(mailer.Config{
		Host:               cfg.SMTP.Host,
		Port:               cfg.SMTP.Port,
		Username:           cfg.SMTP.Username,
		Password:           cfg.SMTP.Password,
		From:               cfg.SMTP.From,
		Security:           cfg.SMTP.Security,
		InsecureSkipVerify: cfg.SMTP.InsecureSkipVerify,
	})
	if !mail.Configured() {
		log.Println("⚠ SMTP non configuré (smtp.host et smtp.from manquants) — l'OTP par email et l'envoi de MDP initiaux ne fonctionneront pas.")
	}

	srv, err := httpapp.NewServer(conn, httpapp.Config{
		BaseURL:      cfg.Server.BaseURL,
		Static:       web.Static,
		Template:     web.Templates,
		SessionTTL:   cfg.Server.SessionTTL,
		AppIssuer:    cfg.Server.AppIssuer,
		CookieSecure: cfg.Server.CookieSecure,
		LoginRPM:     cfg.Server.LoginRPM,
		LoginBurst:   cfg.Server.LoginBurst,
	}, mail)
	if err != nil {
		log.Fatalf("server: %v", err)
	}

	switch args.Subcommand {
	case "":
		runServer(srv, cfg)
	case "purge":
		runPurge(srv)
	default:
		fmt.Fprintf(os.Stderr, "sous-commande inconnue : %q (valeurs : purge)\n", args.Subcommand)
		os.Exit(2)
	}
}

func runPurge(srv *httpapp.Server) {
	res, err := srv.RunPurgeExpired()
	if err != nil {
		log.Fatalf("purge: %v", err)
	}
	log.Printf("✓ purge RGPD terminée : %d fiches supprimées", res.Total())
}

func runServer(srv *httpapp.Server, cfg config.Config) {
	stopCleanup := make(chan struct{})
	srv.StartCleanup(stopCleanup)
	defer close(stopCleanup)

	httpSrv := &nethttp.Server{
		Addr:              cfg.Server.Addr,
		Handler:           srv,
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("canivet écoute sur %s (base-url=%s, db=%s)", cfg.Server.Addr, cfg.Server.BaseURL, cfg.Database.Path)
		if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, nethttp.ErrServerClosed) {
			log.Fatalf("listen: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	log.Println("arrêt en cours…")
	if err := httpSrv.Shutdown(ctx); err != nil {
		log.Printf("shutdown: %v", err)
	}
}

// bootstrapAdmin crée le compte admin initial si la table users est vide
// et que les valeurs de config sont fournies. Sinon affiche un avertissement.
func bootstrapAdmin(conn *sql.DB, email, password string) error {
	store := models.NewUserStore(conn)
	count, err := store.Count()
	if err != nil {
		return err
	}
	if count > 0 {
		if email != "" || password != "" {
			log.Println("⚠ bootstrap.admin_email/admin_password ignorés : un utilisateur existe déjà.")
		}
		return nil
	}
	if email == "" || password == "" {
		log.Println("⚠ Aucun utilisateur configuré. Renseignez bootstrap.admin_email et bootstrap.admin_password au prochain démarrage.")
		return nil
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return err
	}
	if _, err := store.Create(email, hash, models.RoleAdmin, true); err != nil {
		return err
	}
	log.Printf("✓ Compte admin %q créé. Connectez-vous, changez le mot de passe et configurez la 2FA.", email)
	return nil
}
