package synchro

import (
	"database/sql"
	"sort"
	"strings"
)

// Le dossier d'un patient vu depuis tout le groupe (multi-sites, étape 5) :
// ce que les autres sites ont écrit pour le même numéro de dossier
// (consultations, ordonnances, résultats, séjours, allergies, constantes).
// En lecture seule : chaque site ne modifie que ce qu'il a écrit.

// colonnesParent donne, pour chaque table partagée, la colonne qui la
// rattache à sa ligne « mère » (le patient, la consultation…).
var colonnesParent = map[string]string{
	"allergies":                  "patient_id",
	"constantes":                 "patient_id",
	"consultations":              "patient_id",
	"ordonnances":                "patient_id",
	"demandes_examens":           "patient_id",
	"sejours":                    "patient_id",
	"documents":                  "patient_id",
	"prises_en_charge":           "patient_id",
	"diagnostics":                "consultation_id",
	"avis":                       "consultation_id",
	"lignes_ordonnance":          "ordonnance_id",
	"analyses":                   "demande_id",
	"resultats":                  "analyse_id",
	"comptes_rendus_operatoires": "sejour_id",
	"prescriptions_sejour":       "sejour_id",
	"observations_sejour":        "sejour_id",
}

// parentDeLigne renvoie le numéro de la ligne mère, ou nil.
func parentDeLigne(l Ligne) any {
	col, ok := colonnesParent[l.Table]
	if !ok {
		return nil
	}
	for i, c := range l.Colonnes {
		if c == col {
			if n, ok := l.Valeurs[i].V.(int64); ok {
				return n
			}
		}
	}
	return nil
}

type rang = map[string]any

// enfants lit les lignes d'une table rattachées à une ligne mère.
func enfants(db *sql.DB, site, tableau string, parent int64) ([]rang, error) {
	rows, err := db.Query(`SELECT ligne, donnees FROM partage_lignes WHERE site = ? AND tableau = ? AND parent = ? ORDER BY ligne`,
		site, tableau, parent)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var l []rang
	for rows.Next() {
		var id int64
		var d string
		if err := rows.Scan(&id, &d); err != nil {
			return nil, err
		}
		m, err := decoder(d)
		if err != nil {
			return nil, err
		}
		m["_id"] = id
		l = append(l, m)
	}
	return l, rows.Err()
}

func txt(m rang, c string) string { s, _ := m[c].(string); return s }
func ent(m rang, c string) int64  { n, _ := m[c].(int64); return n }

// Ce qui est montré d'un autre site.
type (
	AllergieDuGroupe struct {
		Substance string `json:"substance"`
		Reaction  string `json:"reaction"`
		Gravite   string `json:"gravite"`
	}
	ConstantesDuGroupe struct {
		PriseLe string         `json:"priseLe"`
		Valeurs map[string]any `json:"valeurs"`
	}
	DiagnosticDuGroupe struct {
		Code      string `json:"code"`
		Libelle   string `json:"libelle"`
		Principal bool   `json:"principal"`
	}
	MedicamentDuGroupe struct {
		Libelle   string `json:"libelle"`
		Posologie string `json:"posologie"`
		Duree     string `json:"duree"`
	}
	ConsultationDuGroupe struct {
		Date        string               `json:"date"`
		Medecin     string               `json:"medecin"`
		EnCours     bool                 `json:"enCours"`
		Plainte     string               `json:"plainte"`
		Conduite    string               `json:"conduite"`
		Diagnostics []DiagnosticDuGroupe `json:"diagnostics"`
		Ordonnance  []MedicamentDuGroupe `json:"ordonnance"`
	}
	ResultatDuGroupe struct {
		Parametre string `json:"parametre"`
		Valeur    string `json:"valeur"`
		Unite     string `json:"unite"`
		Normale   string `json:"normale"`
		Anormal   string `json:"anormal"`
	}
	ExamenDuGroupe struct {
		Numero      string             `json:"numero"`
		Type        string             `json:"type"`
		Libelle     string             `json:"libelle"`
		ValideLe    string             `json:"valideLe"`
		Commentaire string             `json:"commentaire"`
		Resultats   []ResultatDuGroupe `json:"resultats"`
	}
	OperationDuGroupe struct {
		Date string `json:"date"`
		Acte string `json:"acte"`
	}
	SejourDuGroupe struct {
		Numero     string              `json:"numero"`
		AdmisLe    string              `json:"admisLe"`
		SortiLe    string              `json:"sortiLe"`
		Motif      string              `json:"motif"`
		Service    string              `json:"service"`
		Medecin    string              `json:"medecin"`
		ModeSortie string              `json:"modeSortie"`
		Operations []OperationDuGroupe `json:"operations"`
	}
	SiteDuDossier struct {
		Code          string                 `json:"code"`
		Nom           string                 `json:"nom"`
		Marque        string                 `json:"marque"`
		Allergies     []AllergieDuGroupe     `json:"allergies"`
		Constantes    []ConstantesDuGroupe   `json:"constantes"`
		Consultations []ConsultationDuGroupe `json:"consultations"`
		Examens       []ExamenDuGroupe       `json:"examens"`
		Sejours       []SejourDuGroupe       `json:"sejours"`
	}
)

// colonnesConstantes sont les mesures montrées.
var colonnesConstantes = strings.Fields(`temperature tension_systolique tension_diastolique pouls frequence_resp spo2
	glycemie poids taille perimetre_cranien perimetre_abdominal`)

// DossierDuGroupe renvoie, site par site, ce que les autres sites du
// groupe ont écrit dans le dossier de ce numéro.
func DossierDuGroupe(db *sql.DB, numero string) ([]SiteDuDossier, error) {
	rows, err := db.Query(`SELECT l.site, coalesce(s.nom, l.site), coalesce(s.marque, ''), l.ligne FROM partage_lignes l
		LEFT JOIN partage_sites s ON s.code = l.site
		WHERE l.tableau = 'patients' AND l.numero = ? ORDER BY s.nom`, numero)
	if err != nil {
		return nil, err
	}
	type source struct {
		site SiteDuDossier
		id   int64
	}
	var sources []source
	for rows.Next() {
		var s source
		if err := rows.Scan(&s.site.Code, &s.site.Nom, &s.site.Marque, &s.id); err != nil {
			rows.Close()
			return nil, err
		}
		sources = append(sources, s)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	res := []SiteDuDossier{}
	for _, src := range sources {
		s, err := lireSite(db, src.site, src.id)
		if err != nil {
			return nil, err
		}
		res = append(res, s)
	}
	return res, nil
}

func lireSite(db *sql.DB, s SiteDuDossier, patient int64) (SiteDuDossier, error) {
	s.Allergies, s.Constantes, s.Consultations, s.Examens, s.Sejours =
		[]AllergieDuGroupe{}, []ConstantesDuGroupe{}, []ConsultationDuGroupe{}, []ExamenDuGroupe{}, []SejourDuGroupe{}
	noms := map[string]map[int64]string{} // table → ligne → nom
	nom := func(tableau, colonne string, id int64) string {
		if noms[tableau] == nil {
			noms[tableau] = map[int64]string{}
		}
		if n, ok := noms[tableau][id]; ok {
			return n
		}
		m, _ := lignePartagee(db, s.Code, tableau, id)
		noms[tableau][id] = txt(m, colonne)
		return noms[tableau][id]
	}

	allergies, err := enfants(db, s.Code, "allergies", patient)
	if err != nil {
		return s, err
	}
	for _, a := range allergies {
		if ent(a, "actif") == 1 {
			s.Allergies = append(s.Allergies, AllergieDuGroupe{txt(a, "substance"), txt(a, "reaction"), txt(a, "gravite")})
		}
	}

	constantes, err := enfants(db, s.Code, "constantes", patient)
	if err != nil {
		return s, err
	}
	sort.Slice(constantes, func(i, j int) bool { return txt(constantes[i], "prise_le") > txt(constantes[j], "prise_le") })
	for i, c := range constantes {
		if i == 5 {
			break // les cinq dernières suffisent
		}
		v := map[string]any{}
		for _, col := range colonnesConstantes {
			if c[col] != nil {
				v[col] = c[col]
			}
		}
		s.Constantes = append(s.Constantes, ConstantesDuGroupe{txt(c, "prise_le"), v})
	}

	consultations, err := enfants(db, s.Code, "consultations", patient)
	if err != nil {
		return s, err
	}
	ordonnances, err := enfants(db, s.Code, "ordonnances", patient)
	if err != nil {
		return s, err
	}
	ordonnanceDe := map[int64]int64{} // consultation → ordonnance
	for _, o := range ordonnances {
		if txt(o, "statut") != "redaction" {
			ordonnanceDe[ent(o, "consultation_id")] = ent(o, "_id")
		}
	}
	for _, c := range consultations {
		cd := ConsultationDuGroupe{Date: txt(c, "commence_le"), Medecin: nom("utilisateurs", "nom_complet", ent(c, "medecin_id")),
			EnCours: txt(c, "statut") == "ouverte", Plainte: txt(c, "plainte"), Conduite: txt(c, "conduite"),
			Diagnostics: []DiagnosticDuGroupe{}, Ordonnance: []MedicamentDuGroupe{}}
		diags, err := enfants(db, s.Code, "diagnostics", ent(c, "_id"))
		if err != nil {
			return s, err
		}
		sort.Slice(diags, func(i, j int) bool { return ent(diags[i], "ordre") < ent(diags[j], "ordre") })
		for _, d := range diags {
			cd.Diagnostics = append(cd.Diagnostics, DiagnosticDuGroupe{txt(d, "code"), txt(d, "libelle"), ent(d, "principal") == 1})
		}
		if o, ok := ordonnanceDe[ent(c, "_id")]; ok {
			lignes, err := enfants(db, s.Code, "lignes_ordonnance", o)
			if err != nil {
				return s, err
			}
			sort.Slice(lignes, func(i, j int) bool { return ent(lignes[i], "ordre") < ent(lignes[j], "ordre") })
			for _, l := range lignes {
				cd.Ordonnance = append(cd.Ordonnance, MedicamentDuGroupe{txt(l, "libelle"), txt(l, "posologie"), txt(l, "duree")})
			}
		}
		s.Consultations = append(s.Consultations, cd)
	}
	sort.Slice(s.Consultations, func(i, j int) bool { return s.Consultations[i].Date > s.Consultations[j].Date })

	// Seuls les résultats validés par le laboratoire sont montrés.
	demandes, err := enfants(db, s.Code, "demandes_examens", patient)
	if err != nil {
		return s, err
	}
	for _, d := range demandes {
		analyses, err := enfants(db, s.Code, "analyses", ent(d, "_id"))
		if err != nil {
			return s, err
		}
		for _, a := range analyses {
			if txt(a, "etat") != "valide" {
				continue
			}
			e := ExamenDuGroupe{Numero: txt(a, "numero"), Type: txt(d, "type"), Libelle: txt(d, "libelle"),
				ValideLe: txt(a, "valide_le"), Commentaire: txt(a, "commentaire"), Resultats: []ResultatDuGroupe{}}
			res, err := enfants(db, s.Code, "resultats", ent(a, "_id"))
			if err != nil {
				return s, err
			}
			sort.Slice(res, func(i, j int) bool { return ent(res[i], "ordre") < ent(res[j], "ordre") })
			for _, r := range res {
				e.Resultats = append(e.Resultats, ResultatDuGroupe{txt(r, "parametre"), txt(r, "valeur"), txt(r, "unite"), txt(r, "normale"), txt(r, "anormal")})
			}
			s.Examens = append(s.Examens, e)
		}
	}
	sort.Slice(s.Examens, func(i, j int) bool { return s.Examens[i].ValideLe > s.Examens[j].ValideLe })

	sejours, err := enfants(db, s.Code, "sejours", patient)
	if err != nil {
		return s, err
	}
	for _, se := range sejours {
		sd := SejourDuGroupe{Numero: txt(se, "numero"), AdmisLe: txt(se, "admis_le"), SortiLe: txt(se, "sorti_le"),
			Motif: txt(se, "motif"), Service: nom("services", "nom", ent(se, "service_id")),
			Medecin: nom("utilisateurs", "nom_complet", ent(se, "medecin_id")), ModeSortie: txt(se, "mode_sortie"),
			Operations: []OperationDuGroupe{}}
		crs, err := enfants(db, s.Code, "comptes_rendus_operatoires", ent(se, "_id"))
		if err != nil {
			return s, err
		}
		for _, cr := range crs {
			sd.Operations = append(sd.Operations, OperationDuGroupe{txt(cr, "date_operation"), txt(cr, "acte")})
		}
		s.Sejours = append(s.Sejours, sd)
	}
	sort.Slice(s.Sejours, func(i, j int) bool { return s.Sejours[i].AdmisLe > s.Sejours[j].AdmisLe })
	return s, nil
}

// SiteDOrigine renvoie le nom du site du groupe qui a créé ce dossier,
// d'après la marque au début de son numéro (TS2-2026-00001), ou rien si
// c'est un dossier de ce site.
func SiteDOrigine(db *sql.DB, numero string) string {
	marque, _, ok := strings.Cut(numero, "-")
	if !ok || marque == "" || marque == "KM" {
		return ""
	}
	var nom string
	db.QueryRow(`SELECT nom FROM partage_sites WHERE marque = ?`, marque).Scan(&nom)
	return nom
}
