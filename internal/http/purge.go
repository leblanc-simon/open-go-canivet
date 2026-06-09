package http

import (
	"fmt"
	"log"
	"sort"
	"strings"
	"time"

	"github.com/sleblanc/open-go-canivet/internal/models"
)

// RunPurgeExpired applique les durées de conservation RGPD du Cahier de
// consignation et du registre des chiens mordeurs. Lit les business_rules,
// appelle PurgeExpired sur les deux stores, journalise dans l'audit log avec
// userID=0 (origine = système). Idempotent : appel répété sans entrée à purger
// ne génère pas d'audit.
//
// cf. specs/cahier-consignation-rgpd.md §6 et §9.6.
func (s *Server) RunPurgeExpired() (models.PurgeResult, error) {
	keys := []string{
		"consignation_retention_rappel_months",
		"consignation_retention_avertissement_months",
		"consignation_retention_dsq_months",
		"consignation_retention_incivilite_months",
		"biting_dogs_retention_months",
	}
	values, err := s.rules.GetInts(keys...)
	if err != nil {
		return models.PurgeResult{}, fmt.Errorf("lecture business_rules: %w", err)
	}

	// Mappage rule_key → sévérité de consignation_register.
	retention := map[string]int{}
	if v := values["consignation_retention_rappel_months"]; v > 0 {
		retention["rappel"] = v
	}
	if v := values["consignation_retention_avertissement_months"]; v > 0 {
		retention["avertissement"] = v
	}
	if v := values["consignation_retention_dsq_months"]; v > 0 {
		retention["dsq"] = v
	}
	// La clé incivilite_months couvre les 3 sévérités liées (incivilité, violence, refus).
	if v := values["consignation_retention_incivilite_months"]; v > 0 {
		retention["incivilite"] = v
		retention["violence"] = v
		retention["refus_controle"] = v
	}

	bySev, err := s.consignation.PurgeExpired(retention)
	if err != nil {
		return models.PurgeResult{}, fmt.Errorf("purge consignation: %w", err)
	}
	biting, err := s.biting.PurgeExpired(values["biting_dogs_retention_months"])
	if err != nil {
		return models.PurgeResult{}, fmt.Errorf("purge biting_dogs: %w", err)
	}

	res := models.PurgeResult{
		ConsignationBySeverity: bySev,
		BitingDogs:             biting,
		Now:                    time.Now().UTC(),
	}

	if res.Total() > 0 {
		details := formatPurgeDetails(res, values)
		if err := s.auditStore.Log(0, "consignation_purge", "rgpd", details, ""); err != nil {
			log.Printf("⚠ audit purge: %v", err)
		}
		log.Printf("RGPD purge: %s", details)
	}
	return res, nil
}

func formatPurgeDetails(r models.PurgeResult, values map[string]int) string {
	parts := []string{}
	// Tri stable pour audit log déterministe.
	keys := make([]string, 0, len(r.ConsignationBySeverity))
	for k := range r.ConsignationBySeverity {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%s=%d", k, r.ConsignationBySeverity[k]))
	}
	if r.BitingDogs > 0 {
		parts = append(parts, fmt.Sprintf("biting_dogs=%d", r.BitingDogs))
	}
	parts = append(parts, fmt.Sprintf("total=%d", r.Total()))
	// Trace les seuils utilisés pour audit RGPD (preuve de quelle config a été appliquée).
	confKeys := []string{
		"consignation_retention_rappel_months",
		"consignation_retention_avertissement_months",
		"consignation_retention_dsq_months",
		"consignation_retention_incivilite_months",
		"biting_dogs_retention_months",
	}
	confParts := []string{}
	for _, k := range confKeys {
		if v, ok := values[k]; ok {
			confParts = append(confParts, fmt.Sprintf("%s=%d", strings.TrimSuffix(strings.TrimPrefix(k, "consignation_retention_"), "_months"), v))
		}
	}
	parts = append(parts, "config["+strings.Join(confParts, " ")+"]")
	return strings.Join(parts, " ")
}
