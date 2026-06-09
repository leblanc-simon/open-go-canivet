INSERT INTO business_rules (key, value, description) VALUES
    ('dog_min_age_years',   '10',        'Âge minimum (inclus) pour signaler un chien comme âgé'),
    ('dog_rest_minutes',    '30',        'Repos minimum entre 2 courses pour un même chien (minutes)'),
    ('person_rest_minutes', '60',        'Repos minimum entre 2 courses pour une même personne (minutes)'),
    ('puce_format_regex',   '^\d{15}$',  'Format strict attendu pour une puce valide'),
    ('ffslc_loisir_prefix', 'L',         'Préfixe de licence loisir FFSLC (interdit en compétition)');
