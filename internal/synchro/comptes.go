package synchro

import (
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/christiankass/kassmedical-plus/internal/audit"
	"github.com/christiankass/kassmedical-plus/internal/roles"
)

// Un seul compte par personne pour tout le groupe (multi-sites, étape 7).
//
// Choix de christian (27/10/2026) : une personne qui travaille dans
// plusieurs sites a un seul compte, avec les sites où elle travaille.
//
// Le compte est créé dans un site. Le directeur d'un autre site lui
// « donne accès » à son site : le compte y est recopié avec le même
// identifiant et le même mot de passe, et le rôle choisi par ce
// directeur. Les deux comptes restent reliés par la clé du compte
// d'origine (« ts1:12 ») : quand le mot de passe change dans un site
// (espace administrateur), les autres sites prennent le nouveau à la
// synchronisation suivante. Le rôle et l'activation restent propres à
// chaque site.

// ErrCompteInconnu : le compte demandé n'a pas été reçu des autres sites.
var ErrCompteInconnu = errors.New("compte inconnu")

// ErrIdentifiantPris : un autre compte de ce site porte déjà cet
// identifiant.
var ErrIdentifiantPris = errors.New("identifiant déjà pris")

// CompteDuGroupe est un compte d'un autre site du groupe.
type CompteDuGroupe struct {
	Site            string `json:"site"`
	SiteNom         string `json:"siteNom"`
	Ligne           int64  `json:"ligne"`
	Identifiant     string `json:"identifiant"`
	NomComplet      string `json:"nomComplet"`
	Role            string `json:"role"`
	IdentifiantPris bool   `json:"identifiantPris"` // un autre compte d'ici porte cet identifiant
}

// cleCompte est la clé d'un compte dans tout le groupe : celle du compte
// d'origine.
func cleCompte(site string, id int64, compteGroupe string) string {
	if compteGroupe != "" {
		return compteGroupe
	}
	return site + ":" + strconv.FormatInt(id, 10)
}

func codeDuSite(q Requete) (string, error) {
	var code string
	err := q.QueryRow(`SELECT code FROM clinique LIMIT 1`).Scan(&code)
	return code, err
}

// Requete lit une ligne (base ou transaction).
type Requete interface {
	QueryRow(string, ...any) *sql.Row
	Query(string, ...any) (*sql.Rows, error)
}

type compteRecu struct {
	CompteDuGroupe
	cle, hash, quand string
	actif            bool
}

// comptesRecus lit les comptes reçus des autres sites.
func comptesRecus(q Requete) ([]compteRecu, error) {
	rows, err := q.Query(`SELECT l.site, coalesce(s.nom, l.site), l.ligne, l.donnees FROM partage_lignes l
		LEFT JOIN partage_sites s ON s.code = l.site WHERE l.tableau = 'utilisateurs'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var l []compteRecu
	for rows.Next() {
		var c compteRecu
		var d string
		if err := rows.Scan(&c.Site, &c.SiteNom, &c.Ligne, &d); err != nil {
			return nil, err
		}
		m, err := decoder(d)
		if err != nil {
			return nil, err
		}
		texte := func(k string) string { s, _ := m[k].(string); return s }
		c.Identifiant, c.NomComplet, c.Role = texte("identifiant"), texte("nom_complet"), texte("role")
		c.hash, c.quand = texte("mot_de_passe_hash"), texte("mdp_modifie_le")
		c.cle = cleCompte(c.Site, c.Ligne, texte("compte_groupe"))
		switch a := m["actif"].(type) {
		case int64:
			c.actif = a != 0
		case float64:
			c.actif = a != 0
		case bool:
			c.actif = a
		}
		if c.Identifiant == "" || c.hash == "" {
			continue // reçu avant l'étape 7 : pas encore de quoi ouvrir le compte
		}
		l = append(l, c)
	}
	return l, rows.Err()
}

// clesLocales donne la clé de groupe de chaque compte de ce site.
func clesLocales(q Requete) (map[string]int64, map[string]int64, error) {
	code, err := codeDuSite(q)
	if err != nil {
		return nil, nil, err
	}
	rows, err := q.Query(`SELECT id, identifiant, compte_groupe FROM utilisateurs`)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	cles, identifiants := map[string]int64{}, map[string]int64{}
	for rows.Next() {
		var id int64
		var ident, cg string
		if err := rows.Scan(&id, &ident, &cg); err != nil {
			return nil, nil, err
		}
		cles[cleCompte(code, id, cg)] = id
		identifiants[strings.ToLower(ident)] = id
	}
	return cles, identifiants, rows.Err()
}

// PersonnelDuGroupe liste les comptes actifs des autres sites qui n'ont
// pas encore accès à ce site. Une même personne déjà ouverte dans
// plusieurs autres sites n'apparaît qu'une fois.
func PersonnelDuGroupe(db *sql.DB) ([]CompteDuGroupe, error) {
	recus, err := comptesRecus(db)
	if err != nil {
		return nil, err
	}
	cles, identifiants, err := clesLocales(db)
	if err != nil {
		return nil, err
	}
	vus := map[string]bool{}
	l := []CompteDuGroupe{}
	for _, c := range recus {
		if !c.actif || vus[c.cle] {
			continue
		}
		if _, ici := cles[c.cle]; ici {
			continue
		}
		vus[c.cle] = true
		_, c.IdentifiantPris = identifiants[strings.ToLower(c.Identifiant)]
		l = append(l, c.CompteDuGroupe)
	}
	return l, nil
}

// DonnerAcces ouvre dans ce site le compte d'un autre site du groupe,
// avec le rôle choisi ici. Le compte garde son identifiant et son mot de
// passe. S'il est déjà ouvert ici, son numéro est renvoyé.
func DonnerAcces(db *sql.DB, site string, ligne int64, role roles.Role, auteur string) (int64, error) {
	if !roles.Valide(role) {
		return 0, fmt.Errorf("rôle inconnu : %q", role)
	}
	tx, err := db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	recus, err := comptesRecus(tx)
	if err != nil {
		return 0, err
	}
	var c *compteRecu
	for i := range recus {
		if recus[i].Site == site && recus[i].Ligne == ligne {
			c = &recus[i]
		}
	}
	if c == nil {
		return 0, ErrCompteInconnu
	}
	cles, identifiants, err := clesLocales(tx)
	if err != nil {
		return 0, err
	}
	if id, ici := cles[c.cle]; ici {
		return id, nil
	}
	if _, pris := identifiants[strings.ToLower(c.Identifiant)]; pris {
		return 0, ErrIdentifiantPris
	}
	maintenant := time.Now().UTC().Format(time.RFC3339)
	res, err := tx.Exec(`INSERT INTO utilisateurs (identifiant, nom_complet, role, mot_de_passe_hash, cree_le, compte_groupe, mdp_modifie_le)
		VALUES (?, ?, ?, ?, ?, ?, ?)`, c.Identifiant, c.NomComplet, string(role), c.hash, maintenant, c.cle, c.quand)
	if err != nil {
		return 0, err
	}
	id, _ := res.LastInsertId()
	if _, err := tx.Exec(`INSERT INTO journal_audit (horodatage, identifiant, action, cible, details, adresse_ip)
		VALUES (?, ?, ?, ?, ?, '')`, maintenant, auteur, audit.AccesGroupe, c.Identifiant,
		fmt.Sprintf("compte de %s (%s) ouvert ici, rôle %s", c.NomComplet, c.SiteNom, role)); err != nil {
		return 0, err
	}
	// Le mot de passe a peut-être déjà changé dans un troisième site.
	if err := fusionnerComptes(tx); err != nil {
		return 0, err
	}
	return id, tx.Commit()
}

// fusionnerComptes donne à chaque compte relié à un autre site le mot de
// passe le plus récent du groupe. Les sessions ouvertes avec l'ancien
// sont fermées.
func fusionnerComptes(tx *sql.Tx) error {
	recus, err := comptesRecus(tx)
	if err != nil {
		return err
	}
	if len(recus) == 0 {
		return nil
	}
	cles, _, err := clesLocales(tx)
	if err != nil {
		return err
	}
	plusRecent := map[string]compteRecu{}
	for _, c := range recus {
		if _, ici := cles[c.cle]; !ici || c.quand == "" {
			continue
		}
		if p, ok := plusRecent[c.cle]; !ok || c.quand > p.quand {
			plusRecent[c.cle] = c
		}
	}
	for cle, c := range plusRecent {
		id := cles[cle]
		var quand, hash, ident string
		if err := tx.QueryRow(`SELECT mdp_modifie_le, mot_de_passe_hash, identifiant FROM utilisateurs WHERE id = ?`, id).
			Scan(&quand, &hash, &ident); err != nil {
			return err
		}
		if c.quand <= quand || c.hash == hash {
			continue
		}
		if _, err := tx.Exec(`UPDATE utilisateurs SET mot_de_passe_hash = ?, mdp_modifie_le = ?, echecs_connexion = 0, bloque_jusqua = NULL
			WHERE id = ?`, c.hash, c.quand, id); err != nil {
			return err
		}
		if _, err := tx.Exec(`DELETE FROM sessions WHERE utilisateur_id = ?`, id); err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT INTO journal_audit (horodatage, identifiant, action, cible, details, adresse_ip)
			VALUES (?, ?, ?, ?, ?, '')`, time.Now().UTC().Format(time.RFC3339), c.SiteNom, audit.MotDePasseGroupe, ident,
			fmt.Sprintf("mot de passe changé à %s le %s", c.SiteNom, c.quand)); err != nil {
			return err
		}
	}
	return nil
}
