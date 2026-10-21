package pharmacie_test

import (
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/christiankass/kassmedical-plus/internal/auth"
	"github.com/christiankass/kassmedical-plus/internal/clinique"
	"github.com/christiankass/kassmedical-plus/internal/consultations"
	"github.com/christiankass/kassmedical-plus/internal/parametres"
	"github.com/christiankass/kassmedical-plus/internal/patients"
	"github.com/christiankass/kassmedical-plus/internal/pharmacie"
	"github.com/christiankass/kassmedical-plus/internal/roles"
)

func preparer(t *testing.T) (*sql.DB, int64, int64) {
	t.Helper()
	reg, err := clinique.NouveauRegistre(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(reg.Fermer)
	c, err := reg.Creer("test", "Clinique Test")
	if err != nil {
		t.Fatal(err)
	}
	medecin, err := auth.CreerUtilisateur(c.DB, "dr.tshibanda", "Dr Tshibanda", roles.Medecin, "essai2026")
	if err != nil {
		t.Fatal(err)
	}
	p, err := patients.Creer(c.DB, patients.Identite{Nom: "Mbuyi", Prenom: "Joséphine", Sexe: "F", DateNaissance: "1988-04-12"}, "accueil", false)
	if err != nil {
		t.Fatal(err)
	}
	return c.DB, medecin, p.ID
}

func saisie(t *testing.T, err error) {
	t.Helper()
	var e parametres.ErreurSaisie
	if !errors.As(err, &e) {
		t.Fatalf("erreur de saisie attendue, obtenu %v", err)
	}
}

func jour(n int) string { return time.Now().AddDate(0, 0, n).Format(time.DateOnly) }

func produit(t *testing.T, db *sql.DB, code string) pharmacie.Produit {
	t.Helper()
	l, err := pharmacie.Produits(db, code, false)
	if err != nil || len(l) == 0 {
		t.Fatalf("produit %s : %v %v", code, l, err)
	}
	return l[0]
}

func TestStockEtAlertes(t *testing.T) {
	db, _, _ := preparer(t)
	n, err := pharmacie.AjouterCatalogueDeDepart(db)
	if err != nil || n != len(pharmacie.CatalogueDeDepart) {
		t.Fatalf("catalogue de départ : %d %v", n, err)
	}
	if n, _ := pharmacie.AjouterCatalogueDeDepart(db); n != 0 {
		t.Fatalf("pas de doublon au second ajout : %d", n)
	}
	// La recherche ignore les accents et combine les mots.
	if l, _ := pharmacie.Produits(db, "artem 20", false); len(l) != 1 || l[0].Code != "AL20120" {
		t.Fatalf("recherche sans accents : %+v", l)
	}
	para := produit(t, db, "PARA500")
	para.PrixVente, para.StockSecurite = 50, 100
	if _, err := pharmacie.EnregistrerProduit(db, para); err != nil {
		t.Fatal(err)
	}
	_, err = pharmacie.EnregistrerProduit(db, pharmacie.Produit{Code: "para500", Nom: "Autre"})
	saisie(t, err)

	// Deux lots : le second périme plus tôt, il doit partir en premier.
	_, err = pharmacie.EnregistrerLivraison(db, pharmacie.NouvelleLivraison{Fournisseur: "Shalina", Lignes: []pharmacie.LigneLivraison{
		{ProduitID: para.ID, Numero: "A1", Peremption: jour(400), Quantite: 100, PrixAchat: 20},
		{ProduitID: para.ID, Numero: "B2", Peremption: jour(30), Quantite: 30, PrixAchat: 20},
	}}, "pharma")
	if err != nil {
		t.Fatal(err)
	}
	_, err = pharmacie.EnregistrerLivraison(db, pharmacie.NouvelleLivraison{Fournisseur: "X", Lignes: []pharmacie.LigneLivraison{
		{ProduitID: para.ID, Peremption: jour(-1), Quantite: 5}}}, "pharma")
	saisie(t, err)
	if p, _ := pharmacie.LireProduit(db, para.ID); p.Stock != 130 || p.ProchainePeremption != jour(30) {
		t.Fatalf("stock après livraison : %+v", p)
	}

	// Alertes : B2 périme dans 30 jours ; le stock est au-dessus du seuil.
	alertes, err := pharmacie.Alertes(db)
	if err != nil {
		t.Fatal(err)
	}
	if len(alertes) != 1 || alertes[0].Type != "peremption_proche" || alertes[0].LotNumero != "B2" {
		t.Fatalf("alertes : %+v", alertes)
	}

	// Vente : 40 comprimés, pris d'abord dans B2 (30) puis A1 (10).
	v, err := pharmacie.Vendre(db, pharmacie.NouvelleVente{Client: "Passant", Lignes: []pharmacie.LigneVente{{ProduitID: para.ID, Quantite: 40}}}, "pharma")
	if err != nil {
		t.Fatal(err)
	}
	if v.Total != 2000 || v.Statut != "a_encaisser" {
		t.Fatalf("vente : %+v", v)
	}
	lots, _ := pharmacie.Lots(db, para.ID)
	if len(lots) != 1 || lots[0].Numero != "A1" || lots[0].Quantite != 90 {
		t.Fatalf("lots après vente : %+v", lots)
	}
	_, err = pharmacie.Vendre(db, pharmacie.NouvelleVente{Lignes: []pharmacie.LigneVente{{ProduitID: para.ID, Quantite: 91}}}, "pharma")
	saisie(t, err)

	// Stock sous le seuil de sécurité (90 < 100).
	alertes, _ = pharmacie.Alertes(db)
	if len(alertes) != 1 || alertes[0].Type != "stock_bas" || alertes[0].Stock != 90 {
		t.Fatalf("stock bas : %+v", alertes)
	}

	// Ajustement d'inventaire : motif obligatoire.
	_, err = pharmacie.AjusterLot(db, lots[0].ID, 85, "", "pharma")
	saisie(t, err)
	l, err := pharmacie.AjusterLot(db, lots[0].ID, 85, "5 comprimés abîmés", "pharma")
	if err != nil || l.Quantite != 85 {
		t.Fatalf("ajustement : %+v %v", l, err)
	}
	m, _ := pharmacie.Mouvements(db, para.ID)
	if len(m) != 5 || m[0].Type != "ajustement" || m[0].Quantite != -5 {
		t.Fatalf("mouvements : %+v", m)
	}
}

func TestOrdonnance(t *testing.T) {
	db, medecin, patient := preparer(t)
	pharmacie.AjouterCatalogueDeDepart(db)
	amox := produit(t, db, "AMOX500")
	amox.PrixVente = 100
	pharmacie.EnregistrerProduit(db, amox)
	para := produit(t, db, "PARA500")
	if _, err := pharmacie.EnregistrerLivraison(db, pharmacie.NouvelleLivraison{Fournisseur: "Shalina", Lignes: []pharmacie.LigneLivraison{
		{ProduitID: amox.ID, Peremption: jour(300), Quantite: 10},
	}}, "pharma"); err != nil {
		t.Fatal(err)
	}

	c, _, err := consultations.Commencer(db, patient, nil, medecin)
	if err != nil {
		t.Fatal(err)
	}
	// Posologie et quantité obligatoires pour un produit du catalogue.
	_, err = pharmacie.DefinirOrdonnance(db, c.ID, medecin, []pharmacie.LigneOrdonnance{{ProduitID: &amox.ID, Quantite: 21}})
	saisie(t, err)
	_, err = pharmacie.DefinirOrdonnance(db, c.ID, medecin, []pharmacie.LigneOrdonnance{{ProduitID: &amox.ID, Posologie: "1 gélule 3 fois par jour"}})
	saisie(t, err)
	_, err = pharmacie.DefinirOrdonnance(db, c.ID, medecin+1, nil)
	if !errors.Is(err, pharmacie.ErrPasAuteur) {
		t.Fatalf("autre médecin : %v", err)
	}
	o, err := pharmacie.DefinirOrdonnance(db, c.ID, medecin, []pharmacie.LigneOrdonnance{
		{ProduitID: &amox.ID, Posologie: "1 gélule 3 fois par jour", Duree: "7 jours", Quantite: 21},
		{ProduitID: &para.ID, Posologie: "1 comprimé si fièvre", Quantite: 10},
		{Libelle: "Vitamine C 500 mg", Posologie: "1 par jour"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if o.Statut != "redaction" || len(o.Lignes) != 3 || o.Lignes[0].Libelle != "Amoxicilline 500 mg gélule" {
		t.Fatalf("ordonnance : %+v", o)
	}

	// À la clôture, elle part à la pharmacie.
	if err := consultations.DefinirDiagnostics(db, c.ID, medecin, []consultations.Diagnostic{{Code: "J18"}}); err != nil {
		t.Fatal(err)
	}
	if err := consultations.Cloturer(db, c.ID, medecin, false); err != nil {
		t.Fatal(err)
	}
	_, err = pharmacie.DefinirOrdonnance(db, c.ID, medecin, nil)
	saisie(t, err)
	liste, err := pharmacie.ADelivrer(db, "")
	if err != nil || len(liste) != 1 || liste[0].Statut != "a_delivrer" {
		t.Fatalf("à délivrer : %+v %v", liste, err)
	}

	// Il n'y a que 10 gélules : en demander 21 échoue, tout est annulé.
	_, err = pharmacie.Delivrer(db, o.ID, []pharmacie.Delivrance{{LigneID: o.Lignes[0].ID, Quantite: 21}}, "pharma")
	saisie(t, err)
	_, err = pharmacie.Delivrer(db, o.ID, []pharmacie.Delivrance{{LigneID: o.Lignes[0].ID, Quantite: 22}}, "pharma")
	saisie(t, err)
	o, err = pharmacie.Delivrer(db, o.ID, []pharmacie.Delivrance{{LigneID: o.Lignes[0].ID, Quantite: 10}}, "pharma")
	if err != nil {
		t.Fatal(err)
	}
	if o.Statut != "partielle" || o.Total != 1000 || o.Lignes[0].QuantiteDelivree != 10 || o.Lignes[0].Stock != 0 {
		t.Fatalf("délivrance partielle : %+v", o)
	}
	_, err = pharmacie.Delivrer(db, o.ID, nil, "pharma")
	saisie(t, err)
	alertes, _ := pharmacie.Alertes(db)
	_ = alertes

	// Une ordonnance sans produit du catalogue ne va pas à la pharmacie.
	c2, _, _ := consultations.Commencer(db, patient, nil, medecin)
	pharmacie.DefinirOrdonnance(db, c2.ID, medecin, []pharmacie.LigneOrdonnance{{Libelle: "Repos", Posologie: "3 jours"}})
	consultations.DefinirDiagnostics(db, c2.ID, medecin, []consultations.Diagnostic{{Code: "J18"}})
	if err := consultations.Cloturer(db, c2.ID, medecin, false); err != nil {
		t.Fatal(err)
	}
	if o2, _ := pharmacie.OrdonnanceDeConsultation(db, c2.ID); o2.Statut != "hors_pharmacie" {
		t.Fatalf("hors pharmacie : %+v", o2)
	}
	// Une liste vide efface l'ordonnance.
	c3, _, _ := consultations.Commencer(db, patient, nil, medecin)
	pharmacie.DefinirOrdonnance(db, c3.ID, medecin, []pharmacie.LigneOrdonnance{{Libelle: "Repos", Posologie: "3 jours"}})
	pharmacie.DefinirOrdonnance(db, c3.ID, medecin, nil)
	if o3, err := pharmacie.OrdonnanceDeConsultation(db, c3.ID); o3 != nil || err != nil {
		t.Fatalf("ordonnance effacée : %+v %v", o3, err)
	}
}
