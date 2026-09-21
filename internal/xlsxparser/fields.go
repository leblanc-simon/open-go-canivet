package xlsxparser

import "strings"

// FieldKey identifie un champ cible du modèle d'inscription. Les clés sont
// stables : elles transitent dans le JSON du mapping et sont stockées telles
// quelles dans les formulaires d'import.
type FieldKey string

const (
	FieldDossard             FieldKey = "dossard"
	FieldPuce                FieldKey = "puce"
	FieldNom                 FieldKey = "nom"
	FieldPrenom              FieldKey = "prenom"
	FieldGenre               FieldKey = "genre"
	FieldCourse              FieldKey = "course"
	FieldDateNaissance       FieldKey = "date_naissance"
	FieldCategorie           FieldKey = "categorie"
	FieldCategorieHandisport FieldKey = "categorie_handisport"
	FieldChienNom            FieldKey = "chien_nom"
	FieldChienRace           FieldKey = "chien_race"
	FieldChienPuce           FieldKey = "chien_puce"
	FieldChienDateNaissance  FieldKey = "chien_date_naissance"
	FieldChienSexe           FieldKey = "chien_sexe"
	FieldClub                FieldKey = "club"
	FieldRegion              FieldKey = "region"
	FieldRegle               FieldKey = "regle"
	FieldMontant             FieldKey = "montant"
	FieldLicenceValidee      FieldKey = "licence_validee"
	FieldCertificatMedical   FieldKey = "certificat_medical_valide"
	FieldVaccinsValides      FieldKey = "vaccins_valides"
	FieldFederation          FieldKey = "federation"
	FieldLicence             FieldKey = "licence"
	FieldAdresse             FieldKey = "adresse"
	FieldAdditional          FieldKey = "additional"
	FieldCodePostal          FieldKey = "code_postal"
	FieldVille               FieldKey = "ville"
	FieldPays                FieldKey = "pays"
	FieldTelephone           FieldKey = "telephone"
	FieldEmail               FieldKey = "email"
	FieldAccompagnateur      FieldKey = "accompagnateur"
	FieldDateInscription     FieldKey = "date_inscription"
)

// FieldDef décrit un champ cible : son libellé affiché, les en-têtes qui le
// désignent dans les exports connus, et sa position dans le format canonique
// (celui d'Arleux / de l'export complet, utilisé comme repli positionnel).
type FieldDef struct {
	Key          FieldKey
	Label        string
	Group        string
	Aliases      []string
	DefaultIndex int
	Required     bool
}

// Fields est le catalogue ordonné des champs cibles. L'ordre pilote l'affichage
// dans le sélecteur de l'écran d'import.
var Fields = []FieldDef{
	{FieldDossard, "Dossard", "Participant", []string{"dossard", "n dossard", "no dossard", "numero de dossard", "num dossard", "bib"}, 0, false},
	{FieldPuce, "Puce (humain)", "Participant", []string{"puce", "puce humain", "puce coureur"}, 1, false},
	{FieldNom, "Nom de famille", "Participant", []string{"nom de famille", "nom", "lastname", "last name"}, 2, true},
	{FieldPrenom, "Prénom", "Participant", []string{"prenom", "firstname", "first name"}, 3, true},
	{FieldGenre, "Genre", "Participant", []string{"genre", "sexe", "sexe humain", "civilite"}, 4, false},
	{FieldCourse, "Course", "Participant", []string{"course", "epreuve", "categorie course", "discipline"}, 5, true},
	{FieldDateNaissance, "Date de naissance", "Participant", []string{"date de naissance", "naissance", "annee de naissance", "date naissance", "ddn"}, 6, false},
	{FieldCategorie, "Catégorie", "Participant", []string{"categorie", "categorie ffslc", "cat"}, 7, false},
	{FieldCategorieHandisport, "Catégorie handisport", "Participant", []string{"categorie handisport", "handisport"}, 8, false},

	{FieldChienNom, "Chien — nom", "Chien", []string{"1 chien nom", "chien nom", "chien 1 nom", "nom du chien"}, 9, false},
	{FieldChienRace, "Chien — race", "Chien", []string{"1 chien race", "chien race", "chien 1 race", "race du chien", "race"}, 10, false},
	{FieldChienPuce, "Chien — puce", "Chien", []string{"1 chien puce", "chien puce", "chien 1 puce", "puce du chien", "puce chien", "transpondeur"}, 11, false},
	{FieldChienDateNaissance, "Chien — date de naissance", "Chien", []string{"1 chien date de naissance", "chien date de naissance", "chien 1 date de naissance", "date de naissance du chien", "naissance chien"}, 12, false},
	{FieldChienSexe, "Chien — sexe", "Chien", []string{"1 chien sexe", "chien sexe", "chien 1 sexe", "sexe du chien"}, 13, false},

	{FieldClub, "Club", "Affiliation", []string{"club", "association", "team"}, 14, false},
	{FieldRegion, "Région", "Affiliation", []string{"region", "ligue"}, 15, false},
	{FieldFederation, "Fédération", "Affiliation", []string{"federation", "fede"}, 21, false},
	{FieldLicence, "N° de licence", "Affiliation", []string{"licence", "numero de licence", "n licence", "no licence"}, 22, false},

	{FieldRegle, "Réglé", "Validation", []string{"regle", "paye", "paiement", "regle paiement"}, 16, false},
	{FieldMontant, "Montant", "Validation", []string{"montant", "prix", "tarif"}, 17, false},
	{FieldLicenceValidee, "Licence validée", "Validation", []string{"licence validee", "licence ok"}, 18, false},
	{FieldCertificatMedical, "Certificat médical validé", "Validation", []string{"certificat medical valide", "certificat medical", "cm", "cm valide"}, 19, false},
	{FieldVaccinsValides, "Vaccins validés", "Validation", []string{"vaccins valides", "vaccins", "vaccin valide", "carnet de vaccination"}, 20, false},

	{FieldAdresse, "Adresse", "Coordonnées", []string{"adresse", "adresse 1", "rue"}, 23, false},
	{FieldAdditional, "Complément d'adresse", "Coordonnées", []string{"additional", "complement", "adresse 2", "complement d adresse"}, 24, false},
	{FieldCodePostal, "Code postal", "Coordonnées", []string{"code postal", "cp", "zip"}, 25, false},
	{FieldVille, "Ville", "Coordonnées", []string{"ville", "commune", "city"}, 26, false},
	{FieldPays, "Pays", "Coordonnées", []string{"pays", "country"}, 27, false},
	{FieldTelephone, "Téléphone", "Coordonnées", []string{"telephone", "tel", "portable", "mobile", "phone"}, 28, false},
	{FieldEmail, "Email", "Coordonnées", []string{"email", "e mail", "mail", "courriel"}, 29, false},

	{FieldAccompagnateur, "Accompagnateur", "Divers", []string{"accompagnateur", "accompagnant"}, 30, false},
	{FieldDateInscription, "Date d'inscription", "Divers", []string{"date d inscription", "date inscription", "inscrit le", "created at"}, 31, false},
}

var fieldByKey = func() map[FieldKey]FieldDef {
	m := make(map[FieldKey]FieldDef, len(Fields))
	for _, f := range Fields {
		m[f.Key] = f
	}
	return m
}()

// aliasIndex associe chaque alias normalisé à sa clé de champ.
var aliasIndex = func() map[string]FieldKey {
	m := make(map[string]FieldKey)
	for _, f := range Fields {
		m[normalizeFieldHeader(f.Label)] = f.Key
		for _, a := range f.Aliases {
			m[normalizeFieldHeader(a)] = f.Key
		}
	}
	return m
}()

// FieldByKey retourne la définition d'un champ, ou false si la clé est inconnue.
func FieldByKey(k FieldKey) (FieldDef, bool) {
	f, ok := fieldByKey[k]
	return f, ok
}

// normalizeFieldHeader réduit un libellé d'en-tête à sa forme comparable :
// minuscules sans accents, ponctuation et numérotation "#1" effacées, espaces
// compactés. "#1 Chien - Date de naissance" → "1 chien date de naissance".
func normalizeFieldHeader(s string) string {
	s = StripAccents(strings.TrimSpace(s))
	var b strings.Builder
	prevSpace := true
	for _, r := range s {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'):
			b.WriteRune(r)
			prevSpace = false
		default:
			if !prevSpace {
				b.WriteByte(' ')
				prevSpace = true
			}
		}
	}
	return strings.TrimSpace(b.String())
}
