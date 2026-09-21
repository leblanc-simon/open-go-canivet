# Analyse technique — Application d'analyse des inscriptions canicross

**Version** : 2.0
**Date** : 2026-05-02
**Auteur** : Spécification fonctionnelle et technique

> **Historique**
> - 1.0 (2026-04-24) — Version initiale, 12 contrôles, v1 sans auth.
> - 2.0 (2026-05-02) — Améliorations métier (chiens trop jeunes, options
>   « longue course » et « surveillance cadet », accompagnateurs en course,
>   restrictions croisés et FFSLC loisir+CM) et **sécurité complète** :
>   login + MDP, 2FA TOTP/email obligatoire, rôles `admin` / `judge`, journal
>   d'audit. Cf. [`amelioration-plan.md`](amelioration-plan.md).

---

## Table des matières

1. [Objectif et contexte](#1-objectif-et-contexte)
2. [Stack technique](#2-stack-technique)
3. [Architecture globale](#3-architecture-globale)
4. [Modèle de données (SQLite)](#4-modèle-de-données-sqlite)
5. [API REST](#5-api-rest)
6. [WebSocket (édition collaborative)](#6-websocket-édition-collaborative)
7. [Import XLS / XLSX](#7-import-xls--xlsx)
8. [Les contrôles métier — détail](#8-les-12-contrôles-métier--détail)
9. [Référentiels globaux](#9-référentiels-globaux)
10. [Règles métier configurables](#10-règles-métier-configurables)
11. [Parcours utilisateur (UX)](#11-parcours-utilisateur-ux)
12. [Rapport imprimable (PDF via navigateur)](#12-rapport-imprimable-pdf-via-navigateur)
13. [Structure du projet Go](#13-structure-du-projet-go)
14. [Roadmap de développement](#14-roadmap-de-développement)
15. [Annexes](#15-annexes)
16. [Sécurité (v2)](#16-sécurité-v2)
17. [Cahier de consignation & conformité RGPD](#17-cahier-de-consignation--conformité-rgpd)

---

## 1. Objectif et contexte

### 1.1 Contexte métier

Les courses de canicross (et disciplines associées : cani-VTT, cani-pédicycle, cani-trott, canimarche) sont organisées par des clubs affiliés à la FFSLC (Fédération Française des Sports et Loisirs Canins) ou d'autres fédérations (FCB-BFC, FFST, FFPTC, CNEAC). Chaque événement réunit typiquement 200 à 300 coureurs.

Avant chaque course, un **contrôle vétérinaire et administratif** doit être effectué sur les inscriptions pour identifier :

- les chiens âgés nécessitant une surveillance particulière ;
- les chiens de race catégorisée (Cat. 1 / 2 en droit français) ;
- les anomalies de puces (format invalide) ;
- les chiens partagés entre plusieurs coureurs (respect du repos entre deux courses) ;
- les coureurs participant à plusieurs courses (conflits d'horaire, respect du repos humain) ;
- les licences non valides (loisir en compétition, non-FFSLC, absence de licence et de certificat médical) ;
- les accompagnateurs des Benjamins (enfants) ;
- les antécédents disciplinaires (cahier de consignation) ;
- les chiens mordeurs (registre interne).

Aujourd'hui, ce contrôle est effectué manuellement à partir d'un export XLS de la plateforme d'inscription. L'objectif est d'automatiser ces 12 contrôles, de centraliser les référentiels partagés entre événements, et de produire un rapport interactif, partageable et imprimable en PDF.

### 1.2 Objectifs fonctionnels

| Objectif                              | Description                                                                 |
|---------------------------------------|-----------------------------------------------------------------------------|
| Import XLS/XLSX                       | Charger les inscriptions exportées depuis la plateforme                    |
| Saisie des métadonnées                | Nom / édition / date de l'événement                                        |
| Saisie des horaires de départ         | Par course, extraites automatiquement du fichier importé                   |
| Exécution des 12 contrôles            | Automatique, instantanée après import                                      |
| Rapport interactif                    | Cases à cocher « traité », commentaires libres par ligne                  |
| Partage temps réel                    | URL publique + WebSocket pour édition à plusieurs                          |
| Référentiels partagés entre événements | Races catégorisées, cahier de consignation, chiens mordeurs, licences      |
| Rapport imprimable                    | Format A4 paysage/portrait, export PDF via le navigateur                  |
| Multi-événements                      | Historique des événements, chaque événement étant isolé                   |
| Merge intelligent des imports         | Re-upload d'un XLS préservant les annotations du rapport                   |

### 1.3 Hors périmètre (v2)

- Génération de PDF côté serveur (l'impression navigateur suffit)
- Export du rapport dans d'autres formats (DOCX, XLSX)
- Notifications événementielles email / SMS (les seuls mails envoyés sont
  les codes 2FA et les bootstrap MDP, cf. §16)
- Internationalisation (tout en français)
- Single Sign-On externe (LDAP, OAuth) — l'auth est locale uniquement

> L'authentification a été ajoutée en v2 (cf. §16). Reste hors périmètre
> en v2 : l'auth fédérée et la délégation d'identité externe.

---

## 2. Stack technique

| Couche        | Technologie                            | Justification                                             |
|---------------|----------------------------------------|-----------------------------------------------------------|
| Langage       | **Go 1.22+**                           | Binaire unique, déploiement simple, perf                  |
| Base de données | **SQLite 3**                         | Fichier unique, zéro administration, suffisant pour la charge |
| ORM / SQL     | `database/sql` + `github.com/mattn/go-sqlite3` (ou `modernc.org/sqlite` pour cgo-free) | Léger, contrôle explicite |
| Routeur HTTP  | `net/http` + `github.com/go-chi/chi/v5` | Standard lib-friendly, middleware chainable              |
| WebSocket     | `github.com/coder/websocket` (ex-nhooyr)| API moderne, contexte natif                              |
| Parsing XLSX  | `github.com/xuri/excelize/v2`          | Standard de fait pour xlsx                                |
| Parsing XLS (legacy OLE2) | `github.com/shakinm/xlsReader` ou `github.com/extrame/xls` | Compatibilité fichiers anciens |
| Frontend      | **HTML5 + vanilla JS + CSS3**          | Exigence utilisateur, zéro build                          |
| Template HTML | `html/template` (stdlib Go)            | SSR simple, protection XSS automatique                    |
| ID publics    | UUID v4 (`github.com/google/uuid`)     | Tokens non prévisibles pour URLs publiques                |

**Tailles cibles** :

- Binaire Go < 20 Mo
- Base SQLite typique < 50 Mo par événement
- Aucune dépendance frontend (pas de npm, pas de bundler)

---

## 3. Architecture globale

```
┌──────────────────────────────────────────────────────────────┐
│                         Navigateur                           │
│  ┌────────────────┐  ┌──────────────────┐  ┌─────────────┐  │
│  │  UI React-free │  │  WebSocket client │  │  Print CSS │  │
│  │  (vanilla JS)  │  │                  │  │  (PDF)     │  │
│  └────────────────┘  └──────────────────┘  └─────────────┘  │
└───────────────┬──────────────────┬────────────────┬──────────┘
        HTTP/JSON          WebSocket            (impression)
                │                  │
┌───────────────┴──────────────────┴───────────────────────────┐
│                   Serveur Go (binaire unique)                │
│  ┌──────────────────────────────────────────────────────┐   │
│  │  Router chi                                          │   │
│  │  ├─ /api/events/*         (CRUD événements)         │   │
│  │  ├─ /api/referentiels/*   (CRUD partagés)           │   │
│  │  ├─ /api/business-rules/* (config globale)          │   │
│  │  ├─ /public/:token        (URL publique par event)  │   │
│  │  └─ /ws/events/:id        (WebSocket)               │   │
│  └──────────────────────────────────────────────────────┘   │
│  ┌──────────────────────────────────────────────────────┐   │
│  │  Moteur de contrôles (12 checks en pipeline)         │   │
│  └──────────────────────────────────────────────────────┘   │
│  ┌──────────────────────────────────────────────────────┐   │
│  │  Parser XLS / XLSX + Merge intelligent               │   │
│  └──────────────────────────────────────────────────────┘   │
│  ┌──────────────────────────────────────────────────────┐   │
│  │  Hub WebSocket (broadcast par event_id)              │   │
│  └──────────────────────────────────────────────────────┘   │
└─────────────────────────────┬────────────────────────────────┘
                              │
                      ┌───────┴────────┐
                      │   SQLite DB    │
                      │  canicross.db  │
                      └────────────────┘
```

### 3.1 Principes

- **Mono-processus, mono-binaire** : tout est embarqué (templates HTML, assets JS/CSS via `embed.FS`).
- **Stateful par DB** : le serveur est redémarrable à chaud, la DB est la seule source de vérité.
- **WebSocket opt-in** : le rapport fonctionne en HTTP pur si le WS tombe, avec une dégradation gracieuse (bouton « rafraîchir »).
- **Frontière claire** : le serveur calcule tous les contrôles, le client affiche et permet l'interaction.

---

## 4. Modèle de données (SQLite)

### 4.1 Schéma complet

```sql
-- ============================================================
-- ÉVÉNEMENTS
-- ============================================================
CREATE TABLE events (
    id              TEXT PRIMARY KEY,              -- UUID v4
    public_token    TEXT UNIQUE NOT NULL,          -- UUID v4, utilisé pour URL publique
    name            TEXT NOT NULL,                 -- ex: "Canicross de Caudry"
    edition_number  INTEGER,                       -- ex: 11
    event_date      DATE NOT NULL,                 -- ex: 2026-04-19
    created_at      DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at      DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_events_public_token ON events(public_token);

-- ============================================================
-- HORAIRES DE COURSE (par événement)
-- ============================================================
CREATE TABLE race_schedules (
    id              INTEGER PRIMARY KEY AUTOINCREMENT,
    event_id        TEXT NOT NULL REFERENCES events(id) ON DELETE CASCADE,
    race_code       TEXT NOT NULL,                 -- code normalisé ex: "canicourt"
    race_label      TEXT NOT NULL,                 -- label court ex: "Canicourt"
    race_label_full TEXT NOT NULL,                 -- valeur brute du XLS
    start_time      TEXT,                          -- "HH:MM" (NULL tant que non saisi)
    position        INTEGER NOT NULL DEFAULT 0,    -- ordre d'affichage
    is_long_course  INTEGER NOT NULL DEFAULT 0,    -- v2 : marquage "longue course"
    cadet_watch     INTEGER NOT NULL DEFAULT 0,    -- v2 : "surveillance cadet"
    UNIQUE(event_id, race_code)
);

CREATE INDEX idx_race_schedules_event ON race_schedules(event_id);

-- ============================================================
-- INSCRIPTIONS (par événement)
-- ============================================================
CREATE TABLE inscriptions (
    id                          INTEGER PRIMARY KEY AUTOINCREMENT,
    event_id                    TEXT NOT NULL REFERENCES events(id) ON DELETE CASCADE,
    dossard                     INTEGER NOT NULL,
    puce                        TEXT,
    nom                         TEXT NOT NULL,
    prenom                      TEXT NOT NULL,
    genre                       TEXT,                           -- "Homme"/"Femme"
    course_raw                  TEXT,                           -- valeur brute XLS
    course_code                 TEXT,                           -- code normalisé (lien logique vers race_schedules)
    date_naissance              TEXT,                           -- YYYY ou DD/MM/YYYY
    categorie                   TEXT,                           -- ex: "CFS", "CFB"
    categorie_handisport        TEXT,
    chien_nom                   TEXT,
    chien_race                  TEXT,
    chien_puce                  TEXT,
    chien_puce_normalisee       TEXT,                           -- 15 chiffres uniquement si valide
    chien_date_naissance        TEXT,                           -- DD/MM/YYYY
    chien_sexe                  TEXT,                           -- "Mâle"/"Femelle"
    club                        TEXT,
    region                      TEXT,
    regle                       INTEGER DEFAULT 0,              -- bool
    montant                     REAL,
    licence_validee             INTEGER DEFAULT 0,
    certificat_medical_valide   INTEGER DEFAULT 0,
    vaccins_valides             INTEGER DEFAULT 0,
    federation                  TEXT,
    licence                     TEXT,
    adresse                     TEXT,
    additional                  TEXT,
    code_postal                 TEXT,
    ville                       TEXT,
    pays                        TEXT,
    telephone                   TEXT,
    email                       TEXT,
    accompagnateur              TEXT,                           -- texte libre
    date_inscription            DATETIME,
    -- méta d'import
    first_imported_at           DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    last_imported_at            DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    is_removed                  INTEGER DEFAULT 0,              -- soft-delete si absent du dernier import
    dossard_temporaire          INTEGER NOT NULL DEFAULT 0,     -- 1 = numéro provisoire attribué à l'import (§7.8)
    UNIQUE(event_id, dossard)
);

-- Association identité → dossard provisoire, pour qu'un ré-import redonne le
-- même numéro et préserve les item_key du rapport (§7.8).
CREATE TABLE temp_dossards (
    event_id     TEXT    NOT NULL REFERENCES events(id) ON DELETE CASCADE,
    identity_key TEXT    NOT NULL,                              -- licence|course|chien, cf. §7.8
    dossard      INTEGER NOT NULL,
    created_at   DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (event_id, identity_key)
);
CREATE UNIQUE INDEX idx_temp_dossards_num ON temp_dossards(event_id, dossard);

CREATE INDEX idx_inscriptions_event ON inscriptions(event_id);
CREATE INDEX idx_inscriptions_puce_chien ON inscriptions(event_id, chien_puce_normalisee);
CREATE INDEX idx_inscriptions_person ON inscriptions(event_id, nom, prenom);

-- ============================================================
-- RÉFÉRENTIELS GLOBAUX (partagés entre événements)
-- ============================================================

-- Races catégorisées (Cat. 1 / Cat. 2 en droit français)
CREATE TABLE categorized_breeds (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    breed_pattern TEXT NOT NULL UNIQUE,            -- motif de recherche (ex: "staffordshire terrier américain")
    category      TEXT NOT NULL,                   -- "1", "2", "1_ou_2"
    categorization_text TEXT,                      -- ex: "Cat. 2 si LOF / Cat. 1 si non LOF"
    notes         TEXT,
    created_at    DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- Cahier de consignation (sanctions historiques)
CREATE TABLE consignation_register (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    nom         TEXT NOT NULL,
    prenom      TEXT NOT NULL,
    licence     TEXT,
    date_fait   DATE,
    severite    TEXT NOT NULL,                     -- "rappel", "avertissement", "dsq", "incivilite", "violence", "refus_controle"
    nature      TEXT NOT NULL,                     -- description texte
    evenement   TEXT,                              -- événement d'origine
    notes       TEXT,
    created_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_consignation_person ON consignation_register(nom, prenom);
CREATE INDEX idx_consignation_licence ON consignation_register(licence);

-- Registre des chiens mordeurs
CREATE TABLE biting_dogs (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    chien_puce    TEXT NOT NULL UNIQUE,            -- clé de match
    chien_nom     TEXT,
    proprietaire  TEXT,                            -- texte libre au moment du constat
    date_constat  DATE,
    penalite      TEXT,                            -- "Avertissement", "Rappel au règlement", "DSQ", ...
    notes         TEXT,
    created_at    DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_biting_dogs_puce ON biting_dogs(chien_puce);

-- Base des licences connues (résolution des accompagnateurs)
CREATE TABLE known_licensees (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    nom         TEXT NOT NULL,
    prenom      TEXT NOT NULL,
    licence     TEXT NOT NULL,
    federation  TEXT NOT NULL DEFAULT 'FFSLC',
    statut      TEXT NOT NULL DEFAULT 'competition', -- "loisir" / "competition"
    UNIQUE(nom, prenom, licence)
);

CREATE INDEX idx_licensees_person ON known_licensees(nom, prenom);

-- Catégories jeunes (mapping code → type d'épreuve jeune)
CREATE TABLE youth_categories (
    code     TEXT PRIMARY KEY,                     -- ex: "CFB"
    type     TEXT NOT NULL,                        -- "benjamin" / "minime" / "cadet"
    gender   TEXT NOT NULL                         -- "F" / "H"
);

-- Règles métier globales (clé-valeur)
CREATE TABLE business_rules (
    key         TEXT PRIMARY KEY,
    value       TEXT NOT NULL,
    description TEXT,
    updated_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- ============================================================
-- INTERACTIONS SUR LE RAPPORT (par événement)
-- ============================================================

-- État des lignes du rapport (coché + commentaire)
CREATE TABLE report_item_states (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    event_id    TEXT NOT NULL REFERENCES events(id) ON DELETE CASCADE,
    check_type  TEXT NOT NULL,                     -- voir §8 pour la liste
    item_key    TEXT NOT NULL,                     -- clé stable (ex: dossard, puce, pair d'IDs)
    checked     INTEGER NOT NULL DEFAULT 0,
    comment     TEXT,
    updated_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_by  TEXT,                              -- placeholder pour future auth
    UNIQUE(event_id, check_type, item_key)
);

CREATE INDEX idx_report_states_event ON report_item_states(event_id);

-- Licences d'accompagnateur saisies manuellement (override du lookup automatique)
CREATE TABLE accompagnateur_overrides (
    id               INTEGER PRIMARY KEY AUTOINCREMENT,
    event_id         TEXT NOT NULL REFERENCES events(id) ON DELETE CASCADE,
    dossard          INTEGER NOT NULL,             -- dossard du Benjamin
    licence_manual   TEXT,
    federation       TEXT,
    statut           TEXT,                         -- "loisir" / "competition"
    updated_at       DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(event_id, dossard)
);

-- ============================================================
-- SÉCURITÉ (v2 — auth + 2FA + audit)
-- ============================================================

CREATE TABLE users (
    id                INTEGER PRIMARY KEY AUTOINCREMENT,
    email             TEXT UNIQUE NOT NULL,
    password_hash     TEXT NOT NULL,                          -- bcrypt cost 12
    role              TEXT NOT NULL CHECK(role IN ('admin','judge')),
    is_active         INTEGER NOT NULL DEFAULT 1,
    -- 2FA — au moins une méthode doit être active après mfa_setup_done=1
    totp_secret       TEXT,                                   -- base32, NULL si non configuré
    totp_enabled      INTEGER NOT NULL DEFAULT 0,
    email_otp_enabled INTEGER NOT NULL DEFAULT 0,
    mfa_setup_done    INTEGER NOT NULL DEFAULT 0,             -- bloque l'accès tant qu'aucune méthode n'est active
    must_change_pwd   INTEGER NOT NULL DEFAULT 0,             -- forcé par admin (création / reset)
    created_at        DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    last_login        DATETIME
);

CREATE TABLE sessions (
    token       TEXT PRIMARY KEY,                             -- random 256-bit hex
    user_id     INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    purpose     TEXT NOT NULL DEFAULT 'auth',                 -- 'auth' (normale) | 'setup' (pré-MFA, 15 min)
    expires_at  DATETIME NOT NULL,
    created_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    user_agent  TEXT,
    ip          TEXT
);
CREATE INDEX idx_sessions_user ON sessions(user_id);
CREATE INDEX idx_sessions_expires ON sessions(expires_at);

CREATE TABLE mfa_challenges (
    token       TEXT PRIMARY KEY,
    user_id     INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    method      TEXT NOT NULL CHECK(method IN ('totp','email')),
    code_hash   TEXT,                                         -- bcrypt du code mail (NULL pour TOTP)
    attempts    INTEGER NOT NULL DEFAULT 0,                   -- max 5
    expires_at  DATETIME NOT NULL,                            -- 10 min
    created_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX idx_mfa_challenges_user ON mfa_challenges(user_id);
CREATE INDEX idx_mfa_challenges_expires ON mfa_challenges(expires_at);

CREATE TABLE audit_log (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id     INTEGER REFERENCES users(id) ON DELETE SET NULL,
    action      TEXT NOT NULL,                                -- ex: login_success, totp_enabled, user_created
    target      TEXT,                                         -- ex: email cible
    details     TEXT,
    ip          TEXT,
    created_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX idx_audit_user ON audit_log(user_id);
CREATE INDEX idx_audit_created ON audit_log(created_at DESC);
```

### 4.2 Valeurs par défaut de `business_rules`

À l'initialisation de la base :

| key                         | value       | description                                               |
|-----------------------------|-------------|-----------------------------------------------------------|
| `dog_min_age_years`         | `10`        | Âge maximum (inclus) au-delà duquel signaler un chien comme âgé |
| `dog_min_age_months`        | `18`        | Âge minimum en mois pleins pour qu'un chien puisse courir (v2) |
| `dog_rest_minutes`          | `30`        | Repos minimum entre 2 courses pour un même chien          |
| `person_rest_minutes`       | `60`        | Repos minimum entre 2 courses pour une même personne      |
| `puce_format_regex`         | `^\d{15}$`  | Format strict attendu pour une puce valide                |
| `ffslc_loisir_prefix`       | `L`         | Préfixe de licence loisir FFSLC (interdit en compétition) |
| `temp_dossard_start`        | `9001`      | Premier numéro attribué aux dossards provisoires (cf. §7.8) |

### 4.3 Valeurs par défaut de `youth_categories`

| code | type      | gender |
|------|-----------|--------|
| CFB  | benjamin  | F      |
| CHB  | benjamin  | H      |
| CFM  | minime    | F      |
| CHM  | minime    | H      |
| CFC  | cadet     | F      |
| CHC  | cadet     | H      |

### 4.4 Seed initial des races catégorisées (suggestion)

À vérifier par le métier avant mise en production. Base de départ :

| breed_pattern (lowercased, accents préservés) | category  | categorization_text                        |
|-----------------------------------------------|-----------|--------------------------------------------|
| staffordshire terrier                         | 1_ou_2    | Cat. 2 si LOF / Cat. 1 si non LOF          |
| american staffordshire                        | 1_ou_2    | Cat. 2 si LOF / Cat. 1 si non LOF          |
| pitbull                                       | 1         | Cat. 1                                     |
| pit bull                                      | 1         | Cat. 1                                     |
| tosa                                          | 2         | Cat. 2                                     |
| rottweiler                                    | 2         | Cat. 2                                     |
| mastiff                                       | 1_ou_2    | Cat. 2 si LOF / Cat. 1 si non LOF          |
| boerbull                                      | 1         | Cat. 1                                     |

Le match se fait en **substring case-insensitive** sur `chien_race` normalisée (lower + strip accents).

---

## 5. API REST

Toutes les routes renvoient du JSON, sauf les pages HTML (`/`, `/events/:id`, `/public/:token`) et l'upload.

### 5.1 Événements

| Méthode | Route                         | Description                                              |
|---------|-------------------------------|----------------------------------------------------------|
| GET     | `/api/events`                 | Liste tous les événements                                |
| POST    | `/api/events`                 | Crée un événement (`{name, edition_number, event_date}`) |
| GET     | `/api/events/:id`             | Détail d'un événement                                    |
| PUT     | `/api/events/:id`             | Met à jour les métadonnées                              |
| DELETE  | `/api/events/:id`             | Supprime un événement (cascade sur inscriptions, états) |
| POST    | `/api/events/:id/import`      | Upload XLS/XLSX (multipart : `file`, `mapping`, `temp_dossards`), lance le merge |
| POST    | `/api/events/:id/import/inspect` | Inspecte le fichier sans l'importer : colonnes, mapping proposé, aperçu (§7.7) |
| POST    | `/api/events/:id/import/renumber-plan` | Rapproche à blanc le fichier des dossards provisoires (§7.9) |
| POST    | `/events/:id/temp-dossards/reset` | Efface les attributions de dossards provisoires (§7.8) |
| GET     | `/api/events/:id/inscriptions`| Liste les inscriptions (option `?include_removed=true`)  |
| GET     | `/api/events/:id/races`       | Liste les courses extraites + horaires saisis            |
| PUT     | `/api/events/:id/races/:code` | Saisit / modifie l'horaire (`{start_time: "08:30"}`)    |
| GET     | `/api/events/:id/report`      | Exécute les 12 contrôles et renvoie le rapport JSON      |
| POST    | `/api/events/:id/report/state`| Toggle case à cocher / commentaire sur une ligne         |
| POST    | `/api/events/:id/accompagnateur/:dossard` | Override manuel de licence accompagnateur    |

**Format de la mise à jour d'état du rapport** :

```json
POST /api/events/:id/report/state
{
  "check_type": "old_dogs",
  "item_key": "42",
  "checked": true,
  "comment": "Vérifié avec vétérinaire présent"
}
```

### 5.2 Référentiels globaux

CRUD standard sur chaque ressource :

| Méthode | Route                           | Description                          |
|---------|----------------------------------|--------------------------------------|
| GET/POST | `/api/referentiels/breeds`      | Races catégorisées                   |
| PUT/DELETE | `/api/referentiels/breeds/:id`| Modifier / supprimer                 |
| GET/POST | `/api/referentiels/consignation`| Cahier de consignation               |
| PUT/DELETE | `/api/referentiels/consignation/:id` | ...                            |
| GET/POST | `/api/referentiels/biting-dogs` | Chiens mordeurs                      |
| PUT/DELETE | `/api/referentiels/biting-dogs/:id` | ...                           |
| GET/POST | `/api/referentiels/licensees`   | Base des licences                    |
| PUT/DELETE | `/api/referentiels/licensees/:id` | ...                             |
| POST    | `/api/referentiels/licensees/import` | Import CSV en masse              |
| GET/POST | `/api/referentiels/youth-categories` | Mapping code → type jeune       |

### 5.3 Règles métier

| Méthode | Route                         | Description                              |
|---------|-------------------------------|------------------------------------------|
| GET     | `/api/business-rules`         | Toutes les règles (clé-valeur)           |
| PUT     | `/api/business-rules/:key`    | Met à jour une règle                     |

### 5.4 URL publique

| Méthode | Route              | Description                                                      |
|---------|--------------------|------------------------------------------------------------------|
| GET     | `/public/:token`   | Page HTML du rapport (accessible sans auth, lecture + interactions)|

Le `:token` est le `public_token` de l'événement. La page publique expose les mêmes fonctionnalités interactives (cases à cocher, commentaires) mais **sans accès aux référentiels ni à la modification des métadonnées / horaires / inscriptions**.

### 5.5 Endpoints internes AJAX utilisés depuis `/public/:token`

Pour permettre les interactions depuis l'URL publique sans passer par `/api/events/:id/*` (qui seront plus tard protégés par auth), un miroir public :

| Méthode | Route                                   | Description                             |
|---------|------------------------------------------|-----------------------------------------|
| GET     | `/public/:token/report`                 | Rapport JSON                            |
| POST    | `/public/:token/report/state`           | Toggle d'une case / commentaire         |
| POST    | `/public/:token/accompagnateur/:dossard`| Override manuel                         |

---

## 6. WebSocket (édition collaborative)

### 6.1 Endpoints

| Route                           | Description                                                    |
|---------------------------------|----------------------------------------------------------------|
| `ws://host/ws/events/:id`       | Flux temps réel pour un événement (côté admin)                 |
| `ws://host/ws/public/:token`    | Flux temps réel pour l'URL publique                            |

### 6.2 Messages

**Côté serveur → client** (broadcast à tous les clients connectés sur le même event) :

```json
{ "type": "state_updated", "payload": {
    "check_type": "old_dogs",
    "item_key": "42",
    "checked": true,
    "comment": "...",
    "updated_at": "2026-04-24T10:15:00Z"
}}

{ "type": "event_updated", "payload": { /* event entier */ } }

{ "type": "race_schedule_updated", "payload": { "race_code": "canicourt", "start_time": "09:00" } }

{ "type": "report_invalidated", "payload": {} }
// Envoyé quand un référentiel global change → le client doit re-fetcher le rapport
```

**Côté client → serveur** :

```json
{ "type": "ping" }
{ "type": "subscribe", "event_id": "..." }  // pas nécessaire si l'ID est dans l'URL
```

### 6.3 Hub Go (pseudo-code)

```go
type Hub struct {
    rooms map[string]map[*Client]struct{}  // event_id → clients
    mu    sync.RWMutex
}

func (h *Hub) Broadcast(eventID string, msg Message) {
    h.mu.RLock()
    defer h.mu.RUnlock()
    for client := range h.rooms[eventID] {
        select {
        case client.send <- msg:
        default: /* drop if slow */
        }
    }
}
```

### 6.4 Dégradation gracieuse

Si la connexion WS tombe, le client :
1. Affiche un bandeau « Connexion perdue — rechargement manuel »
2. Tente une reconnexion avec backoff exponentiel (1s, 2s, 4s, …, max 30s)
3. Au retour, rafraîchit le rapport complet (GET `/api/events/:id/report`)

---

## 7. Import XLS / XLSX

### 7.1 Formats acceptés

- `.xls` (Excel 97–2003, format OLE2) — via `github.com/extrame/xls` ou équivalent
- `.xlsx` (Excel 2007+, format OOXML) — via `github.com/xuri/excelize/v2`

Détection par magic bytes (premiers octets du fichier uploadé), **pas** par extension (qui peut mentir).

### 7.2 Structure attendue du fichier source

- **Onglet cible** : le premier onglet nommé `Inscriptions` (insensible à la casse et aux espaces)
- **Ligne d'en-tête** : repérée parmi les 6 premières lignes, c'est celle qui reconnaît le plus de
  libellés connus (au moins 3). Sans candidat, repli sur la ligne 2 — position historique.
- **Données** : à partir de la ligne suivant l'en-tête

Si l'onglet est introuvable ou le format illisible, erreur 400 avec message explicite.

### 7.3 Colonnes du format canonique

Le prestataire d'inscription livre plusieurs variantes d'export. Le tableau ci-dessous décrit
l'export **complet**, qui sert de repli positionnel quand aucun en-tête n'est reconnu (cf. §7.7).
Les colonnes ne sont pas identifiées par leur position mais par leur libellé : un export allégé
(sans la date de naissance humaine, sans les coordonnées postales) s'importe sans intervention.

| Col | Nom                          | Type / format                               |
|-----|------------------------------|---------------------------------------------|
| A   | Dossard                      | entier                                      |
| B   | Puce                         | texte (puce coureur, souvent vide)          |
| C   | Nom de famille               | texte                                       |
| D   | Prénom                       | texte                                       |
| E   | Genre                        | "Homme" / "Femme"                           |
| F   | Course                       | texte "Catégorie: Nom course"               |
| G   | Date de naissance            | année `YYYY` ou date                        |
| H   | Catégorie                    | code 3-5 lettres (CFS, CHV1, CFB, …)        |
| I   | Catégorie handisport         | texte / vide                                |
| J   | #1 Chien - nom               | texte                                       |
| K   | #1 Chien - race              | texte libre                                 |
| L   | #1 Chien - puce              | texte (15 chiffres attendus)                |
| M   | #1 Chien - Date de naissance | DD/MM/YYYY                                  |
| N   | #1 Chien - Sexe              | "Mâle" / "Femelle"                          |
| O   | Club                         | texte                                       |
| P   | Région                       | texte / chiffre                             |
| Q   | Réglé                        | "X" / vide                                  |
| R   | Montant                      | réel                                        |
| S   | Licence validée              | "X" / vide                                  |
| T   | Certificat médical validé    | "X" / vide                                  |
| U   | Vaccins validés              | "X" / vide                                  |
| V   | Fédération                   | "FFSLC", "FCB-BFC", "FFST", "FFPTC", "CNEAC", vide |
| W   | Licence                      | code licence (souvent préfixe + chiffres)   |
| X   | Adresse                      | texte                                       |
| Y   | Additional                   | texte (complément adresse)                  |
| Z   | Code postal                  | texte                                       |
| AA  | Ville                        | texte                                       |
| AB  | Pays                         | texte                                       |
| AC  | Téléphone                    | texte                                       |
| AD  | Email                        | texte                                       |
| AE  | Accompagnateur               | texte libre (ex: "Lefebvre Mathieu (None)") |
| AF  | Date d'inscription           | datetime                                    |

### 7.4 Normalisations à l'import

| Champ         | Normalisation                                                               |
|---------------|-----------------------------------------------------------------------------|
| Nom / prénom  | Trim, pas de lowercase (on préserve la casse pour affichage)                |
| Pays          | Trim + title-case : `"france"` / `" France "` → `"France"`                  |
| Puce chien    | Stocker brut dans `chien_puce` + calculer `chien_puce_normalisee` (15 chiffres uniquement si `^\d{15}$` après strip non-digits réussit) |
| Course        | Extraire `course_code` (slug normalisé à partir de la 2e partie après `:`)  |
| Booléens      | `"X"` (ou `"x"`) → `1`, vide → `0`                                          |
| Fédération    | Trim, préserver tel quel                                                    |
| Licence       | Trim                                                                        |
| Date chien    | Parser `DD/MM/YYYY`, stocker ISO                                            |
| Date inscription | Parser RFC3339, stocker ISO                                              |

### 7.5 Extraction des courses

À chaque import, extraire les valeurs uniques de la colonne `Course` et les insérer dans `race_schedules` si elles n'existent pas déjà pour cet événement. Le champ `start_time` reste NULL tant que l'utilisateur ne l'a pas saisi.

Le `race_code` est un slug lowercase sans accents ni ponctuation :

| Valeur brute XLS                                 | race_code          | race_label           |
|--------------------------------------------------|--------------------|----------------------|
| `Canicross court: Canicourt`                     | `canicourt`        | `Canicourt`          |
| `Canicross long: Canicross long Femmes`          | `canicross_long_f` | `Long Femmes`        |
| `Canicross long: Canicross long Hommes`          | `canicross_long_h` | `Long Hommes`        |
| `CaniVTT: Cani VTT`                              | `canivtt`          | `Cani VTT`           |
| `Canicross Cadet: Canicross Cadet`               | `canicross_cadet`  | `Cadet`              |
| `Canimarche non chronométrée: Canimarche`        | `canimarche`       | `Canimarche`         |
| `Cani Pédicycle: Cani Pédicycle`                 | `canipedicycle`    | `Cani Pédicycle`     |
| `Canicross Minime: Canicross Minime`             | `canicross_minime` | `Minime`             |
| `Canicross Benjamin: Canicross Benjamin`         | `canicross_benjamin`| `Benjamin`          |
| `Canitrott: Cani Trott`                          | `canitrott`        | `Cani Trott`         |

### 7.6 Merge intelligent

Algorithme lors d'un ré-upload sur un événement existant :

1. Parser le fichier uploadé → liste `newInscriptions` indexée par `dossard`.
2. Démarrer une transaction SQLite.
3. Pour chaque `new` dans `newInscriptions` :
   - Si `(event_id, dossard)` existe en DB :
     - `UPDATE` les champs. Conserver `first_imported_at`. Mettre à jour `last_imported_at`. Remettre `is_removed = 0`.
   - Sinon :
     - `INSERT`.
4. Pour chaque inscription existante en DB dont le `dossard` n'est **pas** dans `newInscriptions` :
   - `UPDATE SET is_removed = 1`.
5. Nettoyer les orphelins dans `report_item_states` dont `item_key` ne correspond plus à aucune inscription active (optionnel — on peut préférer garder et les marquer comme « obsolète » dans le rapport).
6. Mettre à jour les `race_schedules` : ajouter les nouvelles courses extraites, ne **jamais** supprimer les anciennes (préserve les horaires saisis).
7. Commit.
8. Broadcast WebSocket `{ "type": "report_invalidated" }`.

**Garantie** : les commentaires et cases cochées du rapport sont préservés tant que leur `item_key` pointe vers une donnée toujours présente.

### 7.7 Correspondance des colonnes (mapping)

Chaque champ cible du modèle (`internal/xlsxparser/fields.go`) porte un libellé affiché, une liste
d'alias d'en-tête et sa position dans le format canonique. La reconnaissance se fait en trois temps :

1. **Par en-tête** — chaque libellé de la ligne d'en-tête est normalisé (minuscules, accents et
   ponctuation retirés, espaces compactés : `"#1 Chien - Date de naissance"` → `1 chien date de naissance`)
   puis comparé aux alias. Première occurrence gagnante ; un libellé déjà pris est signalé comme
   colonne non utilisée.
2. **Repli positionnel** — si aucun libellé n'est reconnu, le mapping canonique de §7.3 s'applique
   et la source est signalée à l'utilisateur (`mapping_source: "position"`).
3. **Correction manuelle** — l'écran d'import expose un sélecteur de champ par colonne, pré-rempli
   par la détection. Le mapping retenu est posté avec le fichier (`mapping`, JSON `{champ: index}`).

`nom`, `prenom` et `course` sont **obligatoires** : un mapping qui les laisse vides, ou qui affecte
une colonne à deux champs, est refusé (400). Les colonnes non affectées sont ignorées.

Endpoint d'inspection (n'écrit rien) : `POST /events/:id/import/inspect` (multipart `file`, plus
`mapping` optionnel pour recalculer l'aperçu). Retourne les colonnes du fichier avec exemples de
valeurs, le mapping proposé, les champs obligatoires manquants et un aperçu des 5 premières lignes
telles que le mapping les interprète.

### 7.8 Dossards provisoires

Certains exports livrent la colonne `Dossard` vide : la numérotation n'est faite qu'après clôture
des inscriptions. Par défaut ces lignes sont **écartées** et, si aucune ligne n'a de dossard,
l'import échoue avec un message explicite plutôt que de rapporter un succès à zéro inscription.

L'option `temp_dossards` attribue un numéro provisoire à ces lignes. Contrainte : le numéro doit
être **stable d'un import à l'autre**, sinon les `item_key` du rapport (indexés sur le dossard)
sautent au ré-upload. L'association identité → numéro est donc persistée dans `temp_dossards` :

- Clé d'identité : `licence` (à défaut `nom + prénom`) + `course_code` + puce du chien (à défaut son
  nom). Deux lignes produisant la même clé sont départagées par un suffixe d'ordre.
- Point de départ : règle métier `temp_dossard_start` (défaut `9001`), relevée au-dessus du plus
  grand dossard déjà présent sur l'événement — un vrai dossard n'est jamais écrasé.
- Les inscriptions concernées portent `inscriptions.dossard_temporaire = 1`, signalé dans la liste
  des inscriptions et sur l'écran d'import.
- `POST /events/:id/temp-dossards/reset` efface les attributions quand les vrais dossards arrivent.

### 7.9 Rattachement des dossards provisoires

Quand la numérotation définitive arrive, le nouvel export porte les vrais dossards alors que la
base porte encore les numéros provisoires. Sans rien faire, le merge insérerait 274 lignes neuves
et soft-supprimerait les 274 provisoires : les cases cochées et commentaires, indexés sur l'ancien
numéro, deviendraient orphelins.

Le rattachement renumérote les inscriptions **en place**, avant le merge, et déplace les états du
rapport vers les nouvelles clés.

**Rapprochement** (`PlanRenumber`, aucune écriture) — deux passes successives :

1. clé d'identité complète : licence (à défaut nom + prénom) + course + chien ;
2. pour les lignes restantes : nom + prénom + course + nom du chien. Cette passe rattrape le cas
   courant du numéro de licence absent de l'export provisoire et présent dans l'export définitif.

Une clé qui désigne plusieurs inscriptions, un numéro cible déjà porté par une inscription
définitive, ou deux lignes visant le même numéro : le cas est listé en conflit et non rapproché.
Les lignes sans correspondance et les inscriptions provisoires absentes du fichier sont listées
séparément. Seules les inscriptions actives (`is_removed = 0`) participent.

**Validation** — le plan est affiché sur l'écran d'import : une ligne par rattachement proposé,
cochée par défaut, plus les trois listes de cas non résolus. Les paires retenues repartent au
serveur avec le fichier (`renumber_pairs`). Rien n'est écrit avant cette validation.

**Application** (`ApplyRenumber`, transaction unique, tout ou rien) :

- vérifie que chaque source est bien provisoire et que chaque cible est libre ;
- renumérote en deux temps — les lignes passent d'abord par des numéros négatifs, car les numéros
  source et cible peuvent se chevaucher et `UNIQUE(event_id, dossard)` est vérifié ligne à ligne ;
- remet `dossard_temporaire = 0` et purge les entrées `temp_dossards` correspondantes ;
- réécrit les `item_key` de `report_item_states` (même précaution de garage pour
  `UNIQUE(event_id, check_type, item_key)`).

**Réécriture des `item_key`** — `RemapItemKey` reconnaît la *forme* de la clé, pas le `check_type`,
pour ne pas dépendre de la liste des contrôles :

| Forme | Exemple | Contrôles |
|-------|---------|-----------|
| entier seul | `"9001"` → `"42"` | la majorité |
| entiers joints par `-`, re-triés comme chaînes | `"9001-9002"` → `"20-100"` | `multi_race_person` |
| `<entier>|<entier>` | `"12|9001"` → `"12|42"` | `incivility_register` |
| tout le reste | puce, `nom|prenom`, `nom|prenom|licence` | inchangé |

Une puce à 15 chiffres ne peut pas être confondue avec un dossard : seules les valeurs présentes
dans la table de correspondance (des numéros provisoires) sont réécrites.

---

## 8. Les 12 contrôles métier — détail

Chaque contrôle est une fonction Go `func Check(ctx Context) []CheckResult` prenant en entrée l'événement chargé (inscriptions + référentiels + règles) et retournant une liste de résultats typés.

La clé d'état (`item_key`) doit être **stable d'un import à l'autre** pour préserver les cases cochées et commentaires.

### 8.1 Contrôle #1 — Chiens ≥ N ans à la date de l'événement

| Paramètre    | Valeur                                                         |
|--------------|----------------------------------------------------------------|
| `check_type` | `old_dogs`                                                     |
| Entrée       | `inscriptions.chien_date_naissance`, `event.event_date`, `business_rules.dog_min_age_years` |
| Logique      | `age_years = event_date - chien_date_naissance` ≥ seuil (années pleines) |
| `item_key`   | `dossard` (entier en string)                                   |
| Tri          | Par dossard croissant                                          |
| Colonnes     | Dossard, Chien (nom), Né le, Âge (`X ans Y mois`), Puce, Propriétaire (`Nom Prénom`), Course |

Calcul de l'âge : différence en mois puis division euclidienne par 12 → `N ans M mois`. Exemple : 133 mois → `11 ans 1 mois`.

### 8.2 Contrôle #2 — Chiens potentiellement catégorisés

| Paramètre    | Valeur                                                         |
|--------------|----------------------------------------------------------------|
| `check_type` | `categorized_breeds`                                           |
| Entrée       | `inscriptions.chien_race`, `categorized_breeds.breed_pattern`  |
| Logique      | `contains(lower(strip_accents(chien_race)), breed_pattern)` sur tous les patterns |
| `item_key`   | `dossard`                                                      |
| Colonnes     | Dossard, Chien, Race déclarée, Catégorisation (`categorization_text` du match), Propriétaire, Course |

Si plusieurs patterns matchent, on concatène les catégorisations.

### 8.3 Contrôle #3 — Croisés à contrôler

| Paramètre    | Valeur                                                         |
|--------------|----------------------------------------------------------------|
| `check_type` | `mixed_breeds`                                                 |
| Entrée       | `inscriptions.chien_race`                                      |
| Logique (v2) | Après normalisation (`StripAccents` + lower + trim + collapse whitespace), `chien_race` doit valoir **exactement** `croise` ou `x`. Toute autre valeur (race composée, mots additionnels) n'est **pas** signalée. |
| `item_key`   | `dossard`                                                      |
| Colonnes     | Dossard, Chien, Race déclarée, Propriétaire, Course            |

Exemples :
- `Croisé` / `croisé` / `croise` / `Croise` → signalé
- `X` / `x` → signalé
- `Croisé Husky`, `X berger`, `Berger croisé`, `Mixed breed` → **non** signalé

> Modifié en v2 : le pattern précédent (regex avec frontières de mots) générait
> trop de faux positifs (« cross pattes » club, « mixed breed »). La règle est
> désormais une équivalence exacte sur la valeur normalisée.

### 8.4 Contrôle #4 — Format des puces

| Paramètre    | Valeur                                                         |
|--------------|----------------------------------------------------------------|
| `check_type` | `puce_format`                                                  |
| Entrée       | `inscriptions.chien_puce`, `business_rules.puce_format_regex`  |
| Logique      | 3 niveaux :<br>• **OK silencieux** : match exact `^\d{15}$`<br>• **Warning** : après `strip([^\d])`, on obtient 15 chiffres → on reporte avec le motif identifié (espaces, suffixe pays `CHE/BEL/FR`, préfixe)<br>• **Erreur** : sinon (trop court, trop long, lettres non-supprimables en nombre significatif) |
| `item_key`   | `dossard`                                                      |
| Colonnes     | Dossard, Puce saisie, Chien, Raison (texte généré automatiquement), Propriétaire, Course |

Exemples de raisons :
- `967 000 010 557 210` → `Contient des espaces`
- `756098100771592 CHE` → `Espace + suffixe 'CHE'`
- `S47000000547730` → `Caractère non numérique ('S')`
- `FR SN 13194266` → `Non numérique + espaces`

### 8.5 Contrôle #5 — Doublons de puces (chiens partagés)

| Paramètre    | Valeur                                                         |
|--------------|----------------------------------------------------------------|
| `check_type` | `shared_dogs`                                                  |
| Entrée       | `inscriptions.chien_puce_normalisee` (valides uniquement), `race_schedules.start_time`, `business_rules.dog_rest_minutes` |
| Logique      | 1. Grouper par `chien_puce_normalisee` (hors NULL)<br>2. Ne garder que les groupes de taille ≥ 2<br>3. Pour chaque paire (triée par horaire de départ), calculer `gap = start_time(2) - start_time(1)`<br>4. `repos_ok = gap ≥ dog_rest_minutes`<br>5. Pour un groupe de 3+, évaluer toutes les paires consécutives |
| `item_key`   | `puce_normalisee`                                              |
| Colonnes     | Puce, Chien, Propriétaires (`Nom Prénom (dossard)` séparés par `/`), Courses (`Course1 → Course2`), Écart (min), Repos (✅/❌) |

Si l'horaire d'une course est NULL (non saisi), on affiche `?` et on ne conclut pas sur le repos.

### 8.6 Contrôle #6 — Double participation (même personne)

| Paramètre    | Valeur                                                         |
|--------------|----------------------------------------------------------------|
| `check_type` | `multi_race_person`                                            |
| Entrée       | `inscriptions.nom + prenom + licence`, `race_schedules.start_time`, `business_rules.person_rest_minutes` |
| Logique      | 1. Grouper par clé normalisée (lower + strip accents sur nom+prénom), croiser avec licence si fournie<br>2. Garder groupes ≥ 2<br>3. Classifier :<br>  • **CONFLIT** : au moins 2 courses partagent le même `start_time`<br>  • **INSUFFISANT** : écarts < `person_rest_minutes`<br>  • **CONFORME** : tous les écarts ≥ `person_rest_minutes` |
| `item_key`   | hash stable du groupe = `sorted(dossards).join("-")`           |
| Affichage    | Deux tableaux séparés :<br>• **Conflits** : avec heures de départ identiques<br>• **Conformes** : avec écarts en minutes |
| Colonnes conflits | Nom, Prénom, Licence, Dossards, Courses (avec heures)     |
| Colonnes conformes | Nom, Prénom, Licence, Dossards, Courses (chaîne `→`), Écart (min) |

### 8.7 Contrôle #7 — Licences FFSLC loisir sans certificat médical

| Paramètre    | Valeur                                                         |
|--------------|----------------------------------------------------------------|
| `check_type` | `ffslc_loisir`                                                 |
| Entrée       | `inscriptions.federation`, `inscriptions.licence`, `inscriptions.certificat_medical_valide`, `business_rules.ffslc_loisir_prefix` |
| Logique (v2) | `federation == "FFSLC"` AND `licence` commence par le préfixe (`L` par défaut) AND `certificat_medical_valide = 0` |
| `item_key`   | `dossard`                                                      |
| Colonnes     | Dossard, Nom, Prénom, Licence, Course                          |

> Modifié en v2 : un licencié FFSLC loisir qui présente un **certificat
> médical validé** est désormais autorisé à courir et n'est plus signalé. La
> règle initiale (interdiction stricte de la licence loisir) générait des
> faux positifs sur les coureurs ayant régularisé via un CM.

La Canimarche non chronométrée est incluse dans la liste à titre informatif.

### 8.8 Contrôle #8 — Licences non-FFSLC

| Paramètre    | Valeur                                                         |
|--------------|----------------------------------------------------------------|
| `check_type` | `non_ffslc`                                                    |
| Entrée       | `inscriptions.federation`, `inscriptions.licence`              |
| Logique      | `federation != NULL` AND `federation != "FFSLC"`               |
| `item_key`   | `dossard`                                                      |
| Colonnes     | Dossard, Nom, Prénom, Licence, Fédération, Course              |

### 8.9 Contrôle #9 — Ni licence validée ni certificat médical

| Paramètre    | Valeur                                                         |
|--------------|----------------------------------------------------------------|
| `check_type` | `no_license_no_medical`                                        |
| Entrée       | `inscriptions.licence_validee`, `inscriptions.certificat_medical_valide` |
| Logique      | `licence_validee = 0` AND `certificat_medical_valide = 0`      |
| `item_key`   | `dossard`                                                      |
| Colonnes     | Dossard, Nom, Prénom, Licence (`(absente)` si vide), Course    |

### 8.10 Contrôle #10 — Accompagnateurs des Benjamins

| Paramètre    | Valeur                                                         |
|--------------|----------------------------------------------------------------|
| `check_type` | `benjamin_accompagnateur`                                      |
| Entrée       | `inscriptions` où `categorie IN (codes de type 'benjamin')`, `inscriptions.accompagnateur`, `known_licensees`, `accompagnateur_overrides` |
| Résolution (v2) | Pour chaque benjamin :<br>1. **Override manuel** saisi depuis le rapport → utiliser cette valeur.<br>2. **Lookup prioritaire dans la même course** : parmi les autres `inscriptions` ayant `course_code` identique, chercher une personne avec le nom/prénom de l'accompagnateur (normalisé, ordre tolérant). Si trouvée :<br>  • `licence_validee = 1` → **OK (en course, licence)**<br>  • `certificat_medical_valide = 1` → **OK (en course, CM)**<br>  • Ni l'un ni l'autre → **warn** (« Accompagnateur en course mais sans licence ni CM »)<br>3. **Fallback référentiel global** (`known_licensees`) :<br>  • Licence loisir FFSLC ou statut `loisir` → **error**<br>  • Trouvée mais hors course → **warn** (« Trouvé en référentiel mais hors course »)<br>4. Aucun match → **warn** (« À vérifier ») |
| `item_key`   | `dossard`                                                      |
| Colonnes     | Dossard, Benjamin (`Prénom Nom`), Chien, Accompagnateur (texte brut), Licence (+ fédération), Statut |

> Modifié en v2 : le lookup global (`known_licensees`) ne suffit plus. La
> règle métier exige que l'accompagnateur soit **inscrit dans la même
> course** que le benjamin et possède au moins une pièce justificative
> (licence validée OU certificat médical). Le référentiel global reste
> utilisé en fallback informatif (statut `warn`).

### 8.11 Contrôle #11 — Minimes (vigilance rapport poids/chien)

| Paramètre    | Valeur                                                         |
|--------------|----------------------------------------------------------------|
| `check_type` | `minime_watchlist`                                             |
| Entrée       | `inscriptions` où `categorie IN (codes de type 'minime')`      |
| Logique      | Simple listing — pas de règle automatique                      |
| `item_key`   | `dossard`                                                      |
| Colonnes     | Dossard, Minime (`Nom Prénom`), Chien, Race, Sexe              |

### 8.12 Contrôle #12 — Cahier de consignation (4 sous-sections)

#### 8.12.1 Récidivistes

| `check_type` | `repeat_offenders`                                             |
|--------------|----------------------------------------------------------------|
| Logique      | Pour chaque personne apparaissant en cours d'inscription :<br>1. Chercher dans `consignation_register` par (nom, prénom) OR licence<br>2. Compter les entrées. Si ≥ 2 → récidiviste<br>3. Extraire la « nature dominante » (concaténer les 2-3 motifs les plus récents) |
| `item_key`   | hash `(nom_norm, prenom_norm)` + licence                       |
| Colonnes     | Nom, Prénom, Licence, Nombre, Course 19/04/2026 (courses actuelles), Nature dominante |

#### 8.12.2 Chiens mordeurs

| `check_type` | `biting_dogs_present`                                          |
|--------------|----------------------------------------------------------------|
| Logique      | Join `inscriptions.chien_puce_normalisee` = `biting_dogs.chien_puce` |
| `item_key`   | `puce_normalisee`                                              |
| Colonnes     | Puce, Chien (+ dossard entre parenthèses), Propriétaire actuel, Date constat, Pénalité historique, Course 19/04/2026 |

#### 8.12.3 Incivilités et maltraitances

| `check_type` | `incivility_register`                                          |
|--------------|----------------------------------------------------------------|
| Logique      | Filtrer `consignation_register` où `severite IN ('incivilite', 'violence', 'refus_controle')` ET personne présente en inscription |
| `item_key`   | id de l'entrée du registre + hash dossard                      |
| Colonnes     | Nom, Prénom, Licence, Courses 19/04/2026, Commentaires du registre |

#### 8.12.4 Participants à alertes cumulées (méta-contrôle)

| `check_type` | `cumulative_alerts`                                            |
|--------------|----------------------------------------------------------------|
| Logique      | Pour chaque personne inscrite, calculer :<br>• `nb_consignation` = entrées dans le registre<br>• `has_biting_dog` = possède un chien mordeur<br>• `has_multi_race_conflict` = remonte du contrôle #6<br>• `has_invalid_license` = licence loisir / non-FFSLC / absente<br>Signaler si **≥ 2 alertes distinctes** sur la même personne |
| `item_key`   | hash (nom, prénom)                                             |
| Colonnes     | Participant (avec dossards), Cumul d'alertes (texte synthétique) |

### 8.13 Contrôle #13 — Chiens trop jeunes (v2)

| Paramètre    | Valeur                                                         |
|--------------|----------------------------------------------------------------|
| `check_type` | `young_dogs`                                                   |
| Entrée       | `inscriptions.chien_date_naissance`, `event.event_date`, `business_rules.dog_min_age_months` |
| Logique      | `total_months = years*12 + months` < seuil → signalé           |
| `item_key`   | `dossard`                                                      |
| Tri          | Par dossard croissant                                          |
| Sévérité     | **Error** (vétérinairement bloquant)                           |
| Colonnes     | Dossard, Chien, Né le, Âge (`X ans Y mois`), Puce, Propriétaire, Course |

Symétrique du contrôle #1 (chiens âgés). Seuil par défaut : 18 mois (règle
compétition FFSLC). Configurable via la page `/business-rules`.

### 8.14 Contrôle #14 — Chien sur deux longues courses (v2)

| Paramètre    | Valeur                                                         |
|--------------|----------------------------------------------------------------|
| `check_type` | `double_long_course`                                           |
| Entrée       | `inscriptions.chien_puce_normalisee`, `race_schedules.is_long_course` |
| Logique      | 1. Filtrer les inscriptions dont la course a `is_long_course = 1`.<br>2. Grouper par `chien_puce_normalisee` (puces invalides ignorées).<br>3. Signaler tout chien apparaissant ≥ 2 fois. |
| `item_key`   | `puce_normalisee`                                              |
| Sévérité     | **Error**                                                      |
| Colonnes     | Puce, Chien, Propriétaires (`Nom Prénom (dossard)` séparés par `/`), Courses (longues, séparées par `+`) |

Le marquage « longue course » est saisi par l'admin sur la page
`/events/:id/schedule` (toggle par course). Préservé entre re-imports.

### 8.15 Contrôle #15 — Cadets sous surveillance (v2)

| Paramètre    | Valeur                                                         |
|--------------|----------------------------------------------------------------|
| `check_type` | `cadet_watch`                                                  |
| Entrée       | `inscriptions` où `categorie IN (codes de type 'cadet')`, `race_schedules.cadet_watch` |
| Logique      | Listing simple : tout cadet engagé dans une course marquée `cadet_watch = 1`. |
| `item_key`   | `dossard`                                                      |
| Sévérité     | **Info**                                                       |
| Colonnes     | Dossard, Cadet (`Nom Prénom`), Chien, Race, Course             |

Le marquage est saisi par l'admin sur la page horaires (toggle par course).
Préservé entre re-imports.

### 8.16 Contrôle #16 — Accompagnateurs des Minimes (v2)

| Paramètre    | Valeur                                                         |
|--------------|----------------------------------------------------------------|
| `check_type` | `minime_accompagnateur`                                        |
| Entrée       | `inscriptions` où `categorie IN (codes de type 'minime')`, mêmes sources que §8.10 |
| Logique      | Identique au §8.10 (refonte v2 — lookup prioritaire dans la course, licence validée OU CM). |
| `item_key`   | `dossard`                                                      |
| Colonnes     | Dossard, Minime, Chien, Accompagnateur, Licence, Statut        |

Le check #11 (`minime_watchlist`, listing pur) est conservé en complément :
il fournit toujours une vue d'ensemble (poids/taille/harnais) que ce
contrôle d'accompagnateur ne remplace pas.

---

## 9. Référentiels globaux

### 9.1 Ergonomie commune

Chaque référentiel dispose de sa propre page (ex: `/referentiels/breeds`) avec :
- Liste paginée + recherche
- Ajout / édition inline ou en modale
- Suppression avec confirmation
- Import CSV (pour `licensees` au minimum — base potentiellement volumineuse)
- Export CSV

### 9.2 Invalidation du rapport

Toute modification d'un référentiel doit :
1. Émettre un événement WebSocket `report_invalidated` à **tous les clients connectés sur un événement**.
2. Les clients affichent alors un bandeau « Les référentiels ont changé — cliquez pour rafraîchir ».
3. Au clic, le rapport est recalculé côté serveur et rechargé côté client.

### 9.3 Licences connues — import CSV

Format attendu :
```
nom,prenom,licence,federation,statut
Lefebvre,Mathieu,C002601,FFSLC,competition
ANSART,Sylvain,C000942,FFSLC,competition
```

- Header obligatoire
- `statut` : `loisir` ou `competition`
- Déduplication sur `(nom, prenom, licence)`

---

## 10. Règles métier configurables

Page dédiée `/business-rules` avec formulaire :

| Label UI                                      | Clé                   | Contrôle de saisie           |
|-----------------------------------------------|-----------------------|------------------------------|
| Âge minimum du chien à signaler (années)      | `dog_min_age_years`   | entier, 1–30                 |
| Repos minimum entre 2 courses d'un chien (min)| `dog_rest_minutes`    | entier, 0–480                |
| Repos minimum entre 2 courses d'une personne (min) | `person_rest_minutes` | entier, 0–480          |
| Format regex strict d'une puce                | `puce_format_regex`   | regex Go valide, défaut `^\d{15}$` |
| Préfixe de licence loisir FFSLC               | `ffslc_loisir_prefix` | caractère(s), défaut `L`     |

Chaque modification déclenche `report_invalidated` sur tous les événements en cours d'édition.

---

## 11. Parcours utilisateur (UX)

### 11.1 Arborescence des pages

```
/                              → Liste des événements + bouton "Nouvel événement"
/events/new                    → Formulaire de création
/events/:id                    → Page événement (onglets)
    /events/:id (onglet 1)     → Métadonnées + import XLS
    /events/:id/schedule       → Saisie des horaires des courses
    /events/:id/report         → Rapport interactif (les 12 contrôles)
    /events/:id/share          → URL publique + QR code
/public/:token                 → Rapport public (mêmes fonctionnalités sauf admin)
/referentiels/breeds           → Races catégorisées
/referentiels/biting-dogs      → Chiens mordeurs
/referentiels/consignation     → Cahier de consignation
/referentiels/licensees        → Base des licences
/referentiels/youth-categories → Codes catégories jeunes
/business-rules                → Règles métier
```

### 11.2 Séquence nominale

1. **L'utilisateur** crée un événement : saisit nom, numéro d'édition, date.
2. Il importe le fichier XLS/XLSX. Le serveur :
   - Parse le fichier
   - Stocke les inscriptions
   - Extrait les courses uniques
3. Il bascule sur l'onglet **Horaires** : formulaire avec une ligne par course extraite, input time par ligne. Pré-remplissage possible avec les horaires d'un événement précédent (bouton « Copier depuis… »).
4. Il bascule sur l'onglet **Rapport**. Les 12 contrôles s'exécutent et s'affichent dans l'ordre. Chaque ligne dispose d'une case « traité » et d'un bouton « commenter ». Les interactions sont persistées et broadcastées en WS.
5. Il génère l'URL publique (onglet **Partage**) et l'envoie aux autres contrôleurs du jour.
6. Tous les contrôleurs connectés voient les cases cochées en temps réel.
7. En fin de journée, impression PDF via le bouton « Imprimer » du navigateur (Ctrl+P).

### 11.3 Ergonomie du rapport

- **Titre** : `Nème Nom de l'événement — JJ/MM/AAAA`
- **Sommaire cliquable** en haut (ancres vers chaque section)
- **Sections repliables** (12 sections = 15 tableaux env.)
- **Compteur** par section : `X signalements, Y traités`
- **Filtre global** : « Masquer les items traités »
- **Ligne traitée** : grisée + barrée
- **Commentaire** : éditeur inline, sauvegarde au blur ou à Entrée
- **Badge d'erreur** sur les sections ayant encore des items non traités

### 11.4 Onglet Partage

```
URL publique de consultation :
  https://canicross.monserveur.fr/public/9f3b7e2a-...

[ Copier le lien ]  [ QR Code ]

⚠ Toute personne avec ce lien peut lire ET cocher les éléments du rapport.
   La modification des métadonnées, horaires et inscriptions reste réservée à cet écran.
```

---

## 12. Rapport imprimable (PDF via navigateur)

### 12.1 Feuille de style d'impression

Un fichier `print.css` appliqué via `@media print` :

- Largeur page : A4 portrait par défaut
- Police : 10 pt (12 pt titres)
- Supprime : header de navigation, boutons d'action, cases à cocher vides
- Conserve : l'état coché/commenté (case cochée rendue avec un `✓`)
- Force `page-break-before: always` avant chaque grande section (§8.1 à §8.12)
- Tableaux : zebra stripe léger, bordures fines
- Les commentaires apparaissent en italique sous la ligne concernée

### 12.2 Entête et pied de page

Via CSS `@page`:
- **Entête** : `Nom de l'événement — Date`
- **Pied** : `Page X / Y` (compteur CSS `counter(page)` / `counter(pages)`)

### 12.3 Bouton « Imprimer »

Dans le rapport, un bouton déclenche `window.print()`. L'utilisateur choisit « Enregistrer en PDF » dans sa boîte de dialogue d'impression système.

---

## 13. Structure du projet Go

```
canicross/
├── cmd/
│   └── server/
│       └── main.go                  # Entrée, flags CLI, wiring
├── internal/
│   ├── db/
│   │   ├── migrations/
│   │   │   ├── 001_initial_schema.sql
│   │   │   ├── 002_seed_business_rules.sql
│   │   │   └── 003_seed_youth_categories.sql
│   │   ├── sqlite.go                # Ouverture DB + exécution migrations
│   │   └── queries.go               # SQL helpers typés
│   ├── models/
│   │   ├── event.go
│   │   ├── inscription.go
│   │   ├── referentiels.go
│   │   └── report.go
│   ├── xlsxparser/
│   │   ├── parser.go                # Détection format + dispatch
│   │   ├── xls.go                   # Legacy OLE2
│   │   ├── xlsx.go                  # OOXML
│   │   ├── normalize.go             # Normalisations (pays, puces, dates...)
│   │   └── merge.go                 # Merge intelligent
│   ├── checks/
│   │   ├── runner.go                # Pipeline des 12 contrôles
│   │   ├── check01_old_dogs.go
│   │   ├── check02_categorized.go
│   │   ├── check03_mixed.go
│   │   ├── check04_puce_format.go
│   │   ├── check05_shared_dogs.go
│   │   ├── check06_multi_race.go
│   │   ├── check07_ffslc_loisir.go
│   │   ├── check08_non_ffslc.go
│   │   ├── check09_no_license.go
│   │   ├── check10_benjamins.go
│   │   ├── check11_minimes.go
│   │   └── check12_consignation.go
│   ├── http/
│   │   ├── server.go                # Setup chi + middlewares
│   │   ├── handlers_events.go
│   │   ├── handlers_referentiels.go
│   │   ├── handlers_rules.go
│   │   ├── handlers_report.go
│   │   ├── handlers_public.go
│   │   └── ws.go                    # Hub + upgrader
│   └── renderer/
│       └── templates.go             # html/template helpers
├── web/
│   ├── templates/
│   │   ├── layout.html
│   │   ├── index.html               # Liste événements
│   │   ├── event_import.html
│   │   ├── event_schedule.html
│   │   ├── event_report.html
│   │   ├── event_share.html
│   │   ├── public_report.html
│   │   ├── referentiels_*.html
│   │   └── business_rules.html
│   └── static/
│       ├── css/
│       │   ├── app.css
│       │   └── print.css
│       └── js/
│           ├── app.js               # Utilitaires globaux
│           ├── import.js
│           ├── schedule.js
│           ├── report.js            # Interactions rapport + WS
│           ├── referentiels.js
│           └── ws-client.js         # Wrapper WebSocket + reconnexion
├── testdata/
│   └── canicross-sample.xls         # Fichier d'exemple pour tests
├── go.mod
├── go.sum
└── Makefile
```

### 13.1 Embarquement des assets

Dans `main.go` :

```go
//go:embed web/templates/*.html
var templatesFS embed.FS

//go:embed web/static
var staticFS embed.FS

//go:embed internal/db/migrations/*.sql
var migrationsFS embed.FS
```

Le binaire final est strictement autonome : 1 exécutable + 1 fichier `canicross.db`.

### 13.2 Configuration (flags + env)

```
-addr=":8080"                  # adresse d'écoute
-db="./canicross.db"           # chemin SQLite
-base-url="http://..."         # utilisé pour construire les URLs publiques
```

---

## 14. Roadmap de développement

Découpage en 5 étapes livrables, chacune testable indépendamment.

### Étape 1 — Socle (1–2 jours)
- [ ] Projet Go initialisé, Makefile (build / run / test)
- [ ] SQLite + migrations + seed `business_rules` et `youth_categories`
- [ ] Router chi + template layout de base
- [ ] CRUD événements (création, liste, suppression)
- [ ] Page d'accueil avec liste

**Livrable** : créer et supprimer un événement vide.

### Étape 2 — Import et parsing (2 jours)
- [ ] Parser XLSX via excelize
- [ ] Parser XLS legacy via xls
- [ ] Normalisations à l'import
- [ ] Merge intelligent
- [ ] Extraction des courses + table `race_schedules`
- [ ] Page de saisie des horaires

**Livrable** : importer le fichier d'exemple, voir les 258 inscriptions en DB, saisir les horaires.

### Étape 3 — Contrôles métier 1 à 9 (3 jours)
Ceux qui ne dépendent que des inscriptions et des règles métier.
- [ ] Pipeline `checks.Runner`
- [ ] Checks 1 à 9
- [ ] Rendu HTML du rapport (lecture seule)
- [ ] Styles CSS incluant `print.css`

**Livrable** : rapport HTML imprimable reproduisant fidèlement 9/12 sections du docx d'origine.

### Étape 4 — Référentiels et contrôles 10 à 12 (3 jours)
- [ ] CRUD référentiels (races, biting, consignation, licences, youth)
- [ ] Import CSV des licences
- [ ] Contrôle #10 — benjamins avec lookup + override
- [ ] Contrôle #11 — minimes
- [ ] Contrôle #12 — consignation (4 sous-sections)
- [ ] Page règles métier

**Livrable** : rapport complet (les 12 contrôles), référentiels administrables.

### Étape 5 — Interactivité et partage (2 jours)
- [ ] Table `report_item_states` + API toggle/commentaire
- [ ] WebSocket hub + client JS
- [ ] URL publique `/public/:token` (miroir sans admin)
- [ ] Dégradation gracieuse WS
- [ ] Invalidation rapport sur modif référentiels
- [ ] Onglet Partage (lien + QR)

**Livrable v1** : application complète et prête pour le prochain événement.

### Étape 6 (optionnelle, v1.1) — Polissage
- [ ] Export CSV des signalements
- [ ] Raccourcis clavier dans le rapport
- [ ] Copie des horaires depuis un événement précédent
- [ ] Statistiques de l'événement (compte par course, par fédération, etc.)

### Étape 7 — v2 (livrée 2026-05-02)

Améliorations métier (cf. [`amelioration-plan.md`](amelioration-plan.md) Lots 1-4) :
- [x] **Lot 1** — Croisés exacts uniquement (#8) + FFSLC loisir exempté si CM (#2)
- [x] **Lot 2** — Contrôle #13 « chiens trop jeunes » (seuil `dog_min_age_months`)
- [x] **Lot 3** — Options de course `is_long_course` + `cadet_watch` ; contrôles #14 et #15
- [x] **Lot 4** — Refonte accompagnateurs (lookup en course + CM) ; contrôle #16 minimes

Sécurité (cf. `amelioration-plan.md` Lot 5) :
- [x] Schéma `users` / `sessions` / `mfa_challenges` / `audit_log` (migration 008)
- [x] Hash MDP bcrypt cost 12, sessions glissantes 12 h, cookies HttpOnly + SameSite=Lax
- [x] Rôles : `admin` (tout) / `judge` (rapports + cocher/commenter)
- [x] 2FA obligatoire pour tous : TOTP (`github.com/pquerna/otp/totp`) **et/ou**
      OTP par email (SMTP) ; au moins une méthode active
- [x] Bootstrap admin via `-admin-email` + `-admin-password-bootstrap`
- [x] Pages `/login`, `/login/2fa`, `/profile/*`, `/admin/users`, `/admin/audit`
- [x] Journal d'audit des actions sensibles (login, MFA, gestion utilisateurs)
- [x] Goroutine de purge horaire des sessions et challenges expirés
- [x] URL publique `/public/:token` reste **ouverte sans auth** (UX contrôleurs)

État actuel : v2 complète. 16 sections de rapport (15 contrôles, le §8.12
agrégeant 4 sous-sections). Auth + 2FA opérationnelles, tests verts sous
`-race`, build OK.

### Étape 8 — Cahier de consignation + RGPD (livrée 2026-05-21, voir §17)

- [x] Migration `009_consignation_link.sql` (liens RGPD sur `consignation_register` et `biting_dogs`)
- [x] Migration `010_consignation_retention.sql` (5 clés de rétention)
- [x] `xlsxparser.ParseCahierConsignation` + import filtré (`MatchIndex`)
- [x] Saisie contextuelle `POST /events/:id/inscriptions/:dossard/consigner`
- [x] Saisie libre durcie (justification + confirmation, audit)
- [x] Purge automatique daily + flag CLI `-purge-expired`
- [x] Page publique `/legal` (art. 13)
- [x] Endpoint et page admin export DPO (art. 15)

### Étape 9 (v2.x) — Durcissement production (livré 2026-05-21, voir §16.10)
- [x] Cookie `Secure: true` configurable pour TLS production (flag `-cookie-secure`)
- [x] Rate-limiting sur `/login` et `/login/2fa` (flags `-login-rpm` / `-login-burst`)
- [x] Tests unitaires des handlers auth (`internal/http/auth_test.go`)
- [x] CSP headers (`Content-Security-Policy`, `X-Frame-Options`, HSTS, Permissions-Policy)
- [x] Chiffrement au repos (LUKS) + politique de sauvegarde — documenté dans `docs/operations.md §4`
- [ ] Polissage v1.1 (Étape 6) : export CSV des signalements, raccourcis clavier, stats d'événement, copie horaires
- [ ] Auth fédérée (LDAP / OAuth) — non prévue

---

## 15. Annexes

### 15.1 Glossaire

| Terme          | Signification                                                          |
|----------------|------------------------------------------------------------------------|
| Canicross      | Course à pied avec chien relié par longe et harnais                    |
| Cani-VTT       | Même principe en VTT                                                   |
| Cani-pédicycle | Trotinette / pédicycle tracté par le chien                             |
| Canimarche     | Marche (non chronométrée ici)                                          |
| CFS / CHS etc. | Codes catégories : **C**=course / **F**=femme / **H**=homme / **S**=senior / **V1**/`V2`/`V3`=vétéran 1/2/3 / **B**=benjamin / **M**=minime / **C**=cadet / **J**=junior |
| FFSLC          | Fédération Française des Sports et Loisirs Canins                      |
| FCB-BFC        | Fédération Cynologique Belge (équivalent belge)                        |
| Licence loisir | Licence FFSLC non compétitive (préfixe `L`)                            |
| Catégorisé     | Chien soumis à la législation française sur les chiens dangereux       |
| Consignation   | Registre interne des sanctions passées                                 |

### 15.2 Codes catégories complets observés

Extraits des données : `CFS`, `CHS`, `CHV1`, `CHV2`, `CHV3`, `CFV1`, `CFV2`, `CFV3`, `CFC`, `CHC`, `CFB`, `CHB`, `CFM`, `CHM`, `CFJ`, `CHJ`, `VFS`, `VHS`, `VFV1`, `VFV2`, `VFV3`, `VHV1`, `VHV2`, `VHV3`, `VHJ`, `CPFS`, `CPHS`, `CMFS`, `CMHS`, `CMFV`, `CMHV`, `HCFA`, `HCHA`, `HCHM`, `HVFA`.

Décodage :
- **1er caractère** : `C`=Canicross, `V`=VTT, `H`=Handisport
- **2e** : `P`=Pédicycle, `M`=Marche, `F`/`H` selon cas...
- **3e+4e** : genre (F/H) + classe d'âge (S/V1/V2/V3/B/M/C/J)

Le mapping définitif sera validé via la table `youth_categories` et étendue si besoin.

### 15.3 Edge cases connus

| Cas                                      | Traitement                                              |
|------------------------------------------|---------------------------------------------------------|
| Date de naissance coureur = année seule (`1990`) | Stocker tel quel, ne pas calculer d'âge humain en v1 |
| Pays `"france"` / `"France"` / `" France "` | Normaliser à `"France"` à l'import                  |
| Téléphone avec espaces                   | Stocker brut, aucun contrôle                            |
| Email vide                               | Autorisé, pas de contrôle                               |
| Fédération NULL                          | Aucun contrôle de licence possible                      |
| Licence NULL + cert médical validé       | Autorisé (pas dans contrôle #9)                        |
| Puce coureur (col B) non vide            | Ignoré en v1 (seule la puce du chien est contrôlée)     |
| Accompagnateur = `"Non précisé"`         | Traiter comme vide pour les non-benjamins               |
| Accompagnateur pour un non-benjamin      | Ignoré                                                  |
| Dossard supprimé entre deux imports      | Soft-delete (`is_removed=1`), exclu du rapport mais conservé en DB |
| Puce identique sur 3 coureurs ou plus    | Liste toutes les paires consécutives par horaire        |
| Même personne avec 3 dossards ou plus    | Tous les écarts consécutifs contrôlés                   |

### 15.4 Exemples de tests unitaires à prévoir

- Parser XLS : fichier minimal de 3 inscriptions → 3 rows en DB
- Normalisation puce : `"756098100771592 CHE"` → `chien_puce_normalisee = "756098100771592"` + raison `"Espace + suffixe 'CHE'"`
- Check #1 : chien né le `2015-06-03`, événement `2026-04-19` → âge = `10 ans 10 mois` ✓
- Check #5 : 2 inscriptions même puce, écart 25 min, seuil 30 → `repos_ok = false`
- Check #6 : même personne, course A à 08:30 et course B à 08:30 → `status = conflit`
- Check #7 : fédération `FFSLC` + licence `L007811` → signalé
- Check #7 : fédération `FFSLC` + licence `C001678` → non signalé
- Check #7 : fédération `FCB-BFC` + licence `L1234` → non signalé (le préfixe L ne s'applique qu'à FFSLC)
- Merge intelligent : import v1 de 10 dossards, v2 avec 1 dossard supprimé et 1 ajouté → DB a 11 rows, 1 avec `is_removed=1`
- Merge intelligent : état « coché » sur dossard 42 → upload v2 conservant le dossard 42 → toujours coché

### 15.5 Questions restées ouvertes (à trancher en cours de développement)

1. **Détection des croisés** : faut-il un seuil de confiance ou signaler tout chien dont la race contient des mots-clés « incertitude » ? La solution regex proposée peut produire des faux positifs (ex: « cross pattes » pour un club). **Proposition v1** : liste de patterns blacklistés (noms de clubs connus) en complément.

2. **Gestion des homonymes** pour le contrôle #6 (double participation) : deux personnes réellement différentes portant le même nom/prénom sans licence commune seront fusionnées à tort. **Proposition v1** : ne fusionner que si licence identique OU nom+prénom+date_naissance identiques. Désambiguïsation manuelle par bouton « Ce sont deux personnes différentes ».

3. **Licences sans fédération** : dans les données, 43 inscriptions sur 258 n'ont **ni fédération ni licence** mais peuvent avoir un certificat médical. Comment les afficher ? **Proposition v1** : section dédiée `sans_federation_avec_cm` (info non bloquante) ou fusion dans §8.9.

4. **Fuzziness du lookup d'accompagnateur** : acceptons-nous `"Lefebvre Mathieu"` = `"lefebvre  mathieu"` (espaces multiples) ? Typos légères ? **Proposition v1** : normalisation simple (trim + lower + strip accents + collapse whitespace), pas de Levenshtein.

5. **Impression** : certains tableaux longs (contrôle #6 conformes, 30+ lignes) ont besoin de tests d'impression. Les `page-break` CSS peuvent casser un tableau au milieu : utiliser `thead { display: table-header-group }` pour répéter l'en-tête.

---

## 16. Sécurité (v2)

### 16.1 Modèle d'identité

- **Authentification locale** : email + mot de passe hashé bcrypt cost 12.
- **2FA obligatoire** pour tous les comptes après le 1er login. Méthodes :
  - **TOTP** : `github.com/pquerna/otp/totp`, secret 160 bits, drift ±1
    fenêtre (30 s). QR code via `rsc.io/qr`. Issuer affiché : flag
    `-app-issuer` (défaut « Open-Go-Canivet »).
  - **OTP par email** : code numérique 6 chiffres, hashé bcrypt en DB,
    durée 10 min, max 5 tentatives. SMTP via `net/smtp`.
- L'utilisateur peut activer **TOTP**, **email**, ou **les deux**. À
  chaque login, choix de la méthode si les 2 sont activées.
- Désactiver une méthode est refusé tant que l'autre n'est pas active.

### 16.2 Rôles

| Rôle    | Accès                                                            |
|---------|------------------------------------------------------------------|
| `admin` | CRUD événements, import XLS, options de course, référentiels, business rules, gestion utilisateurs, journal d'audit |
| `judge` | Lecture des événements, rapports, cocher / commenter, override accompagnateur. Pas d'accès aux référentiels, aux règles, ni à la gestion utilisateurs |

### 16.3 Routes auth

| Méthode | Route                       | Description                                  |
|---------|-----------------------------|----------------------------------------------|
| GET     | `/login`                    | Formulaire email + MDP                       |
| POST    | `/login`                    | Vérifie MDP → 302 vers `/login/2fa` ou `/profile/mfa-setup` |
| GET     | `/login/2fa`                | Saisie code 2FA (TOTP ou mail au choix)      |
| POST    | `/login/2fa`                | Vérifie le code, crée session auth           |
| POST    | `/login/2fa/send-mail`      | Génère et envoie le code mail                |
| POST    | `/logout`                   | Détruit la session                           |
| GET     | `/profile`                  | Page profil utilisateur                      |
| GET/POST| `/profile/password`         | Changer son MDP (forcé après bootstrap/reset)|
| GET     | `/profile/mfa-setup`        | Page d'activation 2FA (post 1er login)       |
| GET     | `/profile/totp/setup`       | QR code + secret TOTP                        |
| POST    | `/profile/totp/enable`      | Confirme TOTP via 1er code valide            |
| POST    | `/profile/totp/disable`     | Désactive TOTP (refusé si seul actif)        |
| GET     | `/profile/email-otp`        | Page de configuration OTP email              |
| POST    | `/profile/email-otp/send`   | Envoie un code de validation                 |
| POST    | `/profile/email-otp/enable` | Confirme OTP email                           |
| POST    | `/profile/email-otp/disable`| Désactive OTP email                          |

### 16.4 Routes admin

| Méthode | Route                                | Description                       |
|---------|--------------------------------------|-----------------------------------|
| GET     | `/admin/users`                       | Liste + création                  |
| POST    | `/admin/users`                       | Crée utilisateur (`{email, role}`) — MDP envoyé par mail |
| POST    | `/admin/users/{id}/update`           | Modifie rôle / statut             |
| POST    | `/admin/users/{id}/delete`           | Supprime (refusé si dernier admin)|
| POST    | `/admin/users/{id}/reset-password`   | Reset MDP, nouveau MDP envoyé     |
| POST    | `/admin/users/{id}/mfa-reset`        | Force reconfiguration 2FA         |
| GET     | `/admin/audit`                       | Journal d'audit (200 dernières entrées) |

### 16.5 Sessions et cookies

- **Cookie `ogc_session`** : token random 256 bits, HttpOnly, SameSite=Lax,
  durée glissante de 12 h (configurable via `-session-ttl`).
- **Cookie `ogc_mfa_challenge`** : transporte le challenge 2FA pendant le
  login (durée 10 min, supprimé après vérification).
- **Cookie `ogc_email_setup`** : challenge d'activation OTP email côté
  profil (durée 10 min).
- `Secure: true` à activer en production derrière TLS (cf. §16.10).

### 16.6 Bootstrap admin

Au démarrage, si la table `users` est vide :
- Si `-admin-email` et `-admin-password-bootstrap` sont fournis → un
  compte admin est créé avec `must_change_pwd=1` et `mfa_setup_done=0`.
  L'admin sera forcé de changer son MDP puis configurer la 2FA au 1er
  login.
- Sinon, un warning est affiché et le serveur démarre quand même
  (les URLs publiques restent accessibles).

### 16.7 Configuration SMTP

Flags CLI (ou variables d'environnement équivalentes) :

```
-smtp-host=""                   # Hôte SMTP (vide = OTP email + envoi MDP désactivés)
-smtp-port=587                  # Port (587 STARTTLS par défaut)
-smtp-user=""                   # Utilisateur (optionnel)
-smtp-pass=""                   # Mot de passe (optionnel)
-mail-from="no-reply@..."       # Adresse expéditrice (obligatoire avec -smtp-host)
```

Si SMTP non configuré, l'OTP par email est désactivée et les MDP
temporaires sont affichés dans les flash messages (mode dégradé).

### 16.8 Journal d'audit

Actions tracées dans `audit_log` :

| Action                        | Déclenchée par                                    |
|-------------------------------|---------------------------------------------------|
| `login_success`               | Authentification réussie                          |
| `login_failed`                | MDP incorrect                                     |
| `login_mfa_setup_pending`     | MDP OK mais 2FA pas encore configurée             |
| `mfa_failed`                  | Code 2FA invalide                                 |
| `mfa_email_sent`              | Code OTP email envoyé                             |
| `mfa_attempts_exhausted`      | 5 tentatives 2FA échouées                         |
| `totp_enabled` / `totp_disabled` | Activation / désactivation TOTP                |
| `email_otp_enabled` / `email_otp_disabled` | Activation / désactivation email     |
| `password_changed`            | Changement de MDP par l'utilisateur               |
| `logout`                      | Déconnexion explicite                             |
| `user_created`                | Création par un admin                             |
| `user_updated`                | Modification rôle / statut                        |
| `user_deleted`                | Suppression                                       |
| `user_password_reset`         | Reset MDP par admin                               |
| `user_mfa_reset`              | Reset 2FA par admin                               |
| `consignation_create`         | Saisie contextuelle d'une fiche depuis une inscription (§17) |
| `consignation_create_freeform`| Saisie libre hors-contexte (admin uniquement) avec justification |
| `consignation_import_preview` | Aperçu de l'import du cahier FFSLC (dry-run)      |
| `consignation_import_commit`  | Import effectif du cahier FFSLC                   |
| `consignation_purge`          | Purge automatique RGPD (user_id NULL = système)   |
| `dpo_export` / `dpo_export_ui`| Droit d'accès art. 15 — API ou page admin         |

### 16.9 Tâches périodiques

Goroutine lancée au démarrage (`Server.StartCleanup`) :
- Toutes les heures : purge des `sessions WHERE expires_at < CURRENT_TIMESTAMP`
  et des `mfa_challenges WHERE expires_at < CURRENT_TIMESTAMP`.
- Une fois par jour, et au démarrage (rattrapage de downtime) : purge RGPD du
  Cahier de consignation et du registre des chiens mordeurs selon les durées
  paramétrées (§17.5). Idempotent. `userID=0` dans l'audit log.

### 16.10 Durcissement production (livré 2026-05-21)

Voir aussi [`docs/operations.md`](../docs/operations.md) pour la procédure de
déploiement.

- ✅ Cookies `Secure` pilotés par `-cookie-secure=auto|on|off`. En `auto`,
  vrai si `r.TLS != nil` OU `X-Forwarded-Proto: https`. S'applique à
  `ogc_session`, `ogc_mfa_challenge`, `ogc_email_setup`.
- ✅ Rate-limiting token-bucket par IP sur les POST `/login`, `/login/2fa`,
  `/login/2fa/send-mail`. Configurable via `-login-rpm` (défaut 30) et
  `-login-burst` (défaut 5). Dépassement → `429 Too Many Requests` +
  `Retry-After: 60` + audit `login_rate_limited`.
- ✅ Middleware `securityHeaders` posant CSP stricte (`script-src 'self'`,
  pas de scripts inline), `X-Frame-Options: DENY`, `X-Content-Type-Options:
  nosniff`, `Referrer-Policy: strict-origin-when-cross-origin`,
  `Permissions-Policy` minimale. HSTS posé uniquement si TLS confirmé.
- ✅ Tests unitaires des handlers auth (`internal/http/auth_test.go`) :
  login bons/mauvais credentials, user inactif, flow setup MFA, 2FA TOTP
  succès / échec / exhaustion d'essais, logout serveur + client, headers
  de sécurité, modes `cookie-secure` × `X-Forwarded-Proto`, rate-limit
  par IP isolée, GET non limité.
- ☐ Chiffrement au repos du volume hébergeant `canicross.db` (LUKS sur le
  serveur, ou équivalent). Procédure dans `docs/operations.md §4`. Voir
  aussi §17.7.

---

## 17. Cahier de consignation & conformité RGPD

Cette section officialise les choix de conception du module **Cahier de
consignation** (sanctions, incivilités, chiens mordeurs). Elle a été promue
depuis l'analyse de travail `specs/cahier-consignation-rgpd.md` après
implémentation et tests. Le document source reste en place comme historique
de l'arbitrage.

### 17.1 Principe directeur (minimisation, art. 5.1.c RGPD)

> **Une personne qui ne participe pas à une course enregistrée dans le
> logiciel ne doit pas être enregistrée.**

Toutes les écritures dans `consignation_register` et `biting_dogs` sont
conditionnées par l'existence d'une `inscriptions(event_id, dossard)`
correspondante. Le serveur résout systématiquement la liaison ; le client
ne fournit jamais directement un nom libre.

Une exception encadrée existe (§17.4) pour les cas hors compétition, sous
contrôle admin + justification + audit log.

### 17.2 Schéma — migration `009_consignation_link.sql`

Colonnes ajoutées pour lier chaque fiche à son contexte d'origine :

`consignation_register` :
- `event_id_origin TEXT REFERENCES events(id) ON DELETE SET NULL`
- `inscription_id_origin INTEGER REFERENCES inscriptions(id) ON DELETE SET NULL`
- `auteur_user_id INTEGER REFERENCES users(id) ON DELETE SET NULL`
- `chien_nom TEXT`
- `chien_puce_normalisee TEXT`

`biting_dogs` :
- `proprietaire_nom`, `proprietaire_prenom`, `proprietaire_licence TEXT`
- `event_id_origin`, `inscription_id_origin`, `auteur_user_id` (FK identiques)

`ON DELETE SET NULL` plutôt que `CASCADE` : si l'événement d'origine est
purgé, la sanction subsiste (intégrité sportive), mais le contexte est perdu.

### 17.3 Saisie contextuelle (filière nominale)

Route : `GET/POST /events/:id/inscriptions/:dossard/consigner` (admin + judge).

Le serveur résout `(event_id, dossard) → Inscription` via
`InscriptionStore.GetByDossard` ; impossible de fournir un nom libre. Le
formulaire affiche un récap en lecture seule (nom, prénom, licence, club,
course, chien) et collecte uniquement la sévérité, la nature et les notes.

Triggers UI :
- Colonne **« ⚠ Consigner »** dans le tableau JS de `/events/:id/inscriptions`
  (visible par défaut, masquable via le sélecteur de colonnes).
- Lien ⚠ dans la cellule « Traité » de chaque ligne du rapport dont
  l'`item_key` correspond à un dossard numérique (FuncMap `isDossard`).

Audit : `consignation_create`.

### 17.4 Saisie libre (exception encadrée)

Route : `POST /referentiels/consignation` — **admin uniquement**.

Conservée pour les cas hors compétition (incident impliquant un tiers non
inscrit, témoin externe, etc.). Verrous :
- Formulaire **replié par défaut** dans `ref_consignation.html`.
- Bandeau d'avertissement RGPD renvoyant vers la filière contextuelle.
- Case `confirm_bypass` requise (côté serveur aussi).
- Champ `justification` obligatoire stocké dans l'audit log (pas dans la fiche).
- Audit : `consignation_create_freeform` avec la justification complète.
- La fiche est créée sans `event_id_origin` ; une requête
  `SELECT * FROM consignation_register WHERE event_id_origin IS NULL`
  liste toutes les saisies hors-contexte pour audit ponctuel.

### 17.5 Durées de conservation et purge automatique

Migration `010_consignation_retention.sql` seed `business_rules` :

| Clé                                            | Défaut | Champ ciblé                            |
|------------------------------------------------|-------:|----------------------------------------|
| `consignation_retention_rappel_months`         |     12 | `severite='rappel'`                    |
| `consignation_retention_avertissement_months`  |     24 | `severite='avertissement'`             |
| `consignation_retention_dsq_months`            |     36 | `severite='dsq'`                       |
| `consignation_retention_incivilite_months`     |     36 | `severite IN ('incivilite','violence','refus_controle')` |
| `biting_dogs_retention_months`                 |     60 | `biting_dogs.date_constat`             |

Les valeurs sont éditables via `/business-rules` ; toute modification est
auditée. Implémentation :

- `ConsignationStore.PurgeExpired(map[severite]months)` et
  `BitingDogStore.PurgeExpired(months)` suppriment les lignes dont
  `date(date_fait, '+N months') < date('now')`. Les sévérités absentes de la
  map sont ignorées (sécurité : pas de purge accidentelle si une règle
  manque). Les fiches **sans `date_fait`** sont conservées et doivent être
  purgées manuellement.
- `Server.RunPurgeExpired()` orchestre la lecture des règles, l'appel aux
  deux stores, et l'audit log `consignation_purge` (incluant la config
  appliquée — preuve de la politique au temps T).
- Déclenchement : ticker daily intégré à `StartCleanup`, plus un passage au
  démarrage (rattrapage). Mode batch : flag CLI `-purge-expired` (run once
  puis exit 0, pour cron externe).

### 17.6 Droits des personnes

| Droit              | Mise en œuvre |
|--------------------|---------------|
| Information art. 13| Page publique `/legal` (template `legal.html`, layout_blank) accessible sans authentification. Lien permanent dans le footer. |
| Accès art. 15      | Endpoint admin `GET /api/dpo/export?licence=…` ou `?nom=…&prenom=…` (JSON). Page UI `/admin/dpo-export`. Agrège : inscriptions directes, apparitions comme accompagnateur (substring), `consignation_register`, `biting_dogs`. Audit `dpo_export` / `dpo_export_ui`. |
| Rectification art. 16 | Édition par admin via `/referentiels/consignation`, tracée. |
| Effacement art. 17 | Automatique via §17.5 ; sur demande, arbitrage par l'admin. |
| Opposition art. 21 | Documenté dans `/legal` ; traitement hors logiciel. |

Limite connue : la comparaison de l'export DPO est `LOWER()`-only (SQLite
sans collation Unicode native), donc sensible aux diacritiques. La page UI
et le JSON émettent une note à ce sujet.

### 17.7 Import du cahier FFSLC (filtré par participation)

Le fichier `specs/Cahier_consignation_260430.xlsx` (~1500 lignes) **n'est
pas ingéré en masse**. La décision §9.1 du document d'analyse de travail a
été amendée en faveur d'un **import filtré** : pour chaque ligne du XLSX,
le serveur tente un match contre `inscriptions` via
`InscriptionStore.BuildMatchIndex` (priorité : licence > nom+prénom > puce
du chien). Les lignes sans match sont comptées puis jetées (jamais
persistées). Conforme §17.1.

Route : `POST /referentiels/consignation/import` (admin), checkbox
**« Aperçu seul »** cochée par défaut. Onglets traités :
- `ConsPen_all_pénalités` → `consignation_register` (severité mappée).
- `Suivi_pénalités_chiens_mordeurs` → `biting_dogs` (ignore les fiches sans
  puce à 15 chiffres).
- `Suivi_incivilités_maltraitances` → `consignation_register` avec
  `severite ∈ {incivilite, violence, refus_controle}`.

Le volet disciplinaire FFSLC (colonnes K/L/M de l'onglet 3 et J/K/L de
l'onglet 4) est volontairement exclu : il relève de la fédération, pas du
club organisateur.

L'onglet `Suivi_accompagnements` n'alimente **aucune nouvelle table** : la
donnée est déjà couverte par `accompagnateur_overrides` (lié `ON DELETE
CASCADE` à `events`) et purgée avec l'événement.

### 17.8 Sécurité (compléments §16)

- Le journal d'audit étendu (§16.8) couvre toutes les actions du module.
- La page publique `/public/:token` ne révèle jamais les détails du Cahier
  de consignation — seul le **fait** qu'une alerte existe est affiché.
- **À documenter pour le déploiement** : chiffrement au repos (LUKS sur le
  volume hôte), politique de sauvegarde chiffrée alignée sur §17.5. Hors
  périmètre code.

---

**Fin du document.**
