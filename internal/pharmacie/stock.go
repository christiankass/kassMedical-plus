package pharmacie

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Lot est une quantité d'un produit reçue avec un même numéro et une
// même date de péremption.
type Lot struct {
	ID            int64  `json:"id"`
	ProduitID     int64  `json:"produitId"`
	LivraisonID   *int64 `json:"livraisonId"`
	Numero        string `json:"numero"`
	Peremption    string `json:"peremption"`
	QuantiteRecue int64  `json:"quantiteRecue"`
	Quantite      int64  `json:"quantite"`
	PrixAchat     int64  `json:"prixAchat"`
	Perime        bool   `json:"perime"`
}

// Lots renvoie les lots d'un produit qui ont encore du stock, celui qui
// périme le premier d'abord.
func Lots(db *sql.DB, produitID int64) ([]Lot, error) {
	rows, err := db.Query(`SELECT id, produit_id, livraison_id, numero, peremption, quantite_recue, quantite, prix_achat,
		peremption < ? FROM lots WHERE produit_id = ? AND quantite > 0 ORDER BY peremption, id`, aujourdhui(), produitID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	res := []Lot{}
	for rows.Next() {
		var l Lot
		if err := rows.Scan(&l.ID, &l.ProduitID, &l.LivraisonID, &l.Numero, &l.Peremption, &l.QuantiteRecue,
			&l.Quantite, &l.PrixAchat, &l.Perime); err != nil {
			return nil, err
		}
		res = append(res, l)
	}
	return res, rows.Err()
}

// ---------- Livraisons ----------

// LigneLivraison est un lot reçu dans une livraison.
type LigneLivraison struct {
	ProduitID  int64  `json:"produitId"`
	Numero     string `json:"numero"`
	Peremption string `json:"peremption"` // AAAA-MM-JJ
	Quantite   int64  `json:"quantite"`
	PrixAchat  int64  `json:"prixAchat"`
}

// NouvelleLivraison est une livraison à enregistrer.
type NouvelleLivraison struct {
	Fournisseur string           `json:"fournisseur"`
	Reference   string           `json:"reference"`
	Note        string           `json:"note"`
	Lignes      []LigneLivraison `json:"lignes"`
}

// Livraison est une livraison enregistrée.
type Livraison struct {
	ID          int64  `json:"id"`
	Fournisseur string `json:"fournisseur"`
	Reference   string `json:"reference"`
	Note        string `json:"note"`
	RecueLe     string `json:"recueLe"`
	RecuePar    string `json:"recuePar"`
	Lignes      int    `json:"lignes"`
	Quantite    int64  `json:"quantite"`
	Valeur      int64  `json:"valeur"` // somme des prix d'achat
}

// EnregistrerLivraison ajoute les lots reçus au stock, et renvoie
// l'identifiant de la livraison.
func EnregistrerLivraison(db *sql.DB, l NouvelleLivraison, par string) (int64, error) {
	l.Fournisseur = strings.TrimSpace(l.Fournisseur)
	l.Reference = strings.TrimSpace(l.Reference)
	l.Note = strings.TrimSpace(l.Note)
	if l.Fournisseur == "" {
		return 0, ErreurSaisie("Indiquez le fournisseur.")
	}
	if len(l.Lignes) == 0 {
		return 0, ErreurSaisie("Ajoutez au moins un produit reçu.")
	}
	if len(l.Lignes) > 300 {
		return 0, ErreurSaisie("300 lignes au maximum par livraison.")
	}
	tx, err := db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	now := horodatage()
	res, err := tx.Exec(`INSERT INTO livraisons (fournisseur, reference, note, recue_le, recue_par) VALUES (?, ?, ?, ?, ?)`,
		l.Fournisseur, l.Reference, l.Note, now, par)
	if err != nil {
		return 0, err
	}
	livraisonID, _ := res.LastInsertId()
	for i, ligne := range l.Lignes {
		n := fmt.Sprintf("Ligne %d : ", i+1)
		var nom string
		if err := tx.QueryRow(`SELECT nom FROM produits WHERE id = ?`, ligne.ProduitID).Scan(&nom); errors.Is(err, sql.ErrNoRows) {
			return 0, ErreurSaisie(n + "choisissez un produit du catalogue.")
		} else if err != nil {
			return 0, err
		}
		if ligne.Quantite <= 0 {
			return 0, ErreurSaisie(n + "la quantité reçue de " + nom + " doit être supérieure à zéro.")
		}
		if ligne.PrixAchat < 0 {
			return 0, ErreurSaisie(n + "le prix d'achat ne peut pas être négatif.")
		}
		if _, err := time.Parse(time.DateOnly, ligne.Peremption); err != nil {
			return 0, ErreurSaisie(n + "indiquez la date de péremption de " + nom + ".")
		}
		if ligne.Peremption < aujourdhui() {
			return 0, ErreurSaisie(n + nom + " est déjà périmé : il ne peut pas entrer en stock.")
		}
		res, err := tx.Exec(`INSERT INTO lots (produit_id, livraison_id, numero, peremption, quantite_recue, quantite, prix_achat)
			VALUES (?, ?, ?, ?, ?, ?, ?)`, ligne.ProduitID, livraisonID, strings.TrimSpace(ligne.Numero), ligne.Peremption,
			ligne.Quantite, ligne.Quantite, ligne.PrixAchat)
		if err != nil {
			return 0, err
		}
		lotID, _ := res.LastInsertId()
		if _, err := tx.Exec(`INSERT INTO mouvements_stock (produit_id, lot_id, quantite, type, le, par)
			VALUES (?, ?, ?, 'livraison', ?, ?)`, ligne.ProduitID, lotID, ligne.Quantite, now, par); err != nil {
			return 0, err
		}
	}
	return livraisonID, tx.Commit()
}

// Livraisons renvoie les 100 dernières livraisons.
func Livraisons(db *sql.DB) ([]Livraison, error) {
	rows, err := db.Query(`SELECT l.id, l.fournisseur, l.reference, l.note, l.recue_le, l.recue_par,
		count(t.id), coalesce(sum(t.quantite_recue), 0), coalesce(sum(t.quantite_recue * t.prix_achat), 0)
		FROM livraisons l LEFT JOIN lots t ON t.livraison_id = l.id
		GROUP BY l.id ORDER BY l.id DESC LIMIT 100`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	res := []Livraison{}
	for rows.Next() {
		var l Livraison
		if err := rows.Scan(&l.ID, &l.Fournisseur, &l.Reference, &l.Note, &l.RecueLe, &l.RecuePar, &l.Lignes, &l.Quantite, &l.Valeur); err != nil {
			return nil, err
		}
		res = append(res, l)
	}
	return res, rows.Err()
}

// ---------- Sorties de stock ----------

// sortir retire quantite unités du produit, lot par lot en commençant par
// celui qui périme le premier, sans jamais toucher un lot périmé. Chaque
// lot touché donne un mouvement.
func sortir(tx *sql.Tx, produitID, quantite int64, typ string, ordonnanceID, venteID *int64, par, now string) error {
	var nom, unite string
	var dispo int64
	err := tx.QueryRow(`SELECT nom, unite, coalesce((SELECT sum(quantite) FROM lots WHERE produit_id = p.id AND peremption >= ?), 0)
		FROM produits p WHERE id = ?`, aujourdhui(), produitID).Scan(&nom, &unite, &dispo)
	if errors.Is(err, sql.ErrNoRows) {
		return ErreurSaisie("Produit inconnu.")
	}
	if err != nil {
		return err
	}
	if dispo < quantite {
		return ErreurSaisie(fmt.Sprintf("Stock insuffisant pour %s : il reste %d %s, %d demandé(s).", nom, dispo, unite, quantite))
	}
	rows, err := tx.Query(`SELECT id, quantite FROM lots WHERE produit_id = ? AND quantite > 0 AND peremption >= ?
		ORDER BY peremption, id`, produitID, aujourdhui())
	if err != nil {
		return err
	}
	type prise struct{ lot, n int64 }
	var prises []prise
	reste := quantite
	for rows.Next() && reste > 0 {
		var id, q int64
		if err := rows.Scan(&id, &q); err != nil {
			rows.Close()
			return err
		}
		n := min(q, reste)
		prises = append(prises, prise{id, n})
		reste -= n
	}
	rows.Close()
	for _, p := range prises {
		if _, err := tx.Exec(`UPDATE lots SET quantite = quantite - ? WHERE id = ?`, p.n, p.lot); err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT INTO mouvements_stock (produit_id, lot_id, quantite, type, ordonnance_id, vente_id, le, par)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, produitID, p.lot, -p.n, typ, ordonnanceID, venteID, now, par); err != nil {
			return err
		}
	}
	return nil
}

// AjusterLot corrige la quantité restante d'un lot après un comptage
// (casse, perte, lot périmé détruit). Le motif est obligatoire.
func AjusterLot(db *sql.DB, lotID, nouvelle int64, motif, par string) (*Lot, error) {
	motif = strings.TrimSpace(motif)
	if motif == "" {
		return nil, ErreurSaisie("Indiquez le motif de la correction (casse, périmé détruit, erreur de comptage…).")
	}
	if nouvelle < 0 {
		return nil, ErreurSaisie("La quantité ne peut pas être négative.")
	}
	tx, err := db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var produitID, actuelle int64
	err = tx.QueryRow(`SELECT produit_id, quantite FROM lots WHERE id = ?`, lotID).Scan(&produitID, &actuelle)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrIntrouvable
	}
	if err != nil {
		return nil, err
	}
	if nouvelle == actuelle {
		return nil, ErreurSaisie("La quantité n'a pas changé.")
	}
	if _, err := tx.Exec(`UPDATE lots SET quantite = ? WHERE id = ?`, nouvelle, lotID); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(`INSERT INTO mouvements_stock (produit_id, lot_id, quantite, type, motif, le, par)
		VALUES (?, ?, ?, 'ajustement', ?, ?, ?)`, produitID, lotID, nouvelle-actuelle, motif, horodatage(), par); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	var l Lot
	err = db.QueryRow(`SELECT id, produit_id, livraison_id, numero, peremption, quantite_recue, quantite, prix_achat, peremption < ?
		FROM lots WHERE id = ?`, aujourdhui(), lotID).Scan(&l.ID, &l.ProduitID, &l.LivraisonID, &l.Numero, &l.Peremption,
		&l.QuantiteRecue, &l.Quantite, &l.PrixAchat, &l.Perime)
	return &l, err
}

// Mouvement est une entrée ou une sortie de stock.
type Mouvement struct {
	ID         int64  `json:"id"`
	LotNumero  string `json:"lotNumero"`
	Peremption string `json:"peremption"`
	Quantite   int64  `json:"quantite"`
	Type       string `json:"type"`
	Motif      string `json:"motif"`
	Le         string `json:"le"`
	Par        string `json:"par"`
}

// Mouvements renvoie les 100 derniers mouvements d'un produit.
func Mouvements(db *sql.DB, produitID int64) ([]Mouvement, error) {
	rows, err := db.Query(`SELECT m.id, l.numero, l.peremption, m.quantite, m.type, m.motif, m.le, m.par
		FROM mouvements_stock m JOIN lots l ON l.id = m.lot_id WHERE m.produit_id = ? ORDER BY m.id DESC LIMIT 100`, produitID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	res := []Mouvement{}
	for rows.Next() {
		var m Mouvement
		if err := rows.Scan(&m.ID, &m.LotNumero, &m.Peremption, &m.Quantite, &m.Type, &m.Motif, &m.Le, &m.Par); err != nil {
			return nil, err
		}
		res = append(res, m)
	}
	return res, rows.Err()
}

// ---------- Alertes ----------

// Alerte signale un produit sous son stock de sécurité ou un lot qui
// périme bientôt (ou déjà).
type Alerte struct {
	Type       string `json:"type"` // rupture, stock_bas, perime, peremption_proche
	ProduitID  int64  `json:"produitId"`
	Produit    string `json:"produit"`
	Unite      string `json:"unite"`
	Stock      int64  `json:"stock"`
	Seuil      int64  `json:"seuil"`
	LotID      int64  `json:"lotId,omitempty"`
	LotNumero  string `json:"lotNumero,omitempty"`
	Peremption string `json:"peremption,omitempty"`
	Quantite   int64  `json:"quantite,omitempty"` // quantité du lot concerné
}

// Alertes renvoie les ruptures et stocks bas, puis les lots périmés ou
// qui périment dans moins de JoursAlertePeremption jours.
func Alertes(db *sql.DB) ([]Alerte, error) {
	auj := aujourdhui()
	limite := maintenant().AddDate(0, 0, JoursAlertePeremption).Format(time.DateOnly)
	res := []Alerte{}
	rows, err := db.Query(`SELECT id, nom, dosage, forme, unite, stock_securite, stock FROM (
			SELECT p.*, coalesce((SELECT sum(quantite) FROM lots WHERE produit_id = p.id AND peremption >= ?), 0) AS stock
			FROM produits p WHERE p.actif = 1)
		WHERE stock < stock_securite
		ORDER BY stock > 0, nom COLLATE NOCASE`, auj)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var p Produit
		var a Alerte
		if err := rows.Scan(&a.ProduitID, &p.Nom, &p.Dosage, &p.Forme, &a.Unite, &a.Seuil, &a.Stock); err != nil {
			rows.Close()
			return nil, err
		}
		a.Produit = p.Libelle()
		a.Type = "stock_bas"
		if a.Stock == 0 {
			a.Type = "rupture"
		}
		res = append(res, a)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows, err = db.Query(`SELECT p.id, p.nom, p.dosage, p.forme, p.unite, l.id, l.numero, l.peremption, l.quantite
		FROM lots l JOIN produits p ON p.id = l.produit_id
		WHERE l.quantite > 0 AND l.peremption < ? ORDER BY l.peremption, p.nom`, limite)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var p Produit
		var a Alerte
		if err := rows.Scan(&a.ProduitID, &p.Nom, &p.Dosage, &p.Forme, &a.Unite, &a.LotID, &a.LotNumero, &a.Peremption, &a.Quantite); err != nil {
			return nil, err
		}
		a.Produit = p.Libelle()
		a.Type = "peremption_proche"
		if a.Peremption < auj {
			a.Type = "perime"
		}
		res = append(res, a)
	}
	return res, rows.Err()
}
