# Open-Go-Canivet

Application web **mono-binaire** en Go pour contrôler les inscriptions de courses de **canicross** et des disciplines associées (cani-VTT, cani-pédicycle, cani-trott, canimarche).

Le serveur importe un fichier d'inscriptions (XLS/XLSX), exécute une batterie de **contrôles métier** (chiens trop jeunes/âgés, races catégorisées, croisés, doublons de chiens ou de personnes, licences/certificats médicaux, accompagnateurs benjamins/minimes, surveillance cadets…) et produit un **rapport interactif** que les juges peuvent cocher et commenter en temps réel. Une **page publique** miroir permet aux contrôleurs du jour de suivre les vérifications sans authentification.

Le projet intègre également un **Cahier de consignation** (chiens mordeurs, incivilités) avec gestion complète de la **conformité RGPD** : rétention paramétrable, purge automatique, export DPO et page d'information légale.

## Caractéristiques

- **Un seul binaire**, une seule dépendance runtime : un fichier `canicross.db` (SQLite). Templates, assets statiques et migrations sont embarqués via `//go:embed`.
- **SQLite cgo-free** (`modernc.org/sqlite`) — build et distribution triviaux, aucune lib système requise.
- **Import intelligent** XLS (OLE2 legacy) et XLSX, avec normalisations (pays en title-case, puce chien, booléens) et merge préservant les états cochés entre deux ré-uploads.
- **16 sections de rapport** (19 `check_type` distincts) calculées côté serveur ; le client se contente d'afficher.
- **Temps réel** via WebSocket (hub par événement), avec **dégradation gracieuse** en HTTP pur et reconnexion exponentielle si la connexion tombe.
- **Partage public** par URL non prévisible (`/public/:token`, UUID v4) + QR code.
- **Authentification** login + mot de passe, **2FA obligatoire** (TOTP et/ou code email), rôles `admin` et `judge`, journal d'audit, rate-limiting, cookies `Secure` automatiques, CSP/HSTS.
- **Conformité RGPD** : import filtré par participation, saisie contextuelle et libre durcie, purge daily automatique, export DPO (art. 15), page `/legal` (art. 13).
- **Aucune dépendance frontend** : HTML5 + vanilla JS + CSS3, pas de npm, pas de bundler.

## Stack

| Domaine | Technologie |
|---|---|
| Langage | Go 1.26+ (imposé par `golang.org/x/*` et `modernc.org/sqlite`) |
| Base de données | SQLite 3 via `modernc.org/sqlite` |
| Router HTTP | `github.com/go-chi/chi/v5` |
| WebSocket | `github.com/coder/websocket` |
| Parsing XLSX | `github.com/xuri/excelize/v2` |
| Parsing XLS (legacy) | `github.com/shakinm/xlsReader` |
| Templates | `html/template` (stdlib) |
| Auth | `golang.org/x/crypto/bcrypt` + `github.com/pquerna/otp/totp` |
| SMTP | `net/smtp` (stdlib) |
| QR code | `rsc.io/qr` |

## Démarrage rapide

```bash
# 1. Compiler
make build                       # produit ./bin/canivet

# 2. Configurer
cp config.example.yaml config.yaml
# éditer config.yaml : renseigner bootstrap.admin_email / admin_password
# pour créer le premier compte admin au démarrage initial

# 3. Lancer
./bin/canivet                    # lit config.yaml dans le répertoire courant
./bin/canivet -c /etc/canivet/config.yaml
```

Au premier démarrage, si la table `users` est vide, le compte admin défini dans `bootstrap` (ou via `OGC_ADMIN_EMAIL` / `OGC_ADMIN_PASSWORD`) est créé. Les valeurs `bootstrap` sont ensuite ignorées et doivent être vidées.

## Configuration

La configuration se fait par fichier **YAML** (`config.yaml`, via `cleanenv`) et/ou **variables d'environnement** préfixées `OGC_`. **L'environnement écrase le YAML.** Voir [`config.example.yaml`](config.example.yaml) pour la liste exhaustive et commentée.

```bash
# Override ponctuel par env
OGC_ADDR=:9090 OGC_DB_PATH=/tmp/test.db ./bin/canivet
```

Principaux réglages : adresse d'écoute (`OGC_ADDR`), URL publique générée dans les liens et QR (`OGC_BASE_URL`), chemin de la DB (`OGC_DB_PATH`), SMTP pour l'OTP email et l'envoi des mots de passe, sécurité TLS SMTP, rate-limit de `/login`, mode cookies `Secure`.

## Structure du projet

```
cmd/
  server/main.go         # entrée du binaire : flags, wiring, embed FS, bootstrap admin
  gen-sample/main.go     # génération d'un XLSX d'exemple
internal/
  config/                # chargement YAML + env (cleanenv)
  db/                    # ouverture SQLite, migrations, queries typées
    migrations/*.sql     # migrations SQL numérotées (001 → 010)
  models/                # structs du domaine (+ auth : User/Session/MFA/Audit)
  xlsxparser/            # parsing XLS/XLSX, normalisations, merge
  checks/                # contrôles métier (un fichier par contrôle)
  auth/                  # bcrypt, tokens random, codes OTP
  mailer/                # wrapper SMTP
  http/                  # handlers, serveur chi, hub WebSocket, middleware auth
  renderer/              # helpers html/template
web/
  templates/*.html       # templates server-side
  static/css/*.css       # app.css + print.css
  static/js/*.js         # vanilla JS, un fichier par page + ws-client.js
specs/                   # spécification (analyse.md fait autorité)
docs/                    # exploitation (operations.md, nginx.md)
testdata/                # fixtures de test
```

## Deux surfaces d'accès

- **`/events/:id`** — vue admin/juge, authentification obligatoire (2FA).
- **`/public/:token`** — miroir public sans authentification (cases à cocher + commentaires), token UUID v4 non dérivé de l'`id` de l'événement.

Toutes les routes exigent une session valide sauf `/public/*`, `/login*`, `/static/*` et `/legal`.

## Développement

```bash
make build        # compile ./bin/canivet
make run          # go run ./cmd/server
make test         # go test ./...
make test-race    # go test -race ./...
make test-cover   # couverture
make ci           # fmt-check + vet + test -race
make fmt          # gofmt -w .
make sample       # génère testdata/canivet-sample.xlsx
make release      # binaires statiques linux/darwin/windows dans build/
make clean        # supprime bin/ et la DB
```

Pousser un tag (`v1.2.3` ou `1.2.3`) déclenche `.github/workflows/release.yml` : `make ci`, puis `make release`, puis une release GitHub portant les binaires.

Fixture de test réelle : `testdata/canicross-darleux.xls` (258 inscriptions, 4 courses). Voir `internal/xlsxparser/fixture_test.go` pour les invariants attendus.

## RGPD & exploitation

Le serveur effectue une **purge automatique daily** des données soumises à rétention (Cahier de consignation, chiens mordeurs). Une purge ponctuelle peut être déclenchée à la main :

```bash
./bin/canivet -c /etc/canivet/config.yaml purge
```

L'export DPO (art. 15 RGPD) est accessible aux admins via `/admin/dpo-export` (ou `GET /api/dpo/export`). La page d'information `/legal` couvre l'art. 13.

Procédure d'exploitation détaillée (durcissement production, reverse-proxy nginx, chiffrement LUKS, sauvegardes) : [`docs/operations.md`](docs/operations.md) et [`docs/nginx.md`](docs/nginx.md).

## Documentation

- [`specs/analyse.md`](specs/analyse.md) — **spécification complète et faisant autorité** : modèle de données, contrôles métier (§8), protocole WebSocket (§6), sécurité (§16), Cahier de consignation et RGPD (§17), roadmap (§14).
- [`CLAUDE.md`](CLAUDE.md) — conventions de code, pièges connus, principes d'architecture.
- [`docs/operations.md`](docs/operations.md) — déploiement et exploitation.

## Licence

Distribué sous licence **WTFPL** (Do What The Fuck You Want To Public License), version 2. Voir [`LICENSE`](LICENSE).

```
            DO WHAT THE FUCK YOU WANT TO PUBLIC LICENSE
                    Version 2, December 2004

 Everyone is permitted to copy and distribute verbatim or modified
 copies of this license document, and changing it is allowed as long
 as the name is changed.

            DO WHAT THE FUCK YOU WANT TO PUBLIC LICENSE
   TERMS AND CONDITIONS FOR COPYING, DISTRIBUTION AND MODIFICATION

  0. You just DO WHAT THE FUCK YOU WANT TO.
```
