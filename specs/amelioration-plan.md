# Plan détaillé des améliorations

**Version** : 2.0 — **Tous les lots livrés (2026-05-02)**
**Date** : 2026-05-02
**Source** : [`amelioration.md`](amelioration.md)
**Doc de référence** : [`analyse.md`](analyse.md)

Ce document a servi à détailler les 8 améliorations demandées, leur impact
technique sur le code existant, les migrations DB nécessaires et l'ordre
d'implémentation. **Statut au 2026-05-02 : tout est livré, tests verts sous
`-race`, build OK, flux auth + 2FA testés end-to-end.** Voir aussi §16
de [`analyse.md`](analyse.md) pour la documentation de référence
post-livraison.

---

## Vue d'ensemble

| # | Titre | Type | Effort | Lot | Statut |
|---|-------|------|--------|-----|--------|
| 8 | Croisés : `croisé`, `croise` ou `X` seul uniquement | Modif check existant | XS | Lot 1 | ✅ Livré |
| 2 | Loisir FFSLC : exempter si CM fourni | Modif check existant | S | Lot 1 | ✅ Livré |
| 4 | Pas de licence validée + pas de CM | Déjà couvert (check #9) | — | — | ✅ Acquis |
| 3 | Chiens trop jeunes (< X mois) | Nouveau check | M | Lot 2 | ✅ Livré |
| 5 | Option « longue course » + doublon | Schema + check | M | Lot 3 | ✅ Livré |
| 7 | Option « surveillance cadet » + listing | Schema + check | M | Lot 3 | ✅ Livré |
| 6 | Benjamins/Minimes : accompagnateur en course | Refonte check 10 + extension | L | Lot 4 | ✅ Livré |
| 1 | Auth login/MDP + 2FA + gestion utilisateurs | Étape 7 roadmap | XL | Lot 5 (v2) | ✅ Livré |

Lots prévus :
- **Lot 1** (¼ j) : 2 ajustements de checks existants (#8 + #2), sans migration
- **Lot 2** (1 j) : nouveau contrôle « chiens trop jeunes » (#3)
- **Lot 3** (1,5 j) : options de course (longue + cadet-watch) + checks associés (#5 + #7)
- **Lot 4** (1,5–2 j) : refonte accompagnateurs benjamins + extension minimes (#6)
- **Lot 5** (5+ j, v2) : sécurité complète (#1)

> **Amélioration #4** : l'utilisateur a confirmé le 2026-05-02 que
> « absence de licence = licence non validée » — la règle existante du
> check `no_license_no_medical` (`internal/checks/check09_no_license.go`)
> couvre intégralement le besoin. **Aucun développement requis.**

---

## Lot 1 — Ajustements rapides

Ce lot touche 2 fonctions de check existantes (#8 et #2) et n'introduit
aucune migration de schéma. L'amélioration #4 est déjà couverte par le
check `no_license_no_medical`. Tests unitaires obligatoires pour chaque
modification.

### Amélioration #8 — Croisés : `croisé` / `croise` / `X` seul uniquement

**Règle** : ne signaler la ligne que si `chien_race`, après normalisation
(strip accents + lowercase + trim + collapse whitespace), vaut **exactement** :
- `croise` (forme sans accent)
- `croise` (cas où la saisie XLS contenait `croisé` → `StripAccents` la transforme en `croise`)
- `x`

Toute valeur additionnelle (« croisé husky », « x berger », « cross pattes »…)
n'est **pas** signalée.

**Fichier** : `internal/checks/check03_mixed.go`

**Modifications précises** :

```go
// Remplacer la regex existante :
//   var mixedRe = regexp.MustCompile(`\b(crois[eé]|mixed)\b|^x `)
// par un set de valeurs exactes (StripAccents lowercase + retire les accents).

var mixedExact = map[string]struct{}{
    "croise": {},
    "x":      {},
}

func (CheckMixedBreeds) Run(ctx *Context) []*Section {
    section := &Section{
        CheckType: TypeMixedBreeds,
        Title:     "Chiens croisés (contrôle visuel)",
        Subtitle:  `À vérifier si la race est saisie comme "croisé" ou "X" seul`,
        Columns:   []string{"Dossard", "Chien", "Race déclarée", "Propriétaire", "Course"},
        Severity:  SeverityWarn,
        EmptyText: "Aucun croisé déclaré.",
    }
    for _, in := range ctx.Inscriptions {
        race := strings.TrimSpace(xlsxparser.StripAccents(in.ChienRace))
        race = strings.Join(strings.Fields(race), " ") // collapse whitespace
        if race == "" {
            continue
        }
        if _, hit := mixedExact[race]; !hit {
            continue
        }
        section.Rows = append(section.Rows, Row{
            ItemKey: formatDossard(in.Dossard),
            Cells: []string{
                formatDossard(in.Dossard),
                in.ChienNom,
                in.ChienRace,
                proprietaire(in),
                courseLabel(ctx, in.CourseCode),
            },
        })
    }
    sort.SliceStable(section.Rows, func(i, j int) bool {
        return section.Rows[i].ItemKey < section.Rows[j].ItemKey
    })
    return []*Section{section}
}
```

Ajouter l'import `strings` si absent du fichier.

**Tests à mettre à jour** dans `internal/checks/checks_test.go` :

| Saisie XLS         | Match attendu | Note                                |
|--------------------|---------------|-------------------------------------|
| `Croisé`           | ✓ signalé     | Devient `croise` après strip        |
| `croisé`           | ✓ signalé     |                                     |
| `croise`           | ✓ signalé     |                                     |
| `X`                | ✓ signalé     | Devient `x`                         |
| `x`                | ✓ signalé     |                                     |
| ` Croisé `         | ✓ signalé     | Trim                                |
| `Croisé husky`     | ✗ non signalé | Régression intentionnelle           |
| `X berger`         | ✗ non signalé | Régression intentionnelle           |
| `Mixed breed`      | ✗ non signalé | Retiré du périmètre                 |
| `Cross pattes`     | ✗ non signalé | (anciennement faux positif possible)|
| `Berger croisé`    | ✗ non signalé | Croisé non isolé                    |

**Risque** : faible. Aucune migration. `item_key = dossard` inchangé,
les cases cochées et commentaires existants sur ce check sont préservés.

---

### Amélioration #2 — FFSLC loisir : signaler uniquement sans CM

**Règle** : un licencié FFSLC dont la licence commence par le préfixe loisir
(`L` par défaut) **et qui ne dispose pas d'un certificat médical valide**
est signalé. Si `certificat_medical_valide = 1`, la ligne n'est pas remontée.

**Fichier** : `internal/checks/check07_ffslc_loisir.go`

**Modifications précises** :

```go
// Bloc actuel à compléter :
for _, in := range ctx.Inscriptions {
    if strings.TrimSpace(in.Federation) != "FFSLC" {
        continue
    }
    if prefix == "" || !strings.HasPrefix(strings.TrimSpace(in.Licence), prefix) {
        continue
    }
    if in.CertificatMedicalValide == 1 {
        continue // exonération via CM
    }
    // ... append row inchangé
}

// Mettre à jour Subtitle et EmptyText :
Subtitle: `Détecté sur préfixe « ` + ctx.Rules.FFSLCLoisirPrefix +
          ` » et sans certificat médical valide`,
EmptyText: "Aucune licence loisir FFSLC sans certificat médical.",
```

**Tests à ajouter** :

| federation | licence  | CM | Signalé ? |
|------------|----------|----|-----------|
| `FFSLC`    | `L007811`| 0  | ✓ signalé |
| `FFSLC`    | `L007811`| 1  | ✗ exonéré (nouveau) |
| `FFSLC`    | `C001678`| 0  | ✗ pas loisir |
| `FCB-BFC`  | `L1234`  | 0  | ✗ autre fédération |

**Risque** : faible. Aucune migration. `item_key` stable.

---

### Amélioration #4 — Pas de licence validée + pas de CM

✅ **Déjà couvert** par le check `no_license_no_medical`
(`internal/checks/check09_no_license.go`).

Décision Sylvain (2026-05-02) : « absence de licence = licence non
validée », donc la règle existante
`licence_validee = 0 AND certificat_medical_valide = 0` traite
indistinctement les deux cas (champ `licence` vide ou simplement non
validé). Aucune modification à faire.

**Ce point est clos.**

---

## Lot 2 — Chiens trop jeunes (amélioration #3)

**Objectif** : symétrique du contrôle existant `old_dogs`. Un chien dont
l'âge au jour de la compétition est strictement inférieur à un seuil exprimé
en mois est signalé en bloquant (vétérinairement non autorisé à courir).

### Migration DB

**Fichier** : `internal/db/migrations/005_add_dog_min_age_months.sql`

```sql
INSERT INTO business_rules (key, value, description) VALUES
    ('dog_min_age_months', '18',
     'Âge minimum du chien (en mois pleins) pour être autorisé à courir');
```

Valeur par défaut **`18` mois** (validée par Sylvain le 2026-05-02, alignée
sur la règle compétition FFSLC). Reste configurable depuis la page
`/business-rules`.

### Modifications code

**`internal/checks/types.go`** — ajouter :
```go
TypeYoungDogs = "young_dogs"
```

**`internal/checks/context.go`** — étendre `BusinessRules` :
```go
type BusinessRules struct {
    DogMinAgeYears    int
    DogMinAgeMonths   int    // nouveau
    DogRestMinutes    int
    PersonRestMinutes int
    PuceFormatRegex   string
    FFSLCLoisirPrefix string
}
```

Et dans `LoadContext` :
```go
rules := BusinessRules{
    DogMinAgeYears:    atoiDefault(raw["dog_min_age_years"], 10),
    DogMinAgeMonths:   atoiDefault(raw["dog_min_age_months"], 18), // nouveau
    DogRestMinutes:    atoiDefault(raw["dog_rest_minutes"], 30),
    PersonRestMinutes: atoiDefault(raw["person_rest_minutes"], 60),
    PuceFormatRegex:   defaultStr(raw["puce_format_regex"], `^\d{15}$`),
    FFSLCLoisirPrefix: defaultStr(raw["ffslc_loisir_prefix"], "L"),
}
```

**`internal/checks/check13_young_dogs.go`** (nouveau) :

```go
package checks

import "sort"

type CheckYoungDogs struct{}

func (CheckYoungDogs) Run(ctx *Context) []*Section {
    section := &Section{
        CheckType: TypeYoungDogs,
        Title:     "Chiens trop jeunes",
        Subtitle:  "Seuil : " + itoa(ctx.Rules.DogMinAgeMonths) + " mois à la date de l'événement",
        Columns:   []string{"Dossard", "Chien", "Né le", "Âge", "Puce", "Propriétaire", "Course"},
        Severity:  SeverityError,
        EmptyText: "Aucun chien sous le seuil minimum.",
    }
    for _, in := range ctx.Inscriptions {
        birth, ok := dogDOB(in.ChienDateNaissance)
        if !ok {
            continue
        }
        years, months := ageAt(birth, ctx.EventDate)
        totalMonths := years*12 + months
        if totalMonths >= ctx.Rules.DogMinAgeMonths {
            continue
        }
        puce := in.ChienPuce
        if puce == "" {
            puce = "—"
        }
        section.Rows = append(section.Rows, Row{
            ItemKey: formatDossard(in.Dossard),
            Cells: []string{
                formatDossard(in.Dossard),
                in.ChienNom,
                in.ChienDateNaissance,
                ageLabel(birth, ctx.EventDate),
                puce,
                proprietaire(in),
                courseLabel(ctx, in.CourseCode),
            },
        })
    }
    sort.SliceStable(section.Rows, func(i, j int) bool {
        return section.Rows[i].ItemKey < section.Rows[j].ItemKey
    })
    return []*Section{section}
}
```

**`internal/checks/runner.go`** — insérer `CheckYoungDogs{}` juste après
`CheckOldDogs{}` dans `NewRunner` (les deux contrôles d'âge regroupés).

**`web/templates/business_rules.html`** — ajouter le champ « Âge minimum
du chien à laisser courir (mois) », type number 1-60.

### Tests

- Chien né `2025-08-15`, événement `2026-04-19` (8 mois) + seuil 18 → signalé
- Chien né `2024-10-19`, événement `2026-04-19` (18 mois pile) + seuil 18 → non signalé
- Chien né `2024-04-19` (24 mois) → non signalé
- Chien sans `chien_date_naissance` → silencieusement ignoré (comme check #1)

### Documentation

Mettre à jour `specs/analyse.md` §8 pour ajouter §8.13 avec la spec de ce
nouveau contrôle, et §4.2 pour documenter la nouvelle business rule.

---

## Lot 3 — Options de course (longue + cadet-watch)

Les deux améliorations partagent le même fichier de migration et la même
surface UI (page horaires). Elles sont implémentées ensemble.

### Migration DB

**Fichier** : `internal/db/migrations/006_race_options.sql`

```sql
ALTER TABLE race_schedules ADD COLUMN is_long_course INTEGER NOT NULL DEFAULT 0;
ALTER TABLE race_schedules ADD COLUMN cadet_watch    INTEGER NOT NULL DEFAULT 0;
```

### Modifications modèle

**`internal/models/race_schedule.go`** :

- Ajouter au struct :
  ```go
  type RaceSchedule struct {
      ID            int64   `json:"id"`
      EventID       string  `json:"event_id"`
      RaceCode      string  `json:"race_code"`
      RaceLabel     string  `json:"race_label"`
      RaceLabelFull string  `json:"race_label_full"`
      StartTime     *string `json:"start_time,omitempty"`
      Position      int     `json:"position"`
      IsLongCourse  bool    `json:"is_long_course"`  // nouveau
      CadetWatch    bool    `json:"cadet_watch"`     // nouveau
  }
  ```
- Adapter `ListByEvent` (SELECT + Scan) pour les deux nouvelles colonnes.
- Ajouter deux méthodes :
  ```go
  func (s *RaceScheduleStore) SetLongCourse(eventID, raceCode string, v bool) error
  func (s *RaceScheduleStore) SetCadetWatch(eventID, raceCode string, v bool) error
  ```
  (UPDATE simple, retour `ErrRaceNotFound` si 0 row affected.)

### Modifications HTTP

**`internal/http/handlers_schedule.go`** — ajouter deux routes :

| Méthode | Route                                          | Description              |
|---------|------------------------------------------------|--------------------------|
| PUT     | `/api/events/:id/races/:code/long-course`      | Body `{ "value": true }` |
| PUT     | `/api/events/:id/races/:code/cadet-watch`      | Body `{ "value": true }` |

Chaque toggle :
1. Update DB via `SetLongCourse` / `SetCadetWatch`.
2. Broadcast WebSocket `{ "type": "report_invalidated" }` sur l'event.
3. Renvoie le RaceSchedule mis à jour.

### Modifications UI

**Préservation au re-import** : confirmé par Sylvain le 2026-05-02 — les
deux nouvelles colonnes doivent survivre à un ré-upload XLS. Le merge
intelligent existant (`internal/xlsxparser/merge.go:150`) utilise déjà
`INSERT OR IGNORE INTO race_schedules`, donc les `race_schedules`
existantes ne sont pas mises à jour : `is_long_course` et `cadet_watch`
sont **automatiquement préservées**. Aucun changement à apporter au merge
pour cette préservation.

**`web/templates/event_schedule.html`** — ajouter une colonne « Options »
contenant 2 cases à cocher par ligne :
```html
<td class="race-options">
    <label>
        <input type="checkbox" data-toggle="long-course"
               {{if .IsLongCourse}}checked{{end}}>
        Longue course
    </label>
    <label>
        <input type="checkbox" data-toggle="cadet-watch"
               {{if .CadetWatch}}checked{{end}}>
        Surveillance cadet
    </label>
</td>
```

JS inline ou dans `web/static/js/schedule.js` (à créer si absent) qui POST
au toggle et met à jour l'UI.

### Amélioration #5 — Doublon longue course

**`internal/checks/types.go`** :
```go
TypeDoubleLongCourse = "double_long_course"
```

**`internal/checks/check14_double_long.go`** (nouveau) :

```go
package checks

import "sort"

type CheckDoubleLongCourse struct{}

func (CheckDoubleLongCourse) Run(ctx *Context) []*Section {
    section := &Section{
        CheckType: TypeDoubleLongCourse,
        Title:     "Chiens engagés sur 2 longues courses",
        Subtitle:  "Un même chien ne peut faire qu'une seule longue distance par événement",
        Columns:   []string{"Puce", "Chien", "Propriétaires", "Courses (longues)"},
        Severity:  SeverityError,
        EmptyText: "Aucun chien sur 2 longues courses.",
    }

    // Index puce normalisée → liste d'inscriptions sur courses longues
    byPuce := map[string][]int{} // puce -> indexes dans ctx.Inscriptions
    for i, in := range ctx.Inscriptions {
        if in.ChienPuceNormalisee == "" {
            continue
        }
        race, ok := ctx.RaceByCode[in.CourseCode]
        if !ok || !race.IsLongCourse {
            continue
        }
        byPuce[in.ChienPuceNormalisee] = append(byPuce[in.ChienPuceNormalisee], i)
    }

    keys := make([]string, 0, len(byPuce))
    for k := range byPuce {
        keys = append(keys, k)
    }
    sort.Strings(keys)

    for _, puce := range keys {
        idxs := byPuce[puce]
        if len(idxs) < 2 {
            continue
        }
        // Construire les libellés
        owners := make([]string, 0, len(idxs))
        races := make([]string, 0, len(idxs))
        chienNom := ""
        for _, i := range idxs {
            in := ctx.Inscriptions[i]
            if chienNom == "" {
                chienNom = in.ChienNom
            }
            owners = append(owners, proprietaire(in)+" ("+formatDossard(in.Dossard)+")")
            races = append(races, courseLabel(ctx, in.CourseCode))
        }
        section.Rows = append(section.Rows, Row{
            ItemKey: puce,
            Cells: []string{
                puce,
                chienNom,
                strings.Join(owners, " / "),
                strings.Join(races, " + "),
            },
        })
    }
    return []*Section{section}
}
```

(Ajouter import `strings`.)

### Amélioration #7 — Listing cadets sous surveillance

**`internal/checks/types.go`** :
```go
TypeCadetWatch = "cadet_watch"
```

**`internal/checks/check15_cadet_watch.go`** (nouveau) :

```go
package checks

import "sort"

type CheckCadetWatch struct{}

func (CheckCadetWatch) Run(ctx *Context) []*Section {
    section := &Section{
        CheckType: TypeCadetWatch,
        Title:     "Cadets sous surveillance",
        Subtitle:  "Listing des cadets engagés dans une course marquée « surveillance cadet »",
        Columns:   []string{"Dossard", "Cadet", "Chien", "Race", "Course"},
        Severity:  SeverityInfo,
        EmptyText: "Aucun cadet à surveiller.",
    }

    cadetCodes := map[string]bool{}
    for _, y := range ctx.Youth {
        if y.Type == "cadet" {
            cadetCodes[y.Code] = true
        }
    }

    for _, in := range ctx.Inscriptions {
        if !cadetCodes[in.Categorie] {
            continue
        }
        race, ok := ctx.RaceByCode[in.CourseCode]
        if !ok || !race.CadetWatch {
            continue
        }
        section.Rows = append(section.Rows, Row{
            ItemKey: formatDossard(in.Dossard),
            Cells: []string{
                formatDossard(in.Dossard),
                in.Nom + " " + in.Prenom,
                in.ChienNom, in.ChienRace,
                courseLabel(ctx, in.CourseCode),
            },
        })
    }
    sort.SliceStable(section.Rows, func(i, j int) bool {
        return section.Rows[i].ItemKey < section.Rows[j].ItemKey
    })
    return []*Section{section}
}
```

**Pipeline `runner.go`** : insérer `CheckDoubleLongCourse{}` après
`CheckSharedDogs{}` (regroupement « doublons chien »), et
`CheckCadetWatch{}` après `CheckMinimes{}`.

### Tests

**Pour #5** :
- 2 inscriptions, même puce, sur 2 courses marquées longues → signalé
- 2 inscriptions, même puce, 1 longue + 1 courte → non signalé
- 1 inscription seule sur longue → non signalé
- Puce non normalisée (invalide) → ignoré

**Pour #7** :
- Cadet sur course `cadet_watch=true` → listé
- Cadet sur course non marquée → non listé
- Senior sur course `cadet_watch=true` → non listé

---

## Lot 4 — Refonte accompagnateurs (amélioration #6)

**Règle métier révisée** : pour un benjamin **et** un minime, l'accompagnateur
mentionné doit :

1. Être présent dans la **même course** (résolution prioritaire dans
   `ctx.Inscriptions` filtrées par `CourseCode`).
2. Et posséder soit `licence_validee = 1`, soit `certificat_medical_valide = 1`.

Le lookup dans `known_licensees` reste un fallback informatif.

### Décisions tranchées (2026-05-02)

1. **Accompagnateur trouvé dans la même course sans licence validée ni
   CM** → sévérité `warn` (non bloquant, à vérifier par le juge).
2. **Check #11 minimes existant (listing simple)** → conservé en plus du
   nouveau check accompagnateur, déplacé après le nouveau check dans le
   pipeline.
3. **Format du nom dans `accompagnateur`** : la fixture montre
   `"Nom Prénom (suffixe)"`. Conserver le parser actuel
   (`parseAccompagnateur`), tester aussi l'ordre inversé.

### Modifications code

**`internal/checks/types.go`** — ajouter :
```go
TypeMinimeAccomp = "minime_accompagnateur"
```
(Le check existant `TypeBenjaminAccomp` reste réutilisé pour les benjamins.)

**`internal/checks/check10_benjamins.go`** — refonte de `resolveAccompagnateur` :

```go
func resolveAccompagnateur(
    ctx *Context,
    in models.Inscription,
    licByPair map[string]models.KnownLicensee,
    inscriptionsByCourse map[string][]models.Inscription,
) accompStatus {
    // 1. Override manuel — inchangé
    if o, ok := ctx.OverrideByDoss[in.Dossard]; ok {
        // ... bloc existant
    }

    nom, prenom := parseAccompagnateur(in.Accompagnateur)
    if nom == "" && prenom == "" {
        return accompStatus{label: "À vérifier (accompagnateur vide)", sev: SeverityWarn}
    }

    // 2. Lookup PRIORITAIRE dans la même course (NOUVEAU)
    target := nameKey(nom) + "|" + nameKey(prenom)
    targetReverse := nameKey(prenom) + "|" + nameKey(nom)
    for _, mate := range inscriptionsByCourse[in.CourseCode] {
        if mate.Dossard == in.Dossard {
            continue
        }
        k := nameKey(mate.Nom) + "|" + nameKey(mate.Prenom)
        if k != target && k != targetReverse {
            continue
        }
        // Trouvé : valider licence OU CM
        switch {
        case mate.LicenceValidee == 1:
            return accompStatus{
                label: "OK (en course, licence validée)",
                sev:   SeverityOK,
                licence: mate.Licence, fed: mate.Federation,
            }
        case mate.CertificatMedicalValide == 1:
            return accompStatus{
                label: "OK (en course, certificat médical)",
                sev:   SeverityOK,
                licence: mate.Licence, fed: mate.Federation,
            }
        default:
            return accompStatus{
                label: "Accompagnateur en course mais sans licence ni CM",
                sev:   SeverityWarn, // décision Sylvain 2026-05-02
                licence: mate.Licence, fed: mate.Federation,
            }
        }
    }

    // 3. Fallback : known_licensees (logique existante, mais sévérité dégradée
    //    pour signaler que la personne n'est pas inscrite ce jour)
    k := nameKey(nom) + "|" + nameKey(prenom)
    if l, ok := licByPair[k]; ok {
        switch {
        case l.Federation == "FFSLC" && strings.HasPrefix(l.Licence, ctx.Rules.FFSLCLoisirPrefix):
            return accompStatus{label: "Licence loisir (interdit)", sev: SeverityError, licence: l.Licence, fed: l.Federation}
        case l.Statut == "loisir":
            return accompStatus{label: "Licence loisir (interdit)", sev: SeverityError, licence: l.Licence, fed: l.Federation}
        default:
            return accompStatus{label: "Trouvé en référentiel mais hors course", sev: SeverityWarn, licence: l.Licence, fed: l.Federation}
        }
    }
    return accompStatus{label: "À vérifier (non trouvé)", sev: SeverityWarn}
}
```

**Construire `inscriptionsByCourse` une fois** dans `Context` ou en début
de `Run()` (préférer le Context — utile aussi pour le check cadet-watch
et potentiellement check #5/6).

**Étendre aux minimes** : créer `internal/checks/check11_minime_accomp.go`
qui partage la logique de résolution mais filtre sur les codes minime.
Refactoriser le fichier existant en gardant `CheckMinimes{}` (listing) ET
en ajoutant `CheckMinimeAccomp{}`.

Option pragmatique : factoriser dans `CheckYouthAccomp{ youthType string }`
et instancier deux fois dans le Runner.

**Pipeline** dans `runner.go` :
```go
CheckBenjamins{},          // accompagnateurs benjamins (étendu)
CheckMinimeAccomp{},       // accompagnateurs minimes (nouveau)
CheckMinimes{},            // listing minimes (conservé)
```

### Tests

- Benjamin avec accompagnateur licencié validé dans la même course → OK
- Benjamin avec accompagnateur trouvé dans la course mais `LicenceValidee=0`
  et `CM=1` → OK (CM)
- Benjamin avec accompagnateur dans la course mais ni licence validée ni CM
  → error (à confirmer)
- Benjamin avec accompagnateur dans `known_licensees` mais pas dans la
  course → warn « hors course »
- Minime avec accompagnateur valide en course → OK
- Override manuel toujours prioritaire (rétro-compat)

---

## Lot 5 — Sécurité (amélioration #1, v2)

Reprend l'étape 7 de la roadmap `analyse.md` §14. Plan détaillé en 4
sous-lots.

### Décisions tranchées (2026-05-02)

1. **Rôles** : 2 rôles seulement
   - `admin` : accès complet (CRUD événements, référentiels, business
     rules, gestion utilisateurs, journal d'audit)
   - `judge` : accès aux rapports d'événements et à l'URL publique côté
     authentifié, peut cocher / commenter, **pas** d'accès aux
     référentiels ni à la création / suppression d'événements ni à la
     gestion utilisateurs
2. **2FA obligatoire pour tous les utilisateurs** (admin et judge). Lors
   du 1er login, l'utilisateur doit choisir sa méthode et la configurer
   avant d'accéder à l'application.
3. **Méthodes 2FA proposées** : TOTP **et/ou** email. L'utilisateur peut :
   - n'activer que TOTP
   - n'activer qu'email
   - activer les deux (le challenge demande au choix au moment du login)
4. **SMTP disponible** (confirmé Sylvain 2026-05-02). Configuration via
   flags CLI (`-smtp-host`, `-smtp-port`, `-smtp-user`, `-smtp-pass`,
   `-mail-from`) ou variables d'environnement équivalentes.
5. **URL publique** `/public/:token` : reste **ouverte sans auth**
   (impact UX majeur si auth requise pour les contrôleurs du jour).
   Le rôle `judge` permet d'accéder au rapport admin authentifié, mais
   le miroir public reste utilisable par toute personne ayant le lien.
6. **Bootstrap** : compte admin via flags CLI à la 1re exécution
   (`-admin-email`, `-admin-password-bootstrap`). Désactivé dès qu'au
   moins un admin existe.

### 5.1 Schéma & comptes locaux

**`internal/db/migrations/008_users.sql`** :

```sql
CREATE TABLE users (
    id              INTEGER PRIMARY KEY AUTOINCREMENT,
    email           TEXT UNIQUE NOT NULL,
    password_hash   TEXT NOT NULL,                          -- bcrypt cost 12
    role            TEXT NOT NULL CHECK(role IN ('admin','judge')),
    is_active       INTEGER NOT NULL DEFAULT 1,
    -- TOTP
    totp_secret     TEXT,                                   -- base32, NULL si non configuré
    totp_enabled    INTEGER NOT NULL DEFAULT 0,
    -- Email OTP
    email_otp_enabled INTEGER NOT NULL DEFAULT 0,
    -- Au moins une des 2 méthodes doit être enabled pour pouvoir se connecter
    mfa_setup_done  INTEGER NOT NULL DEFAULT 0,             -- bloque l'accès tant qu'aucune méthode n'est activée
    created_at      DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    last_login      DATETIME
);

CREATE TABLE sessions (
    token       TEXT PRIMARY KEY,
    user_id     INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    expires_at  DATETIME NOT NULL,
    created_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    user_agent  TEXT,
    ip          TEXT
);
CREATE INDEX idx_sessions_user ON sessions(user_id);
CREATE INDEX idx_sessions_expires ON sessions(expires_at);

CREATE TABLE mfa_challenges (
    token       TEXT PRIMARY KEY,                           -- random 256-bit hex
    user_id     INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    method      TEXT NOT NULL CHECK(method IN ('totp','email')),
    code_hash   TEXT,                                       -- bcrypt du code mail (NULL pour TOTP)
    attempts    INTEGER NOT NULL DEFAULT 0,                 -- max 5
    expires_at  DATETIME NOT NULL,                          -- 10 min pour mail, 5 min pour TOTP
    created_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX idx_mfa_challenges_user ON mfa_challenges(user_id);

CREATE TABLE audit_log (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id     INTEGER REFERENCES users(id) ON DELETE SET NULL,
    action      TEXT NOT NULL,
    target      TEXT,
    details     TEXT,
    created_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    ip          TEXT
);
CREATE INDEX idx_audit_user ON audit_log(user_id);
CREATE INDEX idx_audit_created ON audit_log(created_at DESC);
```

**Dépendances Go** :
- `golang.org/x/crypto/bcrypt` (cost 12)
- `github.com/pquerna/otp/totp`
- `crypto/rand` (stdlib) pour les tokens de session/challenge

### 5.2 Flux login + 2FA

**Routes** :
| Méthode | Route                  | Description                                       |
|---------|------------------------|---------------------------------------------------|
| GET     | `/login`               | Formulaire email + MDP                            |
| POST    | `/login`               | Vérifie MDP → 302 `/login/2fa?challenge=…`        |
| GET     | `/login/2fa`           | Sélecteur de méthode si 2 activées + saisie code  |
| POST    | `/login/2fa/send-mail` | Génère et envoie le code mail (si méthode=email)  |
| POST    | `/login/2fa`           | Vérifie code TOTP ou email, crée session          |
| POST    | `/logout`              | Détruit session                                   |
| GET     | `/profile`             | Page profil utilisateur                           |
| POST    | `/profile/password`    | Changer son MDP                                   |
| GET     | `/profile/totp/setup`  | QR code `rsc.io/qr` + secret en clair (1 fois)    |
| POST    | `/profile/totp/enable` | Confirme TOTP en saisissant un code valide        |
| POST    | `/profile/totp/disable`| Désactive TOTP (refusé si email_otp aussi off)    |
| POST    | `/profile/email-otp/enable`  | Active 2FA email (envoi code de validation) |
| POST    | `/profile/email-otp/disable` | Désactive 2FA email (refusé si TOTP off)    |

**Flux login détaillé** :
1. `POST /login` (email + MDP) :
   - MDP invalide → re-render avec erreur générique
   - MDP valide + `mfa_setup_done = 0` → 302 `/profile/mfa-setup` avec
     session « pré-MFA » courte (15 min, `purpose='setup'`)
   - MDP valide + `mfa_setup_done = 1` → crée challenge MFA (token), 302
     `/login/2fa?challenge=<token>`
2. `GET /login/2fa` :
   - Affiche le(s) bouton(s) selon ce qui est activé pour l'utilisateur
     (TOTP, email, ou les deux)
   - Si TOTP : champ direct de saisie 6 chiffres
   - Si email seulement (ou si l'utilisateur clique « envoyer un code par
     mail ») : affiche un bouton qui poste vers `/login/2fa/send-mail`
3. `POST /login/2fa` (`{ challenge, method, code }`) :
   - Charge le challenge, vérifie expiration et `attempts < 5`
   - Si `method=totp` : valide via `totp.Validate(code, user.totp_secret)`
     avec drift ±1 (30 s)
   - Si `method=email` : compare `bcrypt(code) == challenge.code_hash`
   - OK → supprime challenge, crée session, 302 vers `next` ou `/`
   - KO → incrémente attempts, re-render
4. `POST /login/2fa/send-mail` :
   - Génère un code 6 chiffres aléatoire crypto-secure
   - Hash bcrypt → stocke dans `mfa_challenges.code_hash`
   - Envoie le mail via SMTP (template court, valable 10 min)

**Middleware `RequireAuth(roles ...string)`** :
- Vérifie cookie `session`, charge l'utilisateur, attache au context
- Renvoie 302 vers `/login?next=…` si pas de session
- Si `mfa_setup_done = 0` → 302 `/profile/mfa-setup` (sauf si déjà sur
  cette page)
- Si rôle exigé non possédé : 403

**Cookie session** : HttpOnly, Secure (en prod), SameSite=Lax, durée 12h
glissante (prolongée à chaque requête authentifiée).

**Routes protégées par `RequireAuth("admin")`** :
- `/admin/*`
- `/api/referentiels/*`
- `/api/business-rules`, `/api/business-rules/*`
- `/api/events` (POST, DELETE)
- `/api/events/:id` (PUT, DELETE)
- `/api/events/:id/import`
- `/referentiels/*`, `/business-rules`

**Routes protégées par `RequireAuth("admin","judge")`** :
- `/api/events` (GET — lister les événements)
- `/api/events/:id` (GET)
- `/api/events/:id/inscriptions`, `/races`, `/report`
- `/api/events/:id/report/state` (toggle case admin authentifié)
- `/api/events/:id/accompagnateur/:dossard`
- `/api/events/:id/races/:code` et toggles options
- `/events/*`
- `/ws/events/:id`

**Routes ouvertes (sans auth)** :
- `/`, `/login*`, `/static/*`
- `/public/:token`, `/public/:token/report*`,
  `/public/:token/accompagnateur/*`
- `/ws/public/:token`

### 5.3 2FA

**Setup obligatoire au 1er login** : tant que `mfa_setup_done = 0`, toute
requête authentifiée redirige vers `/profile/mfa-setup` qui propose à
l'utilisateur d'activer TOTP, email, ou les deux. Au moins une méthode
doit être activée pour passer `mfa_setup_done = 1`.

**TOTP** :
- Génération secret 160 bits via `totp.Generate()` (lib
  `github.com/pquerna/otp/totp`) avec issuer `Open-Go-Canivet` et compte
  = email utilisateur.
- QR code via `rsc.io/qr` (déjà dans `go.sum` pour les URL publiques).
- Drift accepté ±1 fenêtre (30 s).
- Activation : l'utilisateur scanne le QR puis saisit un code valide
  pour confirmer (preuve de bonne configuration). Tant que la
  confirmation n'est pas faite, `totp_secret` est stocké mais
  `totp_enabled = 0`.
- Désactivation : refusée si c'est la seule méthode active (au moins
  une méthode 2FA doit toujours être active).

**Email OTP** :
- Code numérique 6 chiffres aléatoire (crypto/rand), durée de vie 10 min,
  bcrypt en DB (`mfa_challenges.code_hash`), max 5 tentatives.
- SMTP via flags CLI : `-smtp-host`, `-smtp-port`, `-smtp-user`,
  `-smtp-pass`, `-mail-from` (ou variables d'env équivalentes).
- Template mail HTML + plain text, court, en français.
- Activation : l'utilisateur clique « Activer 2FA email », reçoit un
  premier code de validation, le saisit pour confirmer →
  `email_otp_enabled = 1`.
- Désactivation : refusée si c'est la seule méthode active.

**Si les deux méthodes sont activées** : la page `/login/2fa` propose à
l'utilisateur de choisir laquelle utiliser pour ce login (boutons radio
ou onglets). Le choix n'est pas persistant — chaque login peut utiliser
l'une ou l'autre selon le contexte (ex: TOTP en local, email si le
téléphone n'est pas accessible).

### 5.4 Gestion utilisateurs

**Routes admin** (`RequireAuth("admin")`) :
| Méthode | Route                          | Description                          |
|---------|--------------------------------|--------------------------------------|
| GET     | `/admin/users`                 | Liste (paginée, recherche email)     |
| POST    | `/admin/users`                 | Créer (`{email, role}` — MDP envoyé par mail) |
| PUT     | `/admin/users/:id`             | Modifier rôle / statut `is_active`   |
| DELETE  | `/admin/users/:id`             | Supprimer (refusé si dernier admin)  |
| POST    | `/admin/users/:id/reset-password` | Reset MDP (envoie mail au user)   |
| POST    | `/admin/users/:id/mfa-reset`   | Force reconfig 2FA (set `mfa_setup_done=0`, désactive TOTP et email_otp) |
| GET     | `/admin/audit`                 | Journal d'audit (filtres user/action/date) |

**Création d'un utilisateur** : l'admin saisit email + rôle. Le serveur
génère un MDP temporaire crypto-secure (16 chars), envoie un mail à
l'utilisateur avec lien vers `/login` et MDP. Au 1er login, l'utilisateur
est forcé de :
1. Changer son MDP (route `/profile/password-required` avant tout accès)
2. Configurer sa 2FA (`/profile/mfa-setup`)

**Création / modification du rôle** : refuser de retirer le rôle `admin`
au dernier admin actif (cohérence du système).

### 5.5 Bootstrap

Au démarrage de `cmd/server/main.go` :
- Si la table `users` est vide :
  - Si `-admin-email` et `-admin-password-bootstrap` sont fournis →
    créer le compte admin (`role='admin'`, `mfa_setup_done=0`,
    `password_hash` calculé), logger l'événement dans `audit_log` puis
    démarrer normalement. L'admin sera forcé de configurer sa 2FA au 1er
    login.
  - Sinon afficher un warning sur stderr et au login (« Aucun
    utilisateur configuré, fournissez `-admin-email` et
    `-admin-password-bootstrap` au démarrage. ») mais démarrer quand
    même pour permettre l'accès aux URL publiques.
- Si la table `users` n'est pas vide et que les flags bootstrap sont
  fournis : ignorer les flags (warning) — pas de création silencieuse
  d'admin supplémentaire.
- Tâche périodique (ticker dans une goroutine) : nettoyage toutes les
  heures de `sessions WHERE expires_at < NOW()` et
  `mfa_challenges WHERE expires_at < NOW()`.

**Flags CLI ajoutés à `cmd/server/main.go`** :
```
-admin-email=""                    # Bootstrap : email du 1er admin
-admin-password-bootstrap=""       # Bootstrap : MDP en clair (à changer au 1er login)
-smtp-host=""                      # SMTP : hôte
-smtp-port=587                     # SMTP : port (587 STARTTLS par défaut)
-smtp-user=""                      # SMTP : utilisateur
-smtp-pass=""                      # SMTP : mot de passe
-mail-from="no-reply@canivet.fr"   # SMTP : adresse expéditeur
-session-ttl=12h                   # Durée d'une session
```

---

## Récapitulatif des migrations DB

```
internal/db/migrations/005_add_dog_min_age_months.sql   → Lot 2 (#3)
internal/db/migrations/006_race_options.sql             → Lot 3 (#5 + #7)
internal/db/migrations/008_users.sql                    → Lot 5 (#1)
```

Numéro `007_` réservé par convention si une autre migration intermédiaire
s'avère nécessaire pendant les Lots 2-4.

> **Rappel CLAUDE.md** : « Migrations SQL numérotées et **immuables** après
> application : ne jamais modifier `001_initial_schema.sql` une fois en
> prod ; créer `004_...sql` à la place. »

---

## Mises à jour de `specs/analyse.md` à prévoir

- §4.2 — ajouter `dog_min_age_months` aux business rules par défaut
- §4.1 — colonnes `is_long_course`, `cadet_watch` dans `race_schedules`
- §4.1 — tables `users`, `sessions`, `mfa_challenges`, `audit_log`
- §8 — nouvelles sections :
  - §8.13 — `young_dogs` (chiens trop jeunes)
  - §8.14 — `double_long_course` (doublon longue distance)
  - §8.15 — `cadet_watch` (surveillance cadet)
  - §8.16 — `minime_accompagnateur` (accompagnateur minime)
- §8.10 — réécrire la logique avec lookup dans la course
- §8.7 — ajouter la condition CM
- §8.3 — restreindre la règle aux saisies exactes `croisé`/`croise`/`X`
- §14 — réorganiser les étapes pour intégrer ces lots
- §1.3 — retirer « Authentification » du hors périmètre v1 quand le Lot 5
  arrivera

---

## Constantes de `check_type` à ajouter

(Règle CLAUDE.md : valeurs immuables une fois en prod)

| Constante                 | Valeur                       | Lot |
|---------------------------|------------------------------|-----|
| `TypeYoungDogs`           | `young_dogs`                 | 2   |
| `TypeDoubleLongCourse`    | `double_long_course`         | 3   |
| `TypeCadetWatch`          | `cadet_watch`                | 3   |
| `TypeMinimeAccomp`        | `minime_accompagnateur`      | 4   |

---

## Décisions tranchées (2026-05-02)

Toutes les questions sont arbitrées. Le développement peut démarrer.

| # | Question                                          | Décision                                |
|---|---------------------------------------------------|-----------------------------------------|
| 4 | Règle existante OK ou affiner ?                   | Règle existante conservée (clos)        |
| 3 | Valeur par défaut `dog_min_age_months` ?          | **18 mois** (compétition FFSLC)         |
| 5/7 | Options de course préservées au re-import ?     | **Oui** (déjà géré par `INSERT OR IGNORE`) |
| 6 | Sévérité accompagnateur en course sans pièce ?    | **`warn`** (non bloquant)               |
| 6 | Garder le check `minime_watchlist` (listing) ?    | **Oui**, en plus du nouveau check       |
| 1 | Rôles ?                                           | **`admin`** + **`judge`**               |
| 1 | 2FA obligatoire ?                                 | **Oui pour tous**                       |
| 1 | Méthodes 2FA ?                                    | **TOTP et/ou email** (au choix par user)|
| 1 | SMTP disponible ?                                 | **Oui** (config via flags CLI)          |
| 1 | URL publique reste-t-elle ouverte ?               | **Oui** (UX contrôleurs du jour)        |

---

## Ordre d'implémentation recommandé

1. Lot 1 (¼ j) — un seul commit / PR : 2 ajustements (#8 + #2) + tests
2. Lot 2 (1 j) — chiens trop jeunes (#3)
3. Lot 3 (1,5 j) — options de course (peut être splitté en 2 PR si besoin)
4. Lot 4 (2 j) — accompagnateurs étendus
5. Lot 5 (5+ j, v2) — sécurité, à planifier après alignement

Total v1.2 (Lots 1-4) : ~5 jours de dev hors revue/tests d'intégration.

---

**Fin du document.**
