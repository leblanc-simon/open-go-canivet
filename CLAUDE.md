# CLAUDE.md

Ce fichier guide Claude Code lorsqu'il travaille sur ce dépôt.

## Projet

**Open-Go-Canivet** : application web mono-binaire Go pour contrôler les inscriptions de courses de canicross (et disciplines associées : cani-VTT, cani-pédicycle, cani-trott, canimarche).

Spécification complète : [`specs/analyse.md`](specs/analyse.md) (v2 + §17 RGPD ajouté le 2026-05-21). **Lire ce document avant toute tâche non triviale** — il contient le modèle de données, les contrôles métier (§8), le protocole WebSocket (§6), la sécurité (§16), le Cahier de consignation et la conformité RGPD (§17) et la roadmap (§14). Plan d'évolution livré : [`specs/amelioration-plan.md`](specs/amelioration-plan.md). Doc d'arbitrage RGPD (historique) : [`specs/cahier-consignation-rgpd.md`](specs/cahier-consignation-rgpd.md).

## Stack

- **Go 1.26+** (version minimale imposée par `golang.org/x/*` et `modernc.org/sqlite`)
- **SQLite 3** via `modernc.org/sqlite` (driver cgo-free — facilite le build et la distribution)
- Router HTTP : `github.com/go-chi/chi/v5`
- WebSocket : `github.com/coder/websocket` (ex-nhooyr)
- Parsing XLSX : `github.com/xuri/excelize/v2`
- Parsing XLS (legacy OLE2) : `github.com/shakinm/xlsReader` (+ `golang.org/x/text/encoding/charmap` pour les Label BIFF non-Unicode)
- Templates : `html/template` (stdlib)
- UUID v4 : `github.com/google/uuid`
- QR code : `rsc.io/qr` (URL publique + QR TOTP)
- Auth : `golang.org/x/crypto/bcrypt` (MDP, codes mail) + `github.com/pquerna/otp/totp` (2FA TOTP)
- SMTP : `net/smtp` (stdlib) pour l'OTP par email et l'envoi des MDP initiaux
- **Frontend** : HTML5 + vanilla JS + CSS3 — **aucun build, aucun npm, aucun bundler**. Tout est embarqué via `embed.FS`.

## Structure attendue

```
cmd/server/main.go             # entrée binaire, flags, wiring, embed FS, bootstrap admin
internal/
  db/                          # ouverture SQLite, migrations, queries typées
    migrations/*.sql           # migrations SQL numérotées (001 → 011, 007 sauté)
  models/                      # structs Go du domaine (+ auth.go pour User/Session/MFA/Audit)
  xlsxparser/                  # parsing XLS/XLSX + mapping par en-tête + normalisations + merge
  checks/                      # les contrôles métier, un fichier par contrôle (15 checks → 16 sections)
  auth/                        # bcrypt, tokens random, codes OTP (v2)
  mailer/                      # SMTP wrapper (v2)
  http/                        # handlers HTTP, serveur chi, hub WebSocket, middleware auth (v2)
  renderer/                    # helpers html/template
web/
  templates/*.html             # templates server-side (login, profile, mfa, admin en v2)
  static/css/*.css             # app.css + print.css
  static/js/*.js               # app.js + un fichier par page + ws-client.js
testdata/                      # fichiers d'exemple pour tests
```

## Principes

- **Mono-processus, mono-binaire** : templates, assets et migrations sont embarqués via `//go:embed`. Le binaire final n'a besoin que d'un fichier `canicross.db` à côté de lui.
- **La DB est la seule source de vérité** — le serveur doit rester redémarrable à chaud sans perte d'état.
- **Le serveur calcule, le client affiche.** Les contrôles sont exécutés côté serveur et renvoyés en JSON. Le client ne duplique pas la logique métier.
- **WebSocket opt-in.** Le rapport fonctionne en HTTP pur si la connexion WS tombe (dégradation gracieuse avec bandeau et reconnexion exponentielle).
- **Deux surfaces d'accès** pour un événement : `/events/:id` (admin/judge authentifié) et `/public/:token` (miroir public sans auth, cases à cocher + commentaires).
- **Auth obligatoire en v2** sur tout sauf `/public/*`, `/login*`, `/static/*`. Rôles : `admin` (tout) et `judge` (rapports + cocher/commenter). 2FA TOTP et/ou email **obligatoire** pour tous.

## Conventions de code

- Pas de commentaires redondants ni de docstrings multi-lignes. Seuls les WHY non évidents méritent un commentaire.
- Noms en anglais pour le code Go (structs, fonctions, champs DB). Textes visibles utilisateur en français (templates HTML, messages d'erreur renvoyés par l'API).
- Migrations SQL numérotées et immuables après application : ne jamais modifier `001_initial_schema.sql` une fois en prod ; créer `00X_...sql` à la place. Numérotation actuelle : `001` à `011` (le `007` n'a pas été utilisé, OK). `009` et `010` couvrent le module Cahier de consignation (§17), `011` les dossards provisoires (§7.8).
- Les `check_type` utilisés dans `report_item_states.check_type` sont des constantes — voir §8 de `specs/analyse.md` pour la liste exhaustive : `old_dogs`, `young_dogs`, `categorized_breeds`, `mixed_breeds`, `puce_format`, `shared_dogs`, `double_long_course`, `multi_race_person`, `ffslc_loisir`, `non_ffslc`, `no_license_no_medical`, `benjamin_accompagnateur`, `minime_accompagnateur`, `minime_watchlist`, `cadet_watch`, `repeat_offenders`, `biting_dogs_present`, `incivility_register`, `cumulative_alerts`.
- Les `item_key` doivent être **stables d'un import à l'autre** pour que les cases cochées et commentaires survivent à un ré-upload.
- Normalisations à l'import (voir §7.4) : pays en title-case, puce chien copiée brute + champ `chien_puce_normalisee` (15 chiffres ssi `^\d{15}$` passe après strip non-digits), booléens `X`→1.
- **Colonnes reconnues par leur en-tête, jamais par leur position** (§7.7). Ajouter un champ importable = une entrée dans `internal/xlsxparser/fields.go` (libellé FR, alias d'en-tête, position canonique) ; le reste — sélecteur de l'écran d'import, validation, aperçu — suit automatiquement. Le mapping positionnel ne sert que de repli quand aucun en-tête n'est reconnu.
- **Sécurité** : ne jamais logger un MDP en clair, ne jamais retourner les détails d'un échec d'auth (« identifiants invalides » générique). Audit log obligatoire pour les actions de §16.8 d'`analyse.md`.

## Commandes utiles

```bash
make build        # compile le binaire dans ./bin/canicross
make run          # go run ./cmd/server
make test         # go test ./...
make test-race    # go test -race ./...
make ci           # fmt-check + vet + test -race
make sample       # génère testdata/canivet-sample.xlsx via cmd/gen-sample
make fmt          # gofmt -w .
make release      # binaires statiques dans build/ (publiés par release.yml à la pose d'un tag)

# Configuration : YAML (cleanenv) + variables d'environnement (préfixe OGC_).
# Voir config.example.yaml ; copier en config.yaml puis adapter. L'env écrase le YAML.

# Lancement (lit config.yaml dans le répertoire courant par défaut)
./bin/canicross
./bin/canicross -c /etc/canivet/config.yaml

# Override ponctuel via env
OGC_ADDR=:9090 OGC_DB_PATH=/tmp/test.db ./bin/canicross

# Bootstrap admin (1er démarrage : renseigner bootstrap.admin_email / admin_password
# dans config.yaml OU via OGC_ADMIN_EMAIL / OGC_ADMIN_PASSWORD ; ignoré ensuite)

# SMTP en dev : Mailpit (conteneur `canivet-mailpit`, SMTP :1025, webmail http://localhost:8025)
docker start canivet-mailpit    # ou : docker run -d --name canivet-mailpit -p 1025:1025 -p 8025:8025 axllent/mailpit
# Côté config.yaml : smtp.host=localhost, smtp.port=1025, smtp.security=none, smtp.from renseigné.

# Purge RGPD ponctuelle (cron externe ; le serveur fait déjà la purge daily)
./bin/canicross -c /etc/canivet/config.yaml purge
```

Fixture de test réelle : `testdata/canicross-darleux.xls` (258 inscriptions, 4 courses). Voir `internal/xlsxparser/fixture_test.go` pour les invariants attendus.

## Roadmap (cf. §14 de `specs/analyse.md`)

1. ✅ **Socle** : projet Go, SQLite + migrations, CRUD événements, page d'accueil.
2. ✅ **Import & parsing** : XLS + XLSX, normalisations, merge intelligent, extraction des courses, page horaires.
3. ✅ **Contrôles 1 à 9** : pipeline `checks.Runner`, rendu HTML du rapport, `print.css`.
4. ✅ **Référentiels & contrôles 10 à 12** : CRUD référentiels, import CSV licences, benjamins + minimes + consignation.
5. ✅ **Interactivité & partage** : `report_item_states` + API toggle, hub WebSocket par event_id, URL publique `/public/:token` + QR, dégradation gracieuse WS, invalidation rapport sur modif référentiels.
6. ⏳ (v1.1) Polissage : export CSV, raccourcis clavier, copie horaires, stats d'événement.
7. ✅ **(v2 — 2026-05-02) Améliorations métier + sécurité** :
   - Croisés : règle stricte (`croisé`/`croise`/`X` seul)
   - FFSLC loisir exempté si CM
   - Contrôle #13 chiens trop jeunes (seuil `dog_min_age_months`)
   - Contrôles #14/#15 : longue course double + surveillance cadet
   - Refonte accompagnateurs (lookup en course, licence ou CM)
   - Contrôle #16 minime accompagnateur
   - Auth login + MDP, 2FA TOTP/email obligatoire, rôles `admin`/`judge`, journal d'audit, gestion utilisateurs
8. ✅ **(2026-05-21) Cahier de consignation + RGPD** — voir §17 :
   - Migration 009 : liens RGPD (`event_id_origin`, `inscription_id_origin`, `auteur_user_id`, `chien_*`) sur `consignation_register` et `biting_dogs`
   - Migration 010 : 5 clés `business_rules` de rétention (12/24/36/36/60 mois)
   - Import XLSX filtré par participation (`MatchIndex` licence > nom+prénom > puce, lignes sans match jetées)
   - Saisie contextuelle : `POST /events/:id/inscriptions/:dossard/consigner` + boutons ⚠ dans rapport et inscriptions
   - Saisie libre durcie : justification + confirmation, audit `consignation_create_freeform`
   - Purge automatique daily (ticker + flag CLI `-purge-expired`)
   - Page publique `/legal` (art. 13)
   - Export DPO admin `/admin/dpo-export` + `GET /api/dpo/export` (art. 15)
9. ✅ **(2026-09-21) Import robuste** — voir §7.7 / §7.8 :
   - Mapping des colonnes par en-tête (catalogue `fields.go` : libellé, alias, position canonique)
   - Écran de correspondance : un sélecteur de champ par colonne, exemples de valeurs, aperçu recalculé côté serveur (`POST /events/:id/import/inspect`)
   - Dossards provisoires stables (`temp_dossards` + `dossard_temporaire`), règle `temp_dossard_start`
   - Refus explicite d'un fichier sans aucun dossard au lieu d'un succès à zéro inscription
   - Rattachement des dossards provisoires aux numéros définitifs (§7.9) : plan de rapprochement validé sur l'écran d'import, renumérotation en place, `item_key` du rapport réécrits

État actuel : **v2 + §17 RGPD + §16.10 durcissement production + import par en-tête livrés**. Binaire fonctionnel, 16 sections de rapport (sur 19 `check_type` distincts), interactif (WS + cases + commentaires), URL publique + QR, auth + 2FA + rate-limit + cookies Secure auto + CSP/HSTS, module Cahier de consignation complet (saisie contextuelle/libre, import filtré, purge RGPD, export DPO). Procédure d'exploitation dans `docs/operations.md` (flags durcissement + LUKS + sauvegardes). Tests verts sous `-race`, `make ci` vert.

## Règles de collaboration

- Avant d'ajouter un contrôle ou une colonne DB, vérifier qu'il n'existe pas déjà dans `specs/analyse.md` avec un nom ou un format différent — **le document spec fait autorité sur les noms**.
- Ne pas introduire de dépendance frontend (pas de React, pas de Vue, pas de bundler). Si un besoin JS complexe apparaît, en discuter avant.
- Les URL publiques `/public/:token` utilisent un UUID v4 non prévisible — ne jamais dériver ce token du `id` de l'événement.
- En v2, l'URL publique `/public/:token` reste **ouverte sans auth** (UX contrôleurs du jour). Toute autre route exige une session valide via le middleware `requireAuth`.

## Pièges connus (gotchas)

- **`html/template` + `{{define "content"}}` partagé entre pages** : appeler un sous-template défini dans `layout.html` depuis le `content` d'une page déclenche l'erreur `no such template "X"` malgré sa présence dans `DefinedTemplates()`. Contournement utilisé : fonction Go `refNav` enregistrée dans la `FuncMap` retournant du `template.HTML`. Voir `internal/renderer/templates.go` et `web/templates/ref_*.html`.
- **`html/template` + URL `data:` dans un `src`/`href`** : le sanitizer d'URL de `html/template` n'autorise que les schémas `http`/`https`/`mailto`. Une `string` du type `data:image/png;base64,…` est remplacée par `#ZgotmlZ` → l'image ne s'affiche pas (la CSP `img-src 'self' data:` n'y est pour rien). Solution : typer le champ en `template.URL` (sûr ici car la valeur est intégralement construite côté serveur, sans donnée utilisateur dans le schéma). Concerne les QR : `totpSetupPageData.QRData` (`handlers_profile.go`) et `eventShareData.QRDataURL` (`handlers_public.go`).
- **Serveurs zombies sur les ports de test** : toujours `pgrep canicross` avant de conclure à une régression après rebuild ; un binaire en background précédent peut continuer à répondre avec son ancien embed.
- **Layout dual** : v2 introduit deux layouts (`layout` standard avec nav admin/judge, `layout_blank` minimal pour `/login`, `/login/2fa`, `/profile/password`, `/profile/mfa-setup`, etc.). Toujours choisir `layout_blank` pour les pages auth — l'utilisateur peut ne pas être complètement authentifié.
- **Formats d'export multiples du prestataire** : l'export « allégé » supprime `Date de naissance` (humain) et les six colonnes d'adresse, décalant tout le reste. Avant le mapping par en-tête, il s'importait sans erreur en corrompant chaque champ d'un cran. Ne jamais réintroduire de lecture par index en dur : passer par `ColumnMapping`.
- **`item_key` et renumérotation** : `RemapItemKey` (`internal/xlsxparser/renumber.go`) réécrit les clés d'état du rapport quand un dossard provisoire devient définitif. Elle reconnaît la *forme* de la clé (entier seul, entiers joints par `-`, `<entier>|<entier>`), pas le `check_type`. Un nouveau contrôle qui inventerait un autre format de clé contenant un dossard doit être ajouté là, sinon ses cases cochées seront perdues à la renumérotation. Voir §7.9 de `specs/analyse.md`.
- **Dossard vide à l'export** : tant que la numérotation n'est pas faite, la colonne `Dossard` peut être entièrement vide. Sans l'option `temp_dossards`, `Parse` renvoie `ErrNoDossard` — c'est voulu : un import « réussi » à 0 inscription soft-supprimerait tout l'événement précédent.
- **Migration `INSERT OR IGNORE` sur `race_schedules`** : le merge intelligent du re-import préserve les colonnes ajoutées par migration (`is_long_course`, `cadet_watch`) sans intervention car la ligne existante n'est jamais réécrite. Toute future colonne avec valeur saisie utilisateur doit suivre ce schéma.
- **bcrypt cost 12** : suffisant en 2026 mais à revoir périodiquement. Le hashage est lent (~300 ms), donc à utiliser uniquement à la création/changement de MDP, pas à chaque requête.
