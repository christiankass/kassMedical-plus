package synchro

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/christiankass/kassmedical-plus/internal/audit"
	"github.com/christiankass/kassmedical-plus/internal/parametres"
	"github.com/christiankass/kassmedical-plus/internal/patients"
)

// Fusion d'un même dossier modifié dans plusieurs sites (multi-sites,
// étape 4).
//
// Le numéro du dossier (TS1-2026-00001) est le même dans tous les sites :
// quand un site ouvre chez lui le dossier d'un patient venu d'un autre
// site (Reprendre), il en fait une copie qui garde ce numéro. Ensuite,
// chaque site travaille sur sa copie, même sans internet.
//
// Pour l'identité et les antécédents (une seule fiche par patient), la
// règle choisie est « la dernière modification gagne, information par
// information » : chaque modification note son heure dans
// champs_modifies, et quand un autre site a modifié une information plus
// tard, sa valeur remplace la nôtre. L'ancienne valeur reste dans le
// journal d'audit.
//
// Le reste du dossier (consultations, ordonnances, résultats, séjours,
// allergies, constantes) s'ajoute sans conflit : chaque site garde ce
// qu'il a écrit, et reçoit ce que les autres ont écrit.

// champsFusionnes sont les informations fusionnées, table par table.
var champsFusionnes = map[string][]string{
	"patients": strings.Fields(`nom post_nom prenom sexe date_naissance lieu_naissance nationalite
		telephone1 telephone2 telephone3 email profession etat_civil ville commune adresse
		contact_nom contact_telephone numero_fosa`),
	"dossiers_medicaux": strings.Fields(`groupe_sanguin electrophorese medecin_traitant antecedents_medicaux
		antecedents_chirurgicaux antecedents_familiaux antecedents_gyneco mode_de_vie`),
}

// cleDeLigne renvoie le numéro de dossier d'une ligne reçue (patients et
// champs_modifies), et son texte de recherche (patients).
func cleDeLigne(l Ligne) (numero, recherche string) {
	if l.Table != "patients" && l.Table != "champs_modifies" {
		return "", ""
	}
	for i, c := range l.Colonnes {
		v, _ := l.Valeurs[i].V.(string)
		switch c {
		case "numero":
			numero = v
		case "recherche":
			if l.Table == "patients" {
				recherche = v
			}
		}
	}
	return numero, recherche
}

// lignePartagee lit une ligne reçue d'un autre site, colonne par colonne.
func lignePartagee(q interface {
	QueryRow(string, ...any) *sql.Row
}, site, tableau string, ligne int64) (map[string]any, error) {
	var donnees string
	err := q.QueryRow(`SELECT donnees FROM partage_lignes WHERE site = ? AND tableau = ? AND ligne = ?`,
		site, tableau, ligne).Scan(&donnees)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return decoder(donnees)
}

func decoder(donnees string) (map[string]any, error) {
	var l struct {
		C []string `json:"c"`
		V []Valeur `json:"v"`
	}
	if err := json.Unmarshal([]byte(donnees), &l); err != nil {
		return nil, err
	}
	m := map[string]any{}
	for i, c := range l.C {
		if i < len(l.V) {
			m[c] = l.V[i].V
		}
	}
	return m, nil
}

// heures lit l'heure de la dernière modification de chaque information
// d'un dossier : chez nous (site vide) ou chez un autre site.
func heures(tx *sql.Tx, site, numero string) (map[string]string, error) {
	h := map[string]string{}
	if site == "" {
		rows, err := tx.Query(`SELECT tableau, colonne, modifie_le FROM champs_modifies WHERE numero = ?`, numero)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var t, c, m string
			if err := rows.Scan(&t, &c, &m); err != nil {
				return nil, err
			}
			h[t+"."+c] = m
		}
		return h, rows.Err()
	}
	rows, err := tx.Query(`SELECT donnees FROM partage_lignes WHERE site = ? AND tableau = 'champs_modifies' AND numero = ?`, site, numero)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var d string
		if err := rows.Scan(&d); err != nil {
			return nil, err
		}
		m, err := decoder(d)
		if err != nil {
			return nil, err
		}
		t, _ := m["tableau"].(string)
		c, _ := m["colonne"].(string)
		quand, _ := m["modifie_le"].(string)
		h[t+"."+c] = quand
	}
	return h, rows.Err()
}

// fusionner prend, pour le dossier de ce numéro, les informations que les
// autres sites ont modifiées plus tard que nous. Sans dossier de ce
// numéro chez nous, il n'y a rien à faire.
func fusionner(tx *sql.Tx, numero string) error {
	var id int64
	err := tx.QueryRow(`SELECT id FROM patients WHERE numero = ?`, numero).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	locales, err := heures(tx, "", numero)
	if err != nil {
		return err
	}
	type source struct {
		site, nom string
		ligne     int64
	}
	var sources []source
	rows, err := tx.Query(`SELECT l.site, coalesce(s.nom, l.site), l.ligne FROM partage_lignes l
		LEFT JOIN partage_sites s ON s.code = l.site
		WHERE l.tableau = 'patients' AND l.numero = ? ORDER BY l.site`, numero)
	if err != nil {
		return err
	}
	for rows.Next() {
		var s source
		if err := rows.Scan(&s.site, &s.nom, &s.ligne); err != nil {
			rows.Close()
			return err
		}
		sources = append(sources, s)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	// La valeur gagnante de chaque information : la plus récente, d'où
	// qu'elle vienne (à égalité, la nôtre reste).
	type gagnant struct {
		quand  string
		valeur any
		site   string
	}
	gagnants := map[string]gagnant{}
	for _, s := range sources {
		h, err := heures(tx, s.site, numero)
		if err != nil {
			return err
		}
		lignes := map[string]map[string]any{}
		for _, t := range []string{"patients", "dossiers_medicaux"} {
			// La fiche des antécédents a pour numéro celui du patient.
			if lignes[t], err = lignePartagee(tx, s.site, t, s.ligne); err != nil {
				return err
			}
		}
		for t, colonnes := range champsFusionnes {
			if lignes[t] == nil {
				continue
			}
			for _, c := range colonnes {
				cle := t + "." + c
				quand, ok := h[cle]
				v, present := lignes[t][c]
				if !ok || !present || quand <= locales[cle] {
					continue
				}
				if g, deja := gagnants[cle]; deja && g.quand >= quand {
					continue
				}
				gagnants[cle] = gagnant{quand, v, s.nom}
			}
		}
	}
	if len(gagnants) == 0 {
		return nil
	}

	// Les déclencheurs notent l'heure du site d'où vient la valeur, pas
	// la nôtre : les sites retombent ainsi tous sur les mêmes heures.
	if _, err := tx.Exec(`DELETE FROM fusion_en_cours`); err != nil {
		return err
	}
	identite := false
	for cle, g := range gagnants {
		t, c, _ := strings.Cut(cle, ".")
		if _, err := tx.Exec(`INSERT INTO fusion_en_cours (horodatage) VALUES (?)`, g.quand); err != nil {
			return err
		}
		var ancien any
		var errL error
		if t == "patients" {
			errL = tx.QueryRow(fmt.Sprintf(`SELECT %s FROM patients WHERE id = ?`, guillemets(c)), id).Scan(&ancien)
			identite = true
		} else {
			if _, err := tx.Exec(`INSERT INTO dossiers_medicaux (patient_id, modifie_le, modifie_par) VALUES (?, ?, ?)
				ON CONFLICT (patient_id) DO NOTHING`, id, g.quand, g.site); err != nil {
				return err
			}
			errL = tx.QueryRow(fmt.Sprintf(`SELECT %s FROM dossiers_medicaux WHERE patient_id = ?`, guillemets(c)), id).Scan(&ancien)
		}
		if errL != nil {
			return errL
		}
		if fmt.Sprint(ancien) != fmt.Sprint(g.valeur) {
			cleLigne := "id"
			if t == "dossiers_medicaux" {
				cleLigne = "patient_id"
			}
			if _, err := tx.Exec(fmt.Sprintf(`UPDATE %s SET %s = ? WHERE %s = ?`, t, guillemets(c), cleLigne), g.valeur, id); err != nil {
				return err
			}
			if _, err := tx.Exec(`INSERT INTO journal_audit (horodatage, identifiant, action, cible, details, adresse_ip)
				VALUES (?, ?, ?, ?, ?, '')`,
				time.Now().UTC().Format(time.RFC3339), g.site, audit.FusionDossier, numero,
				fmt.Sprintf("%s : « %v » remplacé par « %v » (modifié à %s le %s)", c, ancien, g.valeur, g.site, g.quand)); err != nil {
				return err
			}
		} else if _, err := tx.Exec(`INSERT INTO champs_modifies (tableau, numero, colonne, modifie_le) VALUES (?, ?, ?, ?)
			ON CONFLICT (tableau, numero, colonne) DO UPDATE SET modifie_le = excluded.modifie_le`, t, numero, c, g.quand); err != nil {
			return err
		}
		if _, err := tx.Exec(`DELETE FROM fusion_en_cours`); err != nil {
			return err
		}
	}
	if identite {
		return patients.RecalculerRecherche(tx, id)
	}
	return nil
}

// PatientDuGroupe est un patient d'un autre site du groupe, que ce site
// n'a pas encore ouvert chez lui.
type PatientDuGroupe struct {
	Site          string `json:"site"`
	SiteNom       string `json:"siteNom"`
	Ligne         int64  `json:"ligne"`
	Numero        string `json:"numero"`
	NomComplet    string `json:"nomComplet"`
	Sexe          string `json:"sexe"`
	DateNaissance string `json:"dateNaissance"`
	Telephone     string `json:"telephone"`
}

// ChercherDansLeGroupe cherche les patients des autres sites du groupe
// dont le nom, le numéro ou un téléphone contient tous les mots de q.
// Les patients déjà ouverts ici ne sont pas repris : la recherche
// habituelle les trouve.
func ChercherDansLeGroupe(db *sql.DB, q string) ([]PatientDuGroupe, error) {
	mots := strings.Fields(parametres.Cle(q))
	res := []PatientDuGroupe{}
	if len(mots) == 0 {
		return res, nil
	}
	requete := `SELECT l.site, coalesce(s.nom, l.site), l.ligne, l.donnees FROM partage_lignes l
		LEFT JOIN partage_sites s ON s.code = l.site
		WHERE l.tableau = 'patients' AND l.numero NOT IN (SELECT numero FROM patients)`
	var args []any
	for _, mot := range mots {
		mot = strings.TrimLeft(mot, "+")
		if mot == "" {
			continue
		}
		requete += ` AND l.recherche LIKE ? ESCAPE '\'`
		r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
		args = append(args, "%"+r.Replace(mot)+"%")
	}
	requete += ` ORDER BY l.site, l.ligne DESC LIMIT 20`
	rows, err := db.Query(requete, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var p PatientDuGroupe
		var d string
		if err := rows.Scan(&p.Site, &p.SiteNom, &p.Ligne, &d); err != nil {
			return nil, err
		}
		m, err := decoder(d)
		if err != nil {
			return nil, err
		}
		if actif, ok := m["actif"].(int64); ok && actif == 0 {
			continue
		}
		texte := func(c string) string { s, _ := m[c].(string); return s }
		p.Numero, p.Sexe, p.DateNaissance, p.Telephone = texte("numero"), texte("sexe"), texte("date_naissance"), texte("telephone1")
		p.NomComplet = strings.Join(strings.Fields(strings.ToUpper(texte("nom"))+" "+texte("post_nom")+" "+texte("prenom")), " ")
		res = append(res, p)
	}
	return res, rows.Err()
}

// ErrDossierInconnu signale un dossier d'un autre site qu'on n'a pas reçu.
var ErrDossierInconnu = errors.New("dossier inconnu dans le groupe")

// Reprendre ouvre chez nous le dossier d'un patient venu d'un autre site
// du groupe : une copie qui garde son numéro, avec son identité et ses
// antécédents. Si le dossier est déjà ouvert ici, il le renvoie.
func Reprendre(db *sql.DB, site string, ligne int64, auteur string) (int64, error) {
	tx, err := db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	p, err := lignePartagee(tx, site, "patients", ligne)
	if err != nil {
		return 0, err
	}
	if p == nil {
		return 0, ErrDossierInconnu
	}
	texte := func(m map[string]any, c string) string { s, _ := m[c].(string); return s }
	numero := texte(p, "numero")
	var id int64
	err = tx.QueryRow(`SELECT id FROM patients WHERE numero = ?`, numero).Scan(&id)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	maintenant := time.Now().UTC().Format(time.RFC3339)
	colonnes := append([]string{"numero", "ancien_numero"}, champsFusionnes["patients"]...)
	valeurs := []any{}
	for _, c := range colonnes {
		valeurs = append(valeurs, texte(p, c))
	}
	colonnes = append(colonnes, "cree_le", "cree_par", "modifie_le")
	valeurs = append(valeurs, maintenant, auteur, maintenant)
	res, err := tx.Exec(fmt.Sprintf(`INSERT INTO patients (%s) VALUES (?%s)`,
		strings.Join(colonnes, ", "), strings.Repeat(", ?", len(colonnes)-1)), valeurs...)
	if err != nil {
		return 0, err
	}
	id, _ = res.LastInsertId()
	if _, err := tx.Exec(`INSERT INTO prises_en_charge (patient_id, organisme_id, depuis, enregistre_par)
		VALUES (?, NULL, ?, ?)`, id, maintenant, auteur); err != nil {
		return 0, err
	}
	d, err := lignePartagee(tx, site, "dossiers_medicaux", ligne)
	if err != nil {
		return 0, err
	}
	if d != nil {
		// Les heures de ces antécédents sont celles de l'autre site :
		// fusionner les note juste après.
		if _, err := tx.Exec(`INSERT INTO fusion_en_cours (horodatage) VALUES ('0')`); err != nil {
			return 0, err
		}
		colonnes := append([]string{"patient_id"}, champsFusionnes["dossiers_medicaux"]...)
		valeurs := []any{id}
		for _, c := range colonnes[1:] {
			valeurs = append(valeurs, texte(d, c))
		}
		colonnes = append(colonnes, "modifie_le", "modifie_par")
		valeurs = append(valeurs, maintenant, auteur)
		if _, err := tx.Exec(fmt.Sprintf(`INSERT INTO dossiers_medicaux (%s) VALUES (?%s)`,
			strings.Join(colonnes, ", "), strings.Repeat(", ?", len(colonnes)-1)), valeurs...); err != nil {
			return 0, err
		}
		if _, err := tx.Exec(`DELETE FROM fusion_en_cours`); err != nil {
			return 0, err
		}
		if _, err := tx.Exec(`DELETE FROM champs_modifies WHERE numero = ? AND modifie_le = '0'`, numero); err != nil {
			return 0, err
		}
	}
	if err := patients.RecalculerRecherche(tx, id); err != nil {
		return 0, err
	}
	if err := fusionner(tx, numero); err != nil {
		return 0, err
	}
	return id, tx.Commit()
}
