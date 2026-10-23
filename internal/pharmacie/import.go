package pharmacie

import (
	"database/sql"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/christiankass/kassmedical-plus/internal/parametres"
	"github.com/christiankass/kassmedical-plus/internal/tableur"
)

// ChampsImport sont les colonnes reconnues dans un fichier de stock.
var ChampsImport = []tableur.Champ{
	{Cle: "code", Titre: "Code", Autres: []string{"Référence", "Réf", "Code produit", "Code article"}, Exemple: "PARA500"},
	{Cle: "nom", Titre: "Produit", Autres: []string{"Désignation", "Nom", "Nom commercial", "Médicament", "Libellé", "Article", "Nom du produit"}, Obligatoire: true, Exemple: "Paracétamol"},
	{Cle: "generique", Titre: "Générique", Autres: []string{"DCI", "Molécule", "Nom générique", "Principe actif"}, Exemple: "Paracétamol"},
	{Cle: "dosage", Titre: "Dosage", Autres: []string{"Dose", "Concentration"}, Exemple: "500 mg"},
	{Cle: "forme", Titre: "Forme", Autres: []string{"Forme galénique", "Présentation"}, Exemple: "comprimé"},
	{Cle: "famille", Titre: "Famille", Autres: []string{"Catégorie", "Classe", "Classe thérapeutique", "Rayon"}, Exemple: "Antalgiques"},
	{Cle: "unite", Titre: "Unité", Autres: []string{"Unité de vente", "Unité de mesure"}, Exemple: "comprimé"},
	{Cle: "prixvente", Titre: "Prix de vente", Autres: []string{"Prix", "PV", "Prix unitaire", "Prix de vente unitaire", "PU"}, Exemple: "100"},
	{Cle: "stocksecu", Titre: "Stock de sécurité", Autres: []string{"Stock minimum", "Stock min", "Seuil", "Seuil d'alerte", "Minimum"}, Exemple: "200"},
	{Cle: "quantite", Titre: "Quantité", Autres: []string{"Qté", "Qte", "Stock", "Quantité en stock", "Stock actuel", "Quantité disponible"}, Exemple: "1000"},
	{Cle: "lot", Titre: "Numéro de lot", Autres: []string{"Lot", "N° lot", "N° de lot", "Batch"}, Exemple: "L2401"},
	{Cle: "peremption", Titre: "Date de péremption", Autres: []string{"Péremption", "Date d'expiration", "Expiration", "Date expiration", "Exp", "DLU", "DLC", "Périme le"}, Exemple: "31/12/2027"},
	{Cle: "prixachat", Titre: "Prix d'achat", Autres: []string{"PA", "Prix d'achat unitaire", "Coût", "Coût unitaire", "PAU"}, Exemple: "60"},
}

// ExemplesImport remplissent le fichier modèle.
var ExemplesImport = [][]string{
	{"PARA500", "Paracétamol", "Paracétamol", "500 mg", "comprimé", "Antalgiques", "comprimé", "100", "200", "1000", "L2401", "31/12/2027", "60"},
	{"PARA500", "Paracétamol", "Paracétamol", "500 mg", "comprimé", "Antalgiques", "comprimé", "100", "200", "500", "L2409", "06/2028", "60"},
	{"", "Amoxicilline", "Amoxicilline", "500 mg", "gélule", "Antibiotiques", "gélule", "150", "100", "300", "A118", "15/09/2027", "90"},
	{"", "Ceftriaxone", "Ceftriaxone", "1 g", "injectable", "Antibiotiques", "flacon", "2500", "20", "0", "", "", ""},
}

// FournisseurImport est le fournisseur de la livraison qui fait entrer
// le stock importé.
const FournisseurImport = "Stock initial (import)"

var (
	moisAnnee = regexp.MustCompile(`^(\d{1,2})[-/.](\d{4}|\d{2})$`)
	pasCode   = regexp.MustCompile(`[^A-Z0-9]+`)
)

// datePeremption accepte aussi « 06/2028 » (fin juin 2028), courant sur
// les boîtes de médicaments.
func datePeremption(v string) (string, bool) {
	if p := moisAnnee.FindStringSubmatch(strings.TrimSpace(v)); p != nil {
		m, _ := strconv.Atoi(p[1])
		a, _ := strconv.Atoi(p[2])
		if a < 100 {
			a += 2000
		}
		if m < 1 || m > 12 {
			return "", false
		}
		return time.Date(a, time.Month(m)+1, 0, 0, 0, 0, 0, time.UTC).Format(time.DateOnly), true
	}
	return tableur.Date(v)
}

// entier lit une quantité ou un prix : « 1 200 », « 2 500 FC », « 1200,00 ».
func entier(v string) (int64, bool) {
	if strings.TrimSpace(v) != "" && !strings.ContainsAny(v, "0123456789") {
		return 0, false
	}
	v = strings.Map(func(r rune) rune {
		switch {
		case r >= '0' && r <= '9', r == ',', r == '.', r == '-':
			return r
		}
		return -1
	}, v)
	if v == "" {
		return 0, true
	}
	if strings.Count(v, ",") == 1 && !strings.Contains(v, ".") {
		v = strings.Replace(v, ",", ".", 1)
	} else {
		v = strings.ReplaceAll(v, ",", "")
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil || math.Abs(f) > 1e12 {
		return 0, false
	}
	return int64(math.Round(f)), true
}

// codeDe fabrique un code à partir du nom et du dosage : « Amoxicilline
// 500 mg » → AMOXIC500.
func codeDe(nom, dosage string) string {
	n := pasCode.ReplaceAllString(strings.ToUpper(parametres.Cle(nom)), "")
	if len(n) > 6 {
		n = n[:6]
	}
	d := pasCode.ReplaceAllString(strings.ToUpper(parametres.Cle(dosage)), "")
	if !strings.ContainsAny(d, "0123456789") {
		d = "" // « taille M » n'apporte rien au code
	}
	d = strings.TrimSuffix(strings.TrimSuffix(d, "MG"), "ML")
	if len(d) > 8 {
		d = d[:8]
	}
	if n == "" {
		n = "PROD"
	}
	return n + d
}

func cleProduit(nom, dosage string) string { return parametres.Cle(nom + " " + dosage) }

// ImporterStock lit un fichier de stock (Excel ou CSV) : il crée au
// catalogue les produits qui n'y sont pas, et fait entrer les quantités
// lot par lot dans une livraison « Stock initial (import) ». Un produit
// déjà au catalogue (même code, ou même nom et même dosage) n'est pas
// modifié : seuls ses lots sont ajoutés. En essai, rien n'est enregistré.
func ImporterStock(db *sql.DB, contenu []byte, fichier, par string, essai bool) (*tableur.Rapport, error) {
	cases, err := tableur.Lire(contenu)
	if err != nil {
		return nil, ErreurSaisie(err.Error())
	}
	t, err := tableur.Organiser(cases, ChampsImport)
	if err != nil {
		return nil, ErreurSaisie(err.Error())
	}
	lignes := t.Lignes()
	if len(lignes) == 0 {
		return nil, ErreurSaisie("Le fichier ne contient aucun produit sous la ligne des titres.")
	}
	rapport := t.Commencer(essai)
	rapport.Lignes = len(lignes)
	rapport.ApercuTitres = []string{"Ligne", "Code", "Produit", "Lot", "Péremption", "Quantité", "Prix de vente"}

	// Le catalogue actuel, par code et par nom + dosage.
	parCode := map[string]int64{}
	parNom := map[string]int64{}
	rows, err := db.Query(`SELECT id, code, nom, dosage FROM produits`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var (
			id                int64
			code, nom, dosage string
		)
		if err := rows.Scan(&id, &code, &nom, &dosage); err != nil {
			rows.Close()
			return nil, err
		}
		parCode[strings.ToUpper(code)] = id
		parNom[cleProduit(nom, dosage)] = id
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	type nouveauProduit struct {
		Produit
		ligne int
	}
	type lot struct {
		cle        string // code du produit, nouveau ou existant
		numero     string
		peremption string
		quantite   int64
		prixAchat  int64
	}
	nouveaux := map[string]*nouveauProduit{} // par code
	var ordre []string
	nomsNouveaux := map[string]string{} // nom + dosage → code
	codesPris := map[string]bool{}
	for c := range parCode {
		codesPris[c] = true
	}
	existantsTouches := map[int64]bool{}
	var lots []lot
	aujourdhui := aujourdhui()

	for _, l := range lignes {
		p := Produit{Code: strings.ReplaceAll(l.Valeur("code"), " ", ""), Nom: l.Valeur("nom"), Generique: l.Valeur("generique"), Dosage: l.Valeur("dosage"),
			Forme: l.Valeur("forme"), Famille: l.Valeur("famille"), Unite: l.Valeur("unite")}
		qui := strings.TrimSpace(p.Nom + " " + p.Dosage)
		if p.Nom == "" {
			rapport.Remarquer(l.Numero, "erreur", "", "Le nom du produit est vide.")
			continue
		}
		var ok bool
		champsNombres := []struct {
			cle, titre string
			v          *int64
		}{{"prixvente", "Prix de vente", &p.PrixVente}, {"stocksecu", "Stock de sécurité", &p.StockSecurite}}
		erreur := false
		for _, c := range champsNombres {
			if *c.v, ok = entier(l.Valeur(c.cle)); !ok || *c.v < 0 {
				rapport.Remarquer(l.Numero, "erreur", qui, fmt.Sprintf("%s « %s » non valide.", c.titre, l.Valeur(c.cle)))
				erreur = true
				break
			}
		}
		quantite, ok := entier(l.Valeur("quantite"))
		if !erreur && (!ok || quantite < 0) {
			rapport.Remarquer(l.Numero, "erreur", qui, fmt.Sprintf("Quantité « %s » non valide.", l.Valeur("quantite")))
			erreur = true
		}
		prixAchat, ok := entier(l.Valeur("prixachat"))
		if !erreur && (!ok || prixAchat < 0) {
			rapport.Remarquer(l.Numero, "erreur", qui, fmt.Sprintf("Prix d'achat « %s » non valide.", l.Valeur("prixachat")))
			erreur = true
		}
		var peremption string
		if !erreur && quantite > 0 {
			v := l.Valeur("peremption")
			peremption, ok = datePeremption(v)
			switch {
			case v == "":
				rapport.Remarquer(l.Numero, "erreur", qui, "La date de péremption est vide : elle est obligatoire pour mettre une quantité en stock.")
				erreur = true
			case !ok:
				rapport.Remarquer(l.Numero, "erreur", qui, fmt.Sprintf("Date de péremption « %s » non reconnue (écrivez 31/12/2027 ou 12/2027).", v))
				erreur = true
			}
		}
		if erreur {
			continue
		}

		// Le produit : existant, déjà vu plus haut dans le fichier, ou nouveau.
		code := strings.ToUpper(p.Code)
		existant, connu := parCode[code]
		if code == "" || !connu {
			if id, ok := parNom[cleProduit(p.Nom, p.Dosage)]; ok && code == "" {
				existant, connu = id, true
			}
		}
		if connu {
			if !existantsTouches[existant] {
				existantsTouches[existant] = true
				rapport.Remarquer(l.Numero, "avertissement", qui, "Déjà au catalogue : la fiche du produit n'est pas modifiée, seul le stock est ajouté.")
			}
			var c string
			db.QueryRow(`SELECT code FROM produits WHERE id = ?`, existant).Scan(&c)
			code = strings.ToUpper(c)
		} else {
			if code == "" {
				code = nomsNouveaux[cleProduit(p.Nom, p.Dosage)]
			}
			if _, deja := nouveaux[code]; !deja || code == "" {
				if code == "" {
					base := codeDe(p.Nom, p.Dosage)
					code = base
					for k := 2; codesPris[code]; k++ {
						code = fmt.Sprintf("%s-%d", base, k)
					}
				}
				p.Code = code
				if err := p.nettoyer(); err != nil {
					rapport.Remarquer(l.Numero, "erreur", qui, err.Error())
					continue
				}
				codesPris[code] = true
				nouveaux[code] = &nouveauProduit{p, l.Numero}
				ordre = append(ordre, code)
				nomsNouveaux[cleProduit(p.Nom, p.Dosage)] = code
			}
		}

		if quantite > 0 && peremption < aujourdhui {
			rapport.Remarquer(l.Numero, "avertissement", qui, fmt.Sprintf("Lot périmé depuis le %s : la quantité n'est pas mise en stock.", affichage(peremption)))
			quantite = 0
		}
		if quantite > 0 {
			lots = append(lots, lot{code, l.Valeur("lot"), peremption, quantite, prixAchat})
		}
		rapport.Importes++
		pv := p.PrixVente
		if connu {
			pv = -1
		}
		montrerPrix := ""
		if pv >= 0 {
			montrerPrix = strconv.FormatInt(pv, 10)
		}
		montrerQte, montrerPer := "", ""
		if quantite > 0 {
			montrerQte, montrerPer = strconv.FormatInt(quantite, 10), peremption
		}
		rapport.Montrer(strconv.Itoa(l.Numero), code, qui, l.Valeur("lot"), montrerPer, montrerQte, montrerPrix)
	}
	if len(lots) > 0 {
		rapport.Details = fmt.Sprintf("%d produits ajoutés au catalogue, %d lots mis en stock.", len(nouveaux), len(lots))
	} else {
		rapport.Details = fmt.Sprintf("%d produits ajoutés au catalogue, aucun lot mis en stock.", len(nouveaux))
	}
	if essai || rapport.Importes == 0 {
		return rapport, nil
	}

	tx, err := db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	now := horodatage()
	ids := map[string]int64{}
	for _, code := range ordre {
		p := nouveaux[code]
		res, err := tx.Exec(`INSERT INTO produits (code, nom, generique, dosage, forme, famille, unite, prix_vente,
			stock_securite, actif, cree_le, modifie_le) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 1, ?, ?)`,
			p.Code, p.Nom, p.Generique, p.Dosage, p.Forme, p.Famille, p.Unite, p.PrixVente, p.StockSecurite, now, now)
		if err != nil {
			return nil, err
		}
		ids[code], _ = res.LastInsertId()
	}
	if len(lots) > 0 {
		ref := strings.TrimSpace(fichier)
		if len([]rune(ref)) > 80 {
			ref = string([]rune(ref)[:80])
		}
		res, err := tx.Exec(`INSERT INTO livraisons (fournisseur, reference, note, recue_le, recue_par) VALUES (?, ?, ?, ?, ?)`,
			FournisseurImport, ref, "Stock repris à l'installation de kassMedical+.", now, par)
		if err != nil {
			return nil, err
		}
		livraisonID, _ := res.LastInsertId()
		for _, l := range lots {
			id, ok := ids[l.cle]
			if !ok {
				id = parCode[l.cle]
			}
			res, err := tx.Exec(`INSERT INTO lots (produit_id, livraison_id, numero, peremption, quantite_recue, quantite, prix_achat)
				VALUES (?, ?, ?, ?, ?, ?, ?)`, id, livraisonID, l.numero, l.peremption, l.quantite, l.quantite, l.prixAchat)
			if err != nil {
				return nil, err
			}
			lotID, _ := res.LastInsertId()
			if _, err := tx.Exec(`INSERT INTO mouvements_stock (produit_id, lot_id, quantite, type, motif, le, par)
				VALUES (?, ?, ?, 'livraison', 'import du stock initial', ?, ?)`, id, lotID, l.quantite, now, par); err != nil {
				return nil, err
			}
		}
		rapport.Details = fmt.Sprintf("Livraison n° %d « %s » : ", livraisonID, FournisseurImport) + rapport.Details
	}
	return rapport, tx.Commit()
}

// affichage écrit une date AAAA-MM-JJ en JJ/MM/AAAA.
func affichage(d string) string {
	if t, err := time.Parse(time.DateOnly, d); err == nil {
		return t.Format("02/01/2006")
	}
	return d
}
