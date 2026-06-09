-- 010_consignation_retention.sql
-- Durées de conservation paramétrables pour le Cahier de consignation et le
-- registre des chiens mordeurs (cf. specs/cahier-consignation-rgpd.md §6).
-- Les valeurs sont en mois. La purge applicative supprime toute fiche dont
-- date_fait + retention_months < now().

INSERT INTO business_rules (key, value, description) VALUES
    ('consignation_retention_rappel_months',        '12', 'Rétention RGPD : rappel au règlement (mois)'),
    ('consignation_retention_avertissement_months', '24', 'Rétention RGPD : avertissement (mois)'),
    ('consignation_retention_dsq_months',           '36', 'Rétention RGPD : disqualification (mois)'),
    ('consignation_retention_incivilite_months',    '36', 'Rétention RGPD : incivilité / violence / refus de contrôle (mois)'),
    ('biting_dogs_retention_months',                '60', 'Rétention RGPD : chien mordeur (mois) — durée plus longue (sécurité publique)');
