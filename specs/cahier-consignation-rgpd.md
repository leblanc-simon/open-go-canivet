# Module « Cahier de consignation » — Analyse RGPD

> **Statut : promu en §17 de [`specs/analyse.md`](analyse.md#17-cahier-de-consignation--conformité-rgpd) le 2026-05-21.**
> Ce document reste en place comme historique de l'arbitrage initial : il
> contient le détail colonne-par-colonne de l'analyse du fichier source
> `Cahier_consignation_260430.xlsx` et les 7 décisions §9 telles qu'elles
> ont été proposées avant validation. Pour les règles **opposables aux PR
> futurs**, se référer à §17 de `analyse.md`.
>
> Source d'analyse : `specs/Cahier_consignation_260430.xlsx`.
> Rédigé le 2026-05-03.

## 0. Décisions finales (résumé)

- **§9.1 amendée** : import du XLSX **filtré par participation** (§17.7 d'analyse.md).
- §9.2-7 : adoptées telles quelles ; voir §17.3-7 d'analyse.md pour la mise en œuvre.

## 1. Ce que contient le fichier `Cahier_consignation_260430.xlsx`

5 onglets (lignes utiles hors entête) :

| # | Onglet | Lignes | Rôle apparent |
|---|---|---:|---|
| 1 | `ConsPen_all_pénalités` | **1366** | Cahier national des pénalités (rappels, avertissements, DSQ) |
| 2 | `notes` (caché) | 62 | Liste des intitulés de courses (auto-saisie Excel, pas de PII) |
| 3 | `Suivi_pénalités_chiens_mordeurs` | 132 | Fiches chiens agressifs + volet disciplinaire FFSLC |
| 4 | `Suivi_incivilités_maltraitances` | 31 | Fiches comportement humain + volet disciplinaire FFSLC |
| 5 | `Suivi_accompagnements` | 80 | Listing des accompagnements (handler en course) |

Colonnes effectivement présentes :

**Onglet 1 — `ConsPen_all_pénalités`** (13 col.)
`Date course | Nom course | Région FFSLC | Nom juge principal | Organisateur | NOM PRENOM | Licence FSLC | Nom chien | Puce chien | Occurrence | Pénalité | Commentaire | (vide)`

**Onglet 3 — `Suivi_pénalités_chiens_mordeurs`** (13 col.)
`Date constat | Nom Prénom | Discipline | Licence | Puce | Pénalité | Chien | N° puce | Commentaires | Date décision = courrier | Décision 1ʳᵉ instance / Sanction | Décision 2ⁿᵈᵉ instance / Date+Sanction | (vide)`

**Onglet 4 — `Suivi_incivilités_maltraitances`** (12 col.)
Quasi identique à l'onglet 3 sans la colonne `Discipline`.

**Onglet 5 — `Suivi_accompagnements`** (14 col.)
`Date course | Nom course | Région | Juge principal | Organisateur | Nom Prénom | Licence | Nom chien | Puce chien | Commentaires | Type accompagnement | T/R/D | Accompagnant | Handler`

---

## 2. Cartographie avec l'existant en DB

| Onglet XLSX | Table existante | Couverture |
|---|---|---|
| 1 — Pénalités | `consignation_register` (migration 001) | **partielle** : il manque `chien_nom`, `chien_puce`, lien `event_id`, lien juge |
| 3 — Chiens mordeurs | `biting_dogs` (001) | **partielle** : volet disciplinaire FFSLC absent (et c'est tant mieux, voir §4) |
| 4 — Incivilités | `consignation_register` avec `severite IN ('incivilite','violence','refus_controle')` | **partielle** |
| 5 — Accompagnements | `accompagnateur_overrides` (001, lié à `event_id` avec `ON DELETE CASCADE`) | suffisant pour l'usage métier ; **rien à faire** |

Les contrôles métier #12 (consignation, 4 sous-sections), #17 (chiens mordeurs), #18 (incivilités), #19 (alertes cumulatives) sont **déjà spécifiés** dans `specs/analyse.md` §8.12. La question RGPD porte donc sur **comment alimenter ces tables sans ingérer en bloc le XLSX**.

---

## 3. Principe directeur RGPD

> *« Une personne dans le XLS qui ne participe pas à une course enregistrée dans le logiciel ne doit pas être enregistrée. »*

Conséquences directes pour le module Cahier de consignation :

1. **Pas d'import de masse du XLSX** comme historique global. Les 1366 lignes du fichier ne deviennent pas un référentiel partagé.
2. **Toute écriture dans le registre est conditionnée** à l'existence d'une `inscriptions(event_id, dossard)` correspondante au moment de l'écriture.
3. **Saisie via le rapport** : la création d'une fiche se fait depuis la ligne d'inscription (bouton « Consigner » sur le rapport interactif), jamais via une interface globale qui accepterait des noms libres.
4. **Cross-référencement entre événements** : autorisé (c'est l'intérêt du registre — détecter un récidiviste qui revient sur un autre canicross). La condition « avoir couru chez nous » est validée **à l'insertion**, et chaque entrée garde le lien `event_id` d'origine. Une nouvelle inscription d'une personne déjà fichée déclenchera le contrôle #12 sans création de ligne supplémentaire.

C'est ce principe qui transforme les tables existantes (qui, telles quelles, autoriseraient n'importe quelle saisie libre) en un traitement **conforme à la minimisation (art. 5.1.c RGPD)**.

---

## 4. Minimisation, colonne par colonne

### 4.1 Onglet 1 (Pénalités) → `consignation_register` (refondue)

| Colonne XLSX | À conserver ? | Justification / cible |
|---|:---:|---|
| Date course | non (déduit) | présent dans `events.date` via `event_id` |
| Nom course | non (déduit) | présent dans `events.title` |
| Région FFSLC | non (déduit) | déductible de l'événement |
| Nom juge principal | **partiel** | stocker `auteur_constat_user_id` (FK `users`, traçabilité auteur) au lieu du nom libre |
| Organisateur | non (déduit) | `events.organizer` |
| NOM PRENOM | **oui** | clé de match cross-événement (impossible à pseudonymiser) |
| Licence FFSLC | **oui** | clé alternative plus stable que (nom, prénom) |
| Nom chien | **oui** *si* la pénalité concerne le chien | sinon NULL |
| Puce chien | **oui** *si* la pénalité concerne le chien | clé pour le contrôle #17 |
| Occurrence | **non** | se reconstruit en `COUNT(*)` ; le stocker dérive l'état réel |
| Pénalité (texte libre actuel) | **oui mais discrétisé** | mapper vers `severite ∈ {rappel, avertissement, dsq, incivilite, violence, refus_controle}` + `nature` (texte court) |
| Commentaire | **oui** mais limité | champ `notes` libre, longueur max 1 000 car. ; pas de DCP étrangère (pas de mention d'enfants tiers, etc.) — à rappeler dans l'UI |

**À NE JAMAIS stocker** : adresse, téléphone, e-mail, date de naissance, certificat médical (le logiciel ne stocke que des booléens issus du parsing XLS d'inscription, pas le PDF). Ce sont les principes déjà en place — confirmer qu'ils restent dans le module nouveau.

### 4.2 Onglet 3 (Chiens mordeurs) → `biting_dogs` (refondue)

| Colonne XLSX | À conserver ? | Cible |
|---|:---:|---|
| Date constat | oui | `date_constat` |
| Nom Prénom | oui | `proprietaire_nom`, `proprietaire_prenom` (au lieu d'un texte libre `proprietaire`) |
| Discipline | non | déductible de la course/inscription d'origine |
| Licence | oui | `proprietaire_licence` (clé) |
| Puce (chien) | oui | `chien_puce_normalisee` (clé unique) |
| Pénalité | oui | `severite` + `nature` |
| Chien (nom) | oui | `chien_nom` |
| Commentaires | oui | `notes` |
| Date de la décision (= courrier) | **NON** | hors périmètre — relève de la FFSLC, pas du club organisateur |
| Décision disciplinaire 1ʳᵉ instance | **NON** | idem |
| Décision disciplinaire 2ⁿᵈᵉ instance | **NON** | idem |

**Recommandation forte** : ne pas mêler suivi disciplinaire FFSLC et registre opérationnel club. Bases légales différentes, durées de conservation différentes, responsable de traitement différent (FFSLC). Si un juge a besoin de cette info pendant une course, qu'il consulte la FFSLC, le logiciel ne la duplique pas.

### 4.3 Onglet 4 (Incivilités) → `consignation_register` avec `severite ∈ {incivilite, violence, refus_controle}`

Pas de table dédiée. Mêmes règles que §4.1, même rejet du volet disciplinaire que §4.2.

### 4.4 Onglet 5 (Accompagnements) → **AUCUNE NOUVELLE TABLE**

L'onglet liste qui a accompagné qui sur quelle course. Cette donnée a un intérêt **opérationnel de l'événement** (contrôles #10, #11, #16) déjà couvert par `accompagnateur_overrides(event_id, dossard, …)` lié en `ON DELETE CASCADE` à `events`. Pas d'intérêt légitime à conserver un registre national des accompagnements après la course → **purge automatique avec l'événement**.

Si une fédération demande un export administratif, le générer **à l'instant T** depuis l'événement et ne pas le mémoriser dans la DB.

---

## 5. Schéma cible proposé (migration `009_consignation_link.sql`)

```sql
-- Lien fort vers l'événement et l'inscription d'origine.
-- Garantit qu'aucune ligne ne peut exister sans participation.
ALTER TABLE consignation_register ADD COLUMN event_id_origin TEXT
    REFERENCES events(id) ON DELETE SET NULL;
ALTER TABLE consignation_register ADD COLUMN inscription_id_origin INTEGER
    REFERENCES inscriptions(id) ON DELETE SET NULL;
ALTER TABLE consignation_register ADD COLUMN auteur_user_id INTEGER
    REFERENCES users(id) ON DELETE SET NULL;
ALTER TABLE consignation_register ADD COLUMN chien_nom TEXT;
ALTER TABLE consignation_register ADD COLUMN chien_puce_normalisee TEXT;

CREATE INDEX idx_consignation_event ON consignation_register(event_id_origin);
CREATE INDEX idx_consignation_puce  ON consignation_register(chien_puce_normalisee);

-- Idem pour biting_dogs : on remplace `proprietaire` (texte libre) par
-- des champs structurés et un lien vers l'inscription d'origine.
ALTER TABLE biting_dogs ADD COLUMN proprietaire_nom TEXT;
ALTER TABLE biting_dogs ADD COLUMN proprietaire_prenom TEXT;
ALTER TABLE biting_dogs ADD COLUMN proprietaire_licence TEXT;
ALTER TABLE biting_dogs ADD COLUMN event_id_origin TEXT
    REFERENCES events(id) ON DELETE SET NULL;
ALTER TABLE biting_dogs ADD COLUMN inscription_id_origin INTEGER
    REFERENCES inscriptions(id) ON DELETE SET NULL;
ALTER TABLE biting_dogs ADD COLUMN auteur_user_id INTEGER
    REFERENCES users(id) ON DELETE SET NULL;

-- Le champ `proprietaire` (texte libre) est conservé comme deprecated
-- mais ne doit plus être renseigné par l'UI.
```

`ON DELETE SET NULL` plutôt que `CASCADE` : si l'événement d'origine est purgé, on garde la fiche de consignation (la sanction ne disparaît pas avec l'historique de la course) — mais on perd la traçabilité du contexte, ce qui est le bon arbitrage RGPD/sécurité.

**Garde-fou applicatif** : à l'insertion (POST), le handler vérifie qu'au moins UNE des deux conditions est vraie :
- `event_id_origin` correspond à un événement et `(nom, prenom)` ou `licence` apparaît dans `inscriptions WHERE event_id = ?`,
- ou `chien_puce_normalisee` apparaît dans `inscriptions.chien_puce_normalisee` pour ce même `event_id_origin`.

Sinon, refus 422 « impossible de consigner une personne hors course ».

---

## 6. Durée de conservation (à mettre dans `business_rules`)

| Donnée | Clé | Valeur par défaut | Source |
|---|---|---:|---|
| Rappel au règlement | `consignation_retention_rappel_months` | 12 | proposition (sanctions mineures) |
| Avertissement | `consignation_retention_avertissement_months` | 24 | RGPD : durée nécessaire à la finalité |
| DSQ | `consignation_retention_dsq_months` | 36 | |
| Incivilité / violence / refus | `consignation_retention_incivilite_months` | 36 | |
| Chien mordeur | `biting_dogs_retention_months` | 60 | sécurité publique |

Une commande CLI `canicross --purge-expired` (ou tâche planifiée) supprime les lignes telles que `date_fait + retention < now()`. Idempotente, journalisée dans l'audit log.

---

## 7. Droits des personnes (art. 15-22) — à implémenter ou documenter

| Droit | Mise en œuvre |
|---|---|
| Information (art. 13) | Page `/legal` statique listant les finalités, base légale (intérêt légitime art. 6.1.f), destinataires (juges du club + admin), durées, droits, contact DPO |
| Accès (art. 15) | Endpoint admin `GET /api/dpo/export?licence=…` (ou `?nom=…&prenom=…`) qui agrège `inscriptions` + `consignation_register` + `biting_dogs` au format JSON |
| Rectification (art. 16) | Édition des lignes du registre par un admin, audit log obligatoire |
| Effacement (art. 17) | Automatique via §6 ; sur demande, refusable tant que la finalité (sécurité, intégrité sportive) reste active — à arbitrer par l'admin avec trace |
| Opposition (art. 21) | À traiter au cas par cas hors logiciel ; documenter dans `/legal` |

L'export DPO doit également inclure les lignes où la personne apparaît **comme accompagnateur** dans une autre inscription.

---

## 8. Sécurité du traitement (art. 32) — état et écarts

| Mesure | État |
|---|---|
| Authentification | ✅ login + bcrypt cost 12 |
| MFA obligatoire | ✅ TOTP/email |
| Rôles | ✅ `admin` / `judge` |
| Audit log | ✅ existe ; à étendre aux écritures `consignation_register` et `biting_dogs` |
| URL publique sans PII de consignation | ⚠️ vérifier que `/public/:token` n'expose pas les noms du registre — seulement le **fait** qu'une alerte existe |
| Chiffrement au repos | ❌ SQLite non chiffré ; recommander LUKS sur le volume hôte (à documenter dans le README de déploiement) |
| Sauvegardes | ❌ documenter politique : chiffrées, rétention alignée sur §6 |

**Point d'attention sur `/public/:token`** : les contrôleurs du jour voient le rapport sans authentification. Il faut s'assurer que les sections « Cahier de consignation » sur la page publique :
- masquent le détail des faits anciens (ne montrer que « antécédent : oui/non » + date la plus récente),
- n'affichent **jamais** la licence d'une personne pour laquelle l'inscription du jour a un statut « accompagnateur » découvert par lookup (cas où la personne n'a pas signé d'inscription elle-même).

À spécifier explicitement dans une §16.X de `analyse.md`.

---

## 9. Récap des décisions à valider

1. **Pas d'importeur XLSX en masse** pour ce fichier → confirmer.
2. **Saisie uniquement contextuelle** (depuis le rapport, sur une ligne d'inscription) avec garde-fou applicatif décrit en §5.
3. **Volet disciplinaire FFSLC exclu** (onglets 3 et 4) → confirmer.
4. **Pas de table accompagnements globale** → réutiliser `accompagnateur_overrides`.
5. **Migration `009_consignation_link.sql`** comme proposée en §5.
6. **Durées de conservation paramétrées** dans `business_rules` (§6) + commande de purge.
7. **Page `/legal` + endpoint export DPO + audit log élargi** (§7-8).

Une fois ces 7 points validés : écrire la migration `009`, la commande de purge, et promouvoir ce document en §17 de `specs/analyse.md` pour le rendre opposable aux PRs futurs.
