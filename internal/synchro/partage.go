package synchro

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/christiankass/kassmedical-plus/internal/statistiques"
)

// Partage entre les sites d'un même groupe (multi-sites, étape 3).
//
// Choix de christian (27/10/2026) : le dossier médical est partagé entre
// les sites du groupe ; la caisse, la pharmacie et le stock restent
// propres à chaque site.
//
// Chaque site continue d'envoyer ses données au serveur en ligne. Sur le
// serveur en ligne, des déclencheurs notent dans groupe_journal chaque
// ligne du dossier médical reçue d'un site. Les autres sites du groupe
// viennent ensuite chercher ces lignes, et les gardent à part, dans
// partage_lignes, sans les mélanger à leurs propres données : les numéros
// des lignes se répètent d'un site à l'autre. Ces copies ne sont jamais
// modifiées par le site qui les reçoit.

// partagees sont les tables du dossier médical envoyées aux autres
// sites, avec, pour quelques-unes, les seules colonnes envoyées (nil :
// toutes). Les tables de référence (comptes, catalogue d'examens, lits)
// servent à afficher les noms des médecins, des examens et des lits.
var partagees = map[string][]string{
	"patients":                   nil,
	"prises_en_charge":           nil,
	"dossiers_medicaux":          nil,
	"allergies":                  nil,
	"constantes":                 nil,
	"documents":                  nil,
	"consultations":              nil,
	"diagnostics":                nil,
	"demandes_examens":           nil,
	"avis":                       nil,
	"ordonnances":                nil,
	"lignes_ordonnance":          nil,
	"analyses":                   nil,
	"resultats":                  nil,
	"sejours":                    nil,
	"prescriptions_sejour":       nil,
	"administrations":            nil,
	"observations_sejour":        nil,
	"comptes_rendus_operatoires": nil,
	"champs_modifies":            nil, // heure de chaque modification (étape 4)
	// Comptes : un seul compte par personne pour le groupe (étape 7). Le
	// mot de passe ne part que sous forme d'empreinte (bcrypt) ; jamais
	// les essais de connexion.
	"utilisateurs":      {"id", "identifiant", "nom_complet", "role", "actif", "mot_de_passe_hash", "mdp_modifie_le", "compte_groupe"},
	"services":          nil,
	"examens":           nil,
	"parametres_examen": nil,
	"lits":              nil,
	"organismes":        nil,
}

// reprises renvoient une fois toutes les lignes d'une table dont on
// partage de nouvelles colonnes.
var reprises = map[string]string{
	"comptes-du-groupe": "utilisateurs", // étape 7 : identifiant et mot de passe
}

// Partagee dit si la table est envoyée aux autres sites du groupe.
func Partagee(table string) bool {
	_, ok := partagees[table]
	return ok
}

// PreparerGroupe pose, sur une copie du serveur en ligne, les
// déclencheurs qui notent dans groupe_journal les lignes partagées.
// À la création du journal, toutes les lignes déjà reçues y sont notées :
// un site qui rejoint un groupe reçoit donc tout le dossier de ses voisins.
func PreparerGroupe(db *sql.DB) error {
	var existe int
	if err := db.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = 'groupe_journal'`).Scan(&existe); err != nil {
		return err
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if existe == 0 {
		if _, err := tx.Exec(`CREATE TABLE groupe_journal (
			seq     INTEGER PRIMARY KEY AUTOINCREMENT,
			tableau TEXT NOT NULL,
			ligne   INTEGER NOT NULL
		)`); err != nil {
			return err
		}
	}
	l, err := tables(tx)
	if err != nil {
		return err
	}
	for _, t := range l {
		if !Partagee(t) {
			continue
		}
		nomT := strings.ReplaceAll(t, "'", "''")
		for _, d := range []struct{ quand, ligne string }{
			{"INSERT", "NEW.rowid"}, {"UPDATE", "NEW.rowid"}, {"DELETE", "OLD.rowid"},
		} {
			nom := guillemets("groupe_" + t + "_" + strings.ToLower(d.quand))
			if _, err := tx.Exec(fmt.Sprintf(
				`CREATE TRIGGER IF NOT EXISTS %s AFTER %s ON %s BEGIN INSERT INTO groupe_journal (tableau, ligne) VALUES ('%s', %s); END`,
				nom, d.quand, guillemets(t), nomT, d.ligne)); err != nil {
				return fmt.Errorf("déclencheur du groupe sur %s : %w", t, err)
			}
		}
		if existe == 0 {
			if _, err := tx.Exec(fmt.Sprintf(`INSERT INTO groupe_journal (tableau, ligne) SELECT '%s', rowid FROM %s`,
				nomT, guillemets(t))); err != nil {
				return err
			}
		}
	}
	// Des colonnes partagées ajoutées après coup : les lignes déjà reçues
	// repartent une fois vers les autres sites.
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS groupe_reprises (nom TEXT PRIMARY KEY)`); err != nil {
		return err
	}
	for nom, t := range reprises {
		res, err := tx.Exec(`INSERT OR IGNORE INTO groupe_reprises (nom) VALUES (?)`, nom)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 || existe == 0 {
			continue
		}
		if _, err := tx.Exec(fmt.Sprintf(`INSERT INTO groupe_journal (tableau, ligne) SELECT '%s', rowid FROM %s`,
			t, guillemets(t))); err != nil && !strings.Contains(err.Error(), "no such table") {
			return err
		}
	}
	// Une ligne modifiée plusieurs fois n'a besoin que de sa dernière note.
	if _, err := tx.Exec(`DELETE FROM groupe_journal WHERE seq NOT IN
		(SELECT max(seq) FROM groupe_journal GROUP BY tableau, ligne)`); err != nil {
		return err
	}
	return tx.Commit()
}

// LignePartagee est une ligne d'un autre site du groupe.
type LignePartagee struct {
	Site string `json:"s"`
	Seq  int64  `json:"n"`
	Ligne
}

// SiteDuGroupe est un autre site du même groupe.
type SiteDuGroupe struct {
	Code   string `json:"code"`
	Nom    string `json:"nom"`
	Marque string `json:"marque"`
	// Chiffres du site (ce mois-ci et le précédent) pour les statistiques
	// du groupe, et date de sa dernière copie reçue par le serveur en ligne.
	Chiffres []*statistiques.Resume `json:"chiffres,omitempty"`
	CopieDu  string                 `json:"copieDu,omitempty"`
}

// DemandeGroupe est ce que le site demande au serveur en ligne : où il en
// est pour chacun des autres sites.
type DemandeGroupe struct {
	Clinique string           `json:"clinique"`
	Curseurs map[string]int64 `json:"curseurs"`
}

// ReponseGroupe est ce que le serveur en ligne renvoie : les autres sites
// du groupe, et un paquet de leurs lignes partagées.
type ReponseGroupe struct {
	Groupe string          `json:"groupe"`
	Sites  []SiteDuGroupe  `json:"sites"`
	Lignes []LignePartagee `json:"lignes"`
	Suite  bool            `json:"suite"` // il reste des lignes à envoyer
}

// LignesDuGroupe lit, dans la copie d'un site sur le serveur en ligne, les
// lignes partagées notées après le curseur, dans la limite de max lignes
// et d'environ taille octets. Il renvoie aussi s'il en reste.
func LignesDuGroupe(db *sql.DB, site string, curseur int64, max, taille int) ([]LignePartagee, bool, error) {
	rows, err := db.Query(`SELECT tableau, ligne, max(seq) AS m FROM groupe_journal WHERE seq > ?
		GROUP BY tableau, ligne ORDER BY m LIMIT ?`, curseur, max+1)
	if err != nil && strings.Contains(err.Error(), "no such table") {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	type entree struct {
		table string
		ligne int64
		m     int64
	}
	var entrees []entree
	for rows.Next() {
		var e entree
		if err := rows.Scan(&e.table, &e.ligne, &e.m); err != nil {
			rows.Close()
			return nil, false, err
		}
		entrees = append(entrees, e)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, false, err
	}
	suite := len(entrees) > max
	if suite {
		entrees = entrees[:max]
	}
	var res []LignePartagee
	total := 0
	for _, e := range entrees {
		l, n, err := lireLigne(db, e.table, e.ligne)
		if err != nil {
			return nil, false, err
		}
		if total+n > taille && len(res) > 0 {
			return res, true, nil
		}
		total += n
		res = append(res, LignePartagee{Site: site, Seq: e.m, Ligne: filtrer(l)})
	}
	return res, suite, nil
}

// filtrer ne garde que les colonnes partagées de la ligne.
func filtrer(l Ligne) Ligne {
	garder := partagees[l.Table]
	if garder == nil || len(l.Colonnes) == 0 {
		return l
	}
	ok := map[string]bool{}
	for _, c := range garder {
		ok[c] = true
	}
	f := Ligne{Table: l.Table, ID: l.ID}
	for i, c := range l.Colonnes {
		if ok[c] {
			f.Colonnes = append(f.Colonnes, c)
			f.Valeurs = append(f.Valeurs, l.Valeurs[i])
		}
	}
	return f
}

// RangerDuGroupe garde dans la base du site ce que le serveur en ligne a
// renvoyé. Les sites qui ont quitté le groupe sont oubliés, avec leurs
// lignes.
func RangerDuGroupe(db *sql.DB, r *ReponseGroupe) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	maintenant := time.Now().UTC().Format(time.RFC3339)
	if _, err := tx.Exec(`UPDATE synchro_etat SET groupe = ? WHERE id = 1`, r.Groupe); err != nil {
		return err
	}
	presents := []any{}
	marques := []string{}
	for _, s := range r.Sites {
		chiffres := ""
		if len(s.Chiffres) > 0 {
			b, err := json.Marshal(s.Chiffres)
			if err != nil {
				return err
			}
			chiffres = string(b)
		}
		if _, err := tx.Exec(`INSERT INTO partage_sites (code, nom, marque, recu_le, chiffres, copie_du) VALUES (?, ?, ?, ?, ?, ?)
			ON CONFLICT (code) DO UPDATE SET nom = excluded.nom, marque = excluded.marque, recu_le = excluded.recu_le,
				chiffres = excluded.chiffres, copie_du = excluded.copie_du`,
			s.Code, s.Nom, s.Marque, maintenant, chiffres, s.CopieDu); err != nil {
			return err
		}
		presents = append(presents, s.Code)
		marques = append(marques, "?")
	}
	absents := `SELECT code FROM partage_sites`
	if len(presents) > 0 {
		absents += ` WHERE code NOT IN (` + strings.Join(marques, ", ") + `)`
	}
	if _, err := tx.Exec(`DELETE FROM partage_lignes WHERE site IN (`+absents+`)`, presents...); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM partage_sites WHERE code IN (`+absents+`)`, presents...); err != nil {
		return err
	}
	aFusionner, comptes := map[string]bool{}, false
	for _, l := range r.Lignes {
		comptes = comptes || l.Table == "utilisateurs"
		if len(l.Colonnes) == 0 {
			if _, err := tx.Exec(`DELETE FROM partage_lignes WHERE site = ? AND tableau = ? AND ligne = ?`,
				l.Site, l.Table, l.ID); err != nil {
				return err
			}
		} else {
			if len(l.Colonnes) != len(l.Valeurs) {
				return fmt.Errorf("%s n° %d du site %s : ligne mal formée", l.Table, l.ID, l.Site)
			}
			donnees, err := json.Marshal(struct {
				C []string `json:"c"`
				V []Valeur `json:"v"`
			}{l.Colonnes, l.Valeurs})
			if err != nil {
				return err
			}
			numero, recherche := cleDeLigne(l.Ligne)
			if _, err := tx.Exec(`INSERT OR REPLACE INTO partage_lignes (site, tableau, ligne, donnees, numero, recherche, parent)
				VALUES (?, ?, ?, ?, ?, ?, ?)`, l.Site, l.Table, l.ID, string(donnees), numero, recherche, parentDeLigne(l.Ligne)); err != nil {
				return err
			}
			if numero != "" {
				aFusionner[numero] = true
			}
		}
		if _, err := tx.Exec(`UPDATE partage_sites SET curseur = max(curseur, ?) WHERE code = ?`, l.Seq, l.Site); err != nil {
			return err
		}
	}
	// Les dossiers que ce site a aussi ouverts chez lui prennent les
	// modifications les plus récentes des autres sites.
	for numero := range aFusionner {
		if err := fusionner(tx, numero); err != nil {
			return fmt.Errorf("fusion du dossier %s : %w", numero, err)
		}
	}
	// Les comptes ouverts dans plusieurs sites prennent le mot de passe le
	// plus récent (étape 7).
	if comptes {
		if err := fusionnerComptes(tx); err != nil {
			return fmt.Errorf("comptes du groupe : %w", err)
		}
	}
	return tx.Commit()
}

// curseurs lit où en est le site pour chacun des autres sites.
func curseurs(db *sql.DB) (map[string]int64, error) {
	rows, err := db.Query(`SELECT code, curseur FROM partage_sites`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	c := map[string]int64{}
	for rows.Next() {
		var code string
		var n int64
		if err := rows.Scan(&code, &n); err != nil {
			return nil, err
		}
		c[code] = n
	}
	return c, rows.Err()
}

// recevoirGroupe va chercher sur le serveur en ligne les dossiers des
// autres sites du groupe (dans la limite de PaquetsMax paquets).
func recevoirGroupe(ctx context.Context, client *http.Client, db *sql.DB, code, adresse, cle string) error {
	for range PaquetsMax {
		c, err := curseurs(db)
		if err != nil {
			return err
		}
		r, err := demanderGroupe(ctx, client, adresse, cle, &DemandeGroupe{Clinique: code, Curseurs: c})
		if err != nil || r == nil {
			return err
		}
		if err := RangerDuGroupe(db, r); err != nil {
			return err
		}
		if !r.Suite {
			return nil
		}
	}
	return nil
}

func demanderGroupe(ctx context.Context, client *http.Client, adresse, cle string, d *DemandeGroupe) (*ReponseGroupe, error) {
	corps, err := json.Marshal(d)
	if err != nil {
		return nil, err
	}
	ctx, annuler := context.WithTimeout(ctx, 2*time.Minute)
	defer annuler()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, adresse+"/api/synchro/groupe", bytes.NewReader(corps))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+cle)
	req.Header.Set("Content-Type", "application/json")
	rep, err := client.Do(req)
	if errors.Is(err, ErrCertificat) {
		return nil, ErrCertificat
	}
	if err != nil {
		return nil, errors.New("serveur en ligne injoignable (pas d'internet ?)")
	}
	defer rep.Body.Close()
	// Un serveur en ligne d'avant les groupes ne connaît pas cette adresse.
	if rep.StatusCode == http.StatusNotFound {
		return nil, nil
	}
	brut, err := io.ReadAll(io.LimitReader(rep.Body, 64<<20))
	if err != nil {
		return nil, err
	}
	if rep.StatusCode != http.StatusOK {
		var e struct {
			Erreur string `json:"erreur"`
		}
		if json.Unmarshal(brut, &e) == nil && e.Erreur != "" {
			return nil, errors.New(e.Erreur)
		}
		return nil, fmt.Errorf("le serveur en ligne répond %d", rep.StatusCode)
	}
	var r ReponseGroupe
	if err := json.Unmarshal(brut, &r); err != nil {
		return nil, fmt.Errorf("réponse illisible du serveur en ligne : %w", err)
	}
	return &r, nil
}

// SitePartage résume ce que le site a reçu d'un autre site du groupe.
type SitePartage struct {
	Code     string `json:"code"`
	Nom      string `json:"nom"`
	Marque   string `json:"marque"`
	Patients int    `json:"patients"`
	RecuLe   string `json:"recuLe"`
}

// SitesPartages liste les autres sites du groupe et ce qu'on en a reçu.
func SitesPartages(db *sql.DB) ([]SitePartage, error) {
	rows, err := db.Query(`SELECT s.code, s.nom, s.marque, s.recu_le,
		(SELECT count(*) FROM partage_lignes l WHERE l.site = s.code AND l.tableau = 'patients')
		FROM partage_sites s ORDER BY s.nom`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	l := []SitePartage{}
	for rows.Next() {
		var s SitePartage
		if err := rows.Scan(&s.Code, &s.Nom, &s.Marque, &s.RecuLe, &s.Patients); err != nil {
			return nil, err
		}
		l = append(l, s)
	}
	return l, rows.Err()
}
