-- 009_consignation_link.sql
-- Préparation du module Cahier de consignation (cf. specs/cahier-consignation-rgpd.md).
-- Lien fort vers (event, inscription, auteur) pour garantir le principe de
-- minimisation RGPD : aucune ligne ne peut concerner une personne n'ayant pas
-- couru chez nous. Le garde-fou applicatif (handler d'import) refuse
-- l'insertion si aucun event_id_origin n'est résolu.

ALTER TABLE consignation_register ADD COLUMN event_id_origin TEXT
    REFERENCES events(id) ON DELETE SET NULL;
ALTER TABLE consignation_register ADD COLUMN inscription_id_origin INTEGER
    REFERENCES inscriptions(id) ON DELETE SET NULL;
ALTER TABLE consignation_register ADD COLUMN auteur_user_id INTEGER
    REFERENCES users(id) ON DELETE SET NULL;
ALTER TABLE consignation_register ADD COLUMN chien_nom TEXT;
ALTER TABLE consignation_register ADD COLUMN chien_puce_normalisee TEXT;

CREATE INDEX IF NOT EXISTS idx_consignation_event ON consignation_register(event_id_origin);
CREATE INDEX IF NOT EXISTS idx_consignation_puce  ON consignation_register(chien_puce_normalisee);

ALTER TABLE biting_dogs ADD COLUMN proprietaire_nom TEXT;
ALTER TABLE biting_dogs ADD COLUMN proprietaire_prenom TEXT;
ALTER TABLE biting_dogs ADD COLUMN proprietaire_licence TEXT;
ALTER TABLE biting_dogs ADD COLUMN event_id_origin TEXT
    REFERENCES events(id) ON DELETE SET NULL;
ALTER TABLE biting_dogs ADD COLUMN inscription_id_origin INTEGER
    REFERENCES inscriptions(id) ON DELETE SET NULL;
ALTER TABLE biting_dogs ADD COLUMN auteur_user_id INTEGER
    REFERENCES users(id) ON DELETE SET NULL;

CREATE INDEX IF NOT EXISTS idx_biting_dogs_event ON biting_dogs(event_id_origin);
