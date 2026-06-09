-- ============================================================
-- ÉVÉNEMENTS
-- ============================================================
CREATE TABLE events (
    id              TEXT PRIMARY KEY,
    public_token    TEXT UNIQUE NOT NULL,
    name            TEXT NOT NULL,
    edition_number  INTEGER,
    event_date      DATE NOT NULL,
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
    race_code       TEXT NOT NULL,
    race_label      TEXT NOT NULL,
    race_label_full TEXT NOT NULL,
    start_time      TEXT,
    position        INTEGER NOT NULL DEFAULT 0,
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
    genre                       TEXT,
    course_raw                  TEXT,
    course_code                 TEXT,
    date_naissance              TEXT,
    categorie                   TEXT,
    categorie_handisport        TEXT,
    chien_nom                   TEXT,
    chien_race                  TEXT,
    chien_puce                  TEXT,
    chien_puce_normalisee       TEXT,
    chien_date_naissance        TEXT,
    chien_sexe                  TEXT,
    club                        TEXT,
    region                      TEXT,
    regle                       INTEGER DEFAULT 0,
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
    accompagnateur              TEXT,
    date_inscription            DATETIME,
    first_imported_at           DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    last_imported_at            DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    is_removed                  INTEGER DEFAULT 0,
    UNIQUE(event_id, dossard)
);

CREATE INDEX idx_inscriptions_event ON inscriptions(event_id);
CREATE INDEX idx_inscriptions_puce_chien ON inscriptions(event_id, chien_puce_normalisee);
CREATE INDEX idx_inscriptions_person ON inscriptions(event_id, nom, prenom);

-- ============================================================
-- RÉFÉRENTIELS GLOBAUX
-- ============================================================
CREATE TABLE categorized_breeds (
    id                  INTEGER PRIMARY KEY AUTOINCREMENT,
    breed_pattern       TEXT NOT NULL UNIQUE,
    category            TEXT NOT NULL,
    categorization_text TEXT,
    notes               TEXT,
    created_at          DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE consignation_register (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    nom         TEXT NOT NULL,
    prenom      TEXT NOT NULL,
    licence     TEXT,
    date_fait   DATE,
    severite    TEXT NOT NULL,
    nature      TEXT NOT NULL,
    evenement   TEXT,
    notes       TEXT,
    created_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_consignation_person ON consignation_register(nom, prenom);
CREATE INDEX idx_consignation_licence ON consignation_register(licence);

CREATE TABLE biting_dogs (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    chien_puce    TEXT NOT NULL UNIQUE,
    chien_nom     TEXT,
    proprietaire  TEXT,
    date_constat  DATE,
    penalite      TEXT,
    notes         TEXT,
    created_at    DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_biting_dogs_puce ON biting_dogs(chien_puce);

CREATE TABLE known_licensees (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    nom         TEXT NOT NULL,
    prenom      TEXT NOT NULL,
    licence     TEXT NOT NULL,
    federation  TEXT NOT NULL DEFAULT 'FFSLC',
    statut      TEXT NOT NULL DEFAULT 'competition',
    UNIQUE(nom, prenom, licence)
);

CREATE INDEX idx_licensees_person ON known_licensees(nom, prenom);

CREATE TABLE youth_categories (
    code    TEXT PRIMARY KEY,
    type    TEXT NOT NULL,
    gender  TEXT NOT NULL
);

CREATE TABLE business_rules (
    key         TEXT PRIMARY KEY,
    value       TEXT NOT NULL,
    description TEXT,
    updated_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- ============================================================
-- INTERACTIONS SUR LE RAPPORT
-- ============================================================
CREATE TABLE report_item_states (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    event_id    TEXT NOT NULL REFERENCES events(id) ON DELETE CASCADE,
    check_type  TEXT NOT NULL,
    item_key    TEXT NOT NULL,
    checked     INTEGER NOT NULL DEFAULT 0,
    comment     TEXT,
    updated_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_by  TEXT,
    UNIQUE(event_id, check_type, item_key)
);

CREATE INDEX idx_report_states_event ON report_item_states(event_id);

CREATE TABLE accompagnateur_overrides (
    id              INTEGER PRIMARY KEY AUTOINCREMENT,
    event_id        TEXT NOT NULL REFERENCES events(id) ON DELETE CASCADE,
    dossard         INTEGER NOT NULL,
    licence_manual  TEXT,
    federation      TEXT,
    statut          TEXT,
    updated_at      DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(event_id, dossard)
);
