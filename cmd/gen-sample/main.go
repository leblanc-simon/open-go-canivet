package main

import (
	"log"
	"os"

	"github.com/xuri/excelize/v2"
)

func main() {
	f := excelize.NewFile()
	defer f.Close()

	sheet := "Inscriptions"
	if _, err := f.NewSheet(sheet); err != nil {
		log.Fatal(err)
	}
	_ = f.DeleteSheet("Sheet1")

	header := []any{
		"Dossard", "Puce", "Nom de famille", "Prénom", "Genre", "Course",
		"Date de naissance", "Catégorie", "Catégorie handisport",
		"#1 Chien - nom", "#1 Chien - race", "#1 Chien - puce",
		"#1 Chien - Date de naissance", "#1 Chien - Sexe",
		"Club", "Région", "Réglé", "Montant",
		"Licence validée", "Certificat médical validé", "Vaccins validés",
		"Fédération", "Licence",
		"Adresse", "Additional", "Code postal", "Ville", "Pays",
		"Téléphone", "Email", "Accompagnateur", "Date d'inscription",
	}
	for i, v := range header {
		cell, _ := excelize.CoordinatesToCellName(i+1, 2)
		_ = f.SetCellValue(sheet, cell, v)
	}

	rows := [][]any{
		{42, "", "Dupont", "Marie", "Femme", "Canicross court: Canicourt",
			"1990", "CFS", "", "Rex", "Labrador croisé", "756098100771592 CHE",
			"03/06/2015", "Mâle", "Canivet CC", "59", "X", 25.0, "X", "X", "X",
			"FFSLC", "C001234", "1 rue de la Gare", "", "59540", "Caudry", "france",
			"0612345678", "marie@example.com", "", "2026-04-10T14:30:00Z"},
		{43, "", "Martin", "Jean", "Homme", "CaniVTT: Cani VTT",
			"1985", "CHS", "", "Medor", "Staffordshire terrier américain", "967 000 010 557 210",
			"10/01/2018", "Mâle", "Canivet CC", "59", "X", 30.0, "X", "X", "X",
			"FFSLC", "L007811", "2 rue du Stade", "", "59540", "Caudry", "France",
			"0600000000", "jean@example.com", "", "2026-04-11T09:00:00Z"},
		{44, "", "Lefèvre", "Sophie", "Femme", "Canicross Benjamin: Canicross Benjamin",
			"2014", "CFB", "", "Snoopy", "Border Collie", "250269802012345",
			"15/05/2020", "Femelle", "Canivet CC", "59", "X", 10.0, "", "X", "X",
			"", "", "3 rue des Lilas", "", "59540", "Caudry", "FRANCE",
			"", "sophie@example.com", "Lefèvre Michel (None)", "2026-04-12T10:00:00Z"},
	}
	for i, row := range rows {
		for j, v := range row {
			cell, _ := excelize.CoordinatesToCellName(j+1, 3+i)
			_ = f.SetCellValue(sheet, cell, v)
		}
	}

	out := os.Args[1]
	if err := f.SaveAs(out); err != nil {
		log.Fatal(err)
	}
	log.Printf("wrote %s", out)
}
