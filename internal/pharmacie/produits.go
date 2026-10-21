// Package pharmacie gère la pharmacie de la clinique : le catalogue des
// produits, les livraisons reçues, le stock lot par lot, la délivrance
// des ordonnances, la vente au comptoir et les alertes de rupture et de
// péremption.
//
// Le stock est toujours compté dans l'unité de vente du produit
// (comprimé, flacon, boîte…). On sort toujours d'abord le lot qui périme
// le premier, et jamais un lot périmé.
package pharmacie

import (
	"database/sql"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/christiankass/kassmedical-plus/internal/parametres"
)

// ErreurSaisie est une erreur due à la saisie, montrable telle quelle.
type ErreurSaisie = parametres.ErreurSaisie

// ErrIntrouvable signale un produit, un lot ou une ordonnance inconnus.
var ErrIntrouvable = errors.New("introuvable")

// maintenant est remplacée dans les tests.
var maintenant = time.Now

func horodatage() string { return maintenant().UTC().Format(time.RFC3339) }

// aujourdhui renvoie la date locale du jour, AAAA-MM-JJ.
func aujourdhui() string { return maintenant().Format(time.DateOnly) }

// JoursAlertePeremption : un lot qui périme dans moins de jours que cela
// est signalé.
const JoursAlertePeremption = 90

// Produit est un produit du catalogue, avec son stock.
type Produit struct {
	ID            int64  `json:"id"`
	Code          string `json:"code"`
	Nom           string `json:"nom"`
	Generique     string `json:"generique"`
	Dosage        string `json:"dosage"`
	Forme         string `json:"forme"`
	Famille       string `json:"famille"`
	Unite         string `json:"unite"`
	PrixVente     int64  `json:"prixVente"`
	StockSecurite int64  `json:"stockSecurite"`
	Actif         bool   `json:"actif"`
	// Stock utilisable : lots non périmés.
	Stock int64 `json:"stock"`
	// Quantité dans des lots périmés, à retirer des rayons.
	Perime int64 `json:"perime"`
	// Date de péremption la plus proche parmi les lots en stock.
	ProchainePeremption string `json:"prochainePeremption"`
}

// Libelle est le nom affiché sur une ordonnance : « Amoxicilline 500 mg
// gélule ».
func (p Produit) Libelle() string {
	l := p.Nom
	for _, s := range []string{p.Dosage, p.Forme} {
		if s != "" && !strings.Contains(strings.ToLower(l), strings.ToLower(s)) {
			l += " " + s
		}
	}
	return l
}

const champsProduit = `p.id, p.code, p.nom, p.generique, p.dosage, p.forme, p.famille, p.unite, p.prix_vente,
	p.stock_securite, p.actif,
	coalesce((SELECT sum(quantite) FROM lots WHERE produit_id = p.id AND peremption >= ?1), 0),
	coalesce((SELECT sum(quantite) FROM lots WHERE produit_id = p.id AND peremption < ?1), 0),
	coalesce((SELECT min(peremption) FROM lots WHERE produit_id = p.id AND quantite > 0), '')`

func scannerProduit(s interface{ Scan(...any) error }) (Produit, error) {
	var p Produit
	err := s.Scan(&p.ID, &p.Code, &p.Nom, &p.Generique, &p.Dosage, &p.Forme, &p.Famille, &p.Unite, &p.PrixVente,
		&p.StockSecurite, &p.Actif, &p.Stock, &p.Perime, &p.ProchainePeremption)
	return p, err
}

// Produits renvoie le catalogue, trié par nom. q filtre sur le code, le
// nom, le nom générique, le dosage ou la famille, sans tenir compte des
// accents (« artem » retrouve « Artéméther »).
func Produits(db *sql.DB, q string, inactifs bool) ([]Produit, error) {
	requete := `SELECT ` + champsProduit + ` FROM produits p WHERE 1 = 1`
	if !inactifs {
		requete += ` AND p.actif = 1`
	}
	rows, err := db.Query(requete+` ORDER BY p.nom COLLATE NOCASE, p.dosage`, aujourdhui())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	mots := strings.Fields(parametres.Cle(q))
	res := []Produit{}
	for rows.Next() && len(res) < 500 {
		p, err := scannerProduit(rows)
		if err != nil {
			return nil, err
		}
		if correspond(p, mots) {
			res = append(res, p)
		}
	}
	return res, rows.Err()
}

func correspond(p Produit, mots []string) bool {
	texte := parametres.Cle(strings.Join([]string{p.Code, p.Nom, p.Generique, p.Dosage, p.Famille}, " "))
	for _, m := range mots {
		if !strings.Contains(texte, m) {
			return false
		}
	}
	return true
}

// LireProduit renvoie un produit avec son stock.
func LireProduit(db *sql.DB, id int64) (*Produit, error) {
	p, err := scannerProduit(db.QueryRow(`SELECT `+champsProduit+` FROM produits p WHERE p.id = ?2`, aujourdhui(), id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrIntrouvable
	}
	return &p, err
}

var codeValide = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,31}$`)

func (p *Produit) nettoyer() error {
	for _, v := range []*string{&p.Code, &p.Nom, &p.Generique, &p.Dosage, &p.Forme, &p.Famille, &p.Unite} {
		*v = strings.Join(strings.Fields(*v), " ")
		if utf8.RuneCountInString(*v) > 120 {
			return ErreurSaisie("Un des champs du produit est trop long (120 caractères au maximum).")
		}
	}
	p.Code = strings.ToUpper(p.Code)
	switch {
	case p.Nom == "":
		return ErreurSaisie("Le nom du produit est obligatoire.")
	case !codeValide.MatchString(p.Code):
		return ErreurSaisie("Le code du produit est obligatoire : lettres, chiffres, points ou tirets, sans espace (par exemple PARA500).")
	case p.PrixVente < 0:
		return ErreurSaisie("Le prix de vente ne peut pas être négatif.")
	case p.StockSecurite < 0:
		return ErreurSaisie("Le stock de sécurité ne peut pas être négatif.")
	}
	if p.Unite == "" {
		p.Unite = "unité"
	}
	return nil
}

// EnregistrerProduit crée le produit (ID 0) ou le modifie, et renvoie son
// identifiant.
func EnregistrerProduit(db *sql.DB, p Produit) (int64, error) {
	if err := p.nettoyer(); err != nil {
		return 0, err
	}
	var autre int64
	err := db.QueryRow(`SELECT id FROM produits WHERE code = ? AND id <> ?`, p.Code, p.ID).Scan(&autre)
	if err == nil {
		return 0, ErreurSaisie("Le code " + p.Code + " est déjà celui d'un autre produit.")
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	now := horodatage()
	if p.ID == 0 {
		res, err := db.Exec(`INSERT INTO produits (code, nom, generique, dosage, forme, famille, unite, prix_vente,
			stock_securite, actif, cree_le, modifie_le) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 1, ?, ?)`,
			p.Code, p.Nom, p.Generique, p.Dosage, p.Forme, p.Famille, p.Unite, p.PrixVente, p.StockSecurite, now, now)
		if err != nil {
			return 0, err
		}
		return res.LastInsertId()
	}
	res, err := db.Exec(`UPDATE produits SET code = ?, nom = ?, generique = ?, dosage = ?, forme = ?, famille = ?,
		unite = ?, prix_vente = ?, stock_securite = ?, actif = ?, modifie_le = ? WHERE id = ?`,
		p.Code, p.Nom, p.Generique, p.Dosage, p.Forme, p.Famille, p.Unite, p.PrixVente, p.StockSecurite, p.Actif, now, p.ID)
	if err != nil {
		return 0, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return 0, ErrIntrouvable
	}
	return p.ID, nil
}

// CatalogueDeDepart est une liste de médicaments essentiels courants,
// que le pharmacien peut ajouter d'un clic puis compléter (prix, stock de
// sécurité). Elle s'inspire de la liste modèle des médicaments
// essentiels de l'OMS.
var CatalogueDeDepart = []Produit{
	{Code: "PARA500", Nom: "Paracétamol", Generique: "Paracétamol", Dosage: "500 mg", Forme: "comprimé", Famille: "Antalgiques", Unite: "comprimé"},
	{Code: "PARA-SIR", Nom: "Paracétamol sirop", Generique: "Paracétamol", Dosage: "120 mg/5 ml", Forme: "sirop", Famille: "Antalgiques", Unite: "flacon"},
	{Code: "IBU400", Nom: "Ibuprofène", Generique: "Ibuprofène", Dosage: "400 mg", Forme: "comprimé", Famille: "Anti-inflammatoires", Unite: "comprimé"},
	{Code: "DICLO50", Nom: "Diclofénac", Generique: "Diclofénac", Dosage: "50 mg", Forme: "comprimé", Famille: "Anti-inflammatoires", Unite: "comprimé"},
	{Code: "AL20120", Nom: "Artéméther-luméfantrine", Generique: "Artéméther + luméfantrine", Dosage: "20/120 mg", Forme: "comprimé", Famille: "Antipaludiques", Unite: "comprimé"},
	{Code: "ASAQ", Nom: "Artésunate-amodiaquine", Generique: "Artésunate + amodiaquine", Dosage: "100/270 mg", Forme: "comprimé", Famille: "Antipaludiques", Unite: "comprimé"},
	{Code: "ARTE-INJ", Nom: "Artésunate injectable", Generique: "Artésunate", Dosage: "60 mg", Forme: "injectable", Famille: "Antipaludiques", Unite: "flacon"},
	{Code: "QUIN300", Nom: "Quinine", Generique: "Quinine", Dosage: "300 mg", Forme: "comprimé", Famille: "Antipaludiques", Unite: "comprimé"},
	{Code: "AMOX500", Nom: "Amoxicilline", Generique: "Amoxicilline", Dosage: "500 mg", Forme: "gélule", Famille: "Antibiotiques", Unite: "gélule"},
	{Code: "AMOX-SIR", Nom: "Amoxicilline suspension", Generique: "Amoxicilline", Dosage: "250 mg/5 ml", Forme: "suspension buvable", Famille: "Antibiotiques", Unite: "flacon"},
	{Code: "AMCLAV", Nom: "Amoxicilline-acide clavulanique", Generique: "Amoxicilline + acide clavulanique", Dosage: "500/125 mg", Forme: "comprimé", Famille: "Antibiotiques", Unite: "comprimé"},
	{Code: "COTRI480", Nom: "Cotrimoxazole", Generique: "Sulfaméthoxazole + triméthoprime", Dosage: "400/80 mg", Forme: "comprimé", Famille: "Antibiotiques", Unite: "comprimé"},
	{Code: "CIPRO500", Nom: "Ciprofloxacine", Generique: "Ciprofloxacine", Dosage: "500 mg", Forme: "comprimé", Famille: "Antibiotiques", Unite: "comprimé"},
	{Code: "DOXY100", Nom: "Doxycycline", Generique: "Doxycycline", Dosage: "100 mg", Forme: "gélule", Famille: "Antibiotiques", Unite: "gélule"},
	{Code: "CEFTRI1G", Nom: "Ceftriaxone", Generique: "Ceftriaxone", Dosage: "1 g", Forme: "injectable", Famille: "Antibiotiques", Unite: "flacon"},
	{Code: "METRO250", Nom: "Métronidazole", Generique: "Métronidazole", Dosage: "250 mg", Forme: "comprimé", Famille: "Antiparasitaires", Unite: "comprimé"},
	{Code: "ALBEN400", Nom: "Albendazole", Generique: "Albendazole", Dosage: "400 mg", Forme: "comprimé", Famille: "Antiparasitaires", Unite: "comprimé"},
	{Code: "SRO", Nom: "Sels de réhydratation orale", Generique: "SRO", Dosage: "20,5 g", Forme: "sachet", Famille: "Réhydratation", Unite: "sachet"},
	{Code: "ZINC20", Nom: "Zinc", Generique: "Sulfate de zinc", Dosage: "20 mg", Forme: "comprimé dispersible", Famille: "Réhydratation", Unite: "comprimé"},
	{Code: "RL500", Nom: "Ringer lactate", Generique: "Ringer lactate", Dosage: "500 ml", Forme: "perfusion", Famille: "Solutés", Unite: "poche"},
	{Code: "GLU5-500", Nom: "Glucosé 5 %", Generique: "Glucose", Dosage: "500 ml", Forme: "perfusion", Famille: "Solutés", Unite: "poche"},
	{Code: "NACL500", Nom: "Sérum physiologique", Generique: "Chlorure de sodium 0,9 %", Dosage: "500 ml", Forme: "perfusion", Famille: "Solutés", Unite: "poche"},
	{Code: "FERFOL", Nom: "Fer + acide folique", Generique: "Sulfate ferreux + acide folique", Dosage: "200/0,4 mg", Forme: "comprimé", Famille: "Vitamines et minéraux", Unite: "comprimé"},
	{Code: "AMLO5", Nom: "Amlodipine", Generique: "Amlodipine", Dosage: "5 mg", Forme: "comprimé", Famille: "Cardiologie", Unite: "comprimé"},
	{Code: "HCTZ25", Nom: "Hydrochlorothiazide", Generique: "Hydrochlorothiazide", Dosage: "25 mg", Forme: "comprimé", Famille: "Cardiologie", Unite: "comprimé"},
	{Code: "METF500", Nom: "Metformine", Generique: "Metformine", Dosage: "500 mg", Forme: "comprimé", Famille: "Diabète", Unite: "comprimé"},
	{Code: "OMEP20", Nom: "Oméprazole", Generique: "Oméprazole", Dosage: "20 mg", Forme: "gélule", Famille: "Digestif", Unite: "gélule"},
	{Code: "SALBU", Nom: "Salbutamol aérosol", Generique: "Salbutamol", Dosage: "100 µg/dose", Forme: "aérosol", Famille: "Respiratoire", Unite: "flacon"},
	{Code: "DEXA4", Nom: "Dexaméthasone injectable", Generique: "Dexaméthasone", Dosage: "4 mg/ml", Forme: "injectable", Famille: "Corticoïdes", Unite: "ampoule"},
	{Code: "OXYTO10", Nom: "Ocytocine", Generique: "Ocytocine", Dosage: "10 UI", Forme: "injectable", Famille: "Obstétrique", Unite: "ampoule"},
}

// AjouterCatalogueDeDepart ajoute les produits de CatalogueDeDepart dont
// le code n'existe pas encore, et renvoie le nombre ajouté.
func AjouterCatalogueDeDepart(db *sql.DB) (int, error) {
	n := 0
	for _, p := range CatalogueDeDepart {
		var existe int
		if err := db.QueryRow(`SELECT count(*) FROM produits WHERE code = ?`, p.Code).Scan(&existe); err != nil {
			return n, err
		}
		if existe > 0 {
			continue
		}
		if _, err := EnregistrerProduit(db, p); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}
