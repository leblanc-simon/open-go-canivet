-- 011_temp_dossards.sql
-- Dossards provisoires : certains exports du prestataire d'inscription
-- livrent la colonne Dossard vide (numérotation faite après clôture). Pour
-- pouvoir quand même importer et produire le rapport, un numéro provisoire est
-- attribué. Il doit être STABLE d'un import à l'autre, sinon les cases cochées
-- et commentaires (report_item_states.item_key, indexé sur le dossard) sautent
-- au ré-upload : l'association identité → dossard est donc persistée ici.

ALTER TABLE inscriptions ADD COLUMN dossard_temporaire INTEGER NOT NULL DEFAULT 0;

CREATE TABLE temp_dossards (
    event_id     TEXT    NOT NULL REFERENCES events(id) ON DELETE CASCADE,
    identity_key TEXT    NOT NULL,
    dossard      INTEGER NOT NULL,
    created_at   DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (event_id, identity_key)
);

CREATE UNIQUE INDEX idx_temp_dossards_num ON temp_dossards(event_id, dossard);

INSERT INTO business_rules (key, value, description) VALUES
    ('temp_dossard_start', '9001', 'Premier numéro attribué aux dossards provisoires (import sans colonne Dossard)');
