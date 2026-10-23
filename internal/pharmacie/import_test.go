package pharmacie_test

import (
	"strings"
	"testing"

	"github.com/christiankass/kassmedical-plus/internal/pharmacie"
)

func TestImporterStock(t *testing.T) {
	db, _, _ := preparer(t)
	if _, err := pharmacie.EnregistrerProduit(db, pharmacie.Produit{Code: "AMOX500", Nom: "Amoxicilline", Dosage: "500 mg", PrixVente: 150}); err != nil {
		t.Fatal(err)
	}
	// Un CSV d'Excel français : point-virgule, prix avec espaces et monnaie.
	csv := strings.Join([]string{
		"Désignation;Dosage;Forme;Qté;N° lot;Péremption;PV;PA;Seuil",
		"Paracétamol;500 mg;comprimé;1 000;L1;31/12/2030;100 FC;60;200",
		"Paracétamol;500 mg;comprimé;500;L2;06/2031;100;60;200", // 2e lot du même produit
		"Amoxicilline;500 mg;gélule;300;A1;15/09/2030;999;90;",  // déjà au catalogue
		"Ceftriaxone;1 g;injectable;0;;;2 500;;20",              // produit sans stock
		"Quinine;300 mg;comprimé;100;Q1;01/01/2020;80;;",        // périmé
		"Ibuprofène;400 mg;comprimé;50;;;90;;",                  // péremption manquante
		"Fer;;comprimé;abc;;31/12/2030;;;",                      // quantité illisible
	}, "\r\n")
	r, err := pharmacie.ImporterStock(db, []byte(csv), "stock.csv", "directeur", true)
	if err != nil {
		t.Fatal(err)
	}
	if r.Lignes != 7 || r.Importes != 5 || r.Erreurs != 2 || r.Avertissements != 2 {
		t.Fatalf("essai : %+v", r)
	}
	if p, _ := pharmacie.Produits(db, "", true); len(p) != 1 {
		t.Fatalf("l'essai a créé des produits : %d", len(p))
	}
	r, err = pharmacie.ImporterStock(db, []byte(csv), "stock.csv", "directeur", false)
	if err != nil || !strings.Contains(r.Details, "3 produits ajoutés au catalogue, 3 lots mis en stock") {
		t.Fatalf("import : %+v %v", r, err)
	}
	stock := map[string]pharmacie.Produit{}
	l, _ := pharmacie.Produits(db, "", true)
	for _, p := range l {
		stock[p.Nom] = p
	}
	if p := stock["Paracétamol"]; p.Code != "PARACE500" || p.Stock != 1500 || p.PrixVente != 100 || p.StockSecurite != 200 || p.ProchainePeremption != "2030-12-31" {
		t.Fatalf("paracétamol : %+v", p)
	}
	if p := stock["Amoxicilline"]; p.Stock != 300 || p.PrixVente != 150 {
		t.Fatalf("amoxicilline (fiche inchangée, stock ajouté) : %+v", p)
	}
	if p := stock["Ceftriaxone"]; p.Stock != 0 || p.PrixVente != 2500 {
		t.Fatalf("ceftriaxone : %+v", p)
	}
	if p := stock["Quinine"]; p.Stock != 0 {
		t.Fatalf("quinine périmée mise en stock : %+v", p)
	}
	lots, _ := pharmacie.Lots(db, stock["Paracétamol"].ID)
	if len(lots) != 2 || lots[1].Peremption != "2031-06-30" {
		t.Fatalf("lots : %+v", lots)
	}
	if liv, _ := pharmacie.Livraisons(db); len(liv) != 1 || liv[0].Fournisseur != pharmacie.FournisseurImport || liv[0].Quantite != 1800 {
		t.Fatalf("livraison : %+v", liv)
	}
	// Réimporter ne recrée pas les produits (même nom et même dosage).
	r, _ = pharmacie.ImporterStock(db, []byte(csv), "stock.csv", "directeur", true)
	if !strings.HasPrefix(r.Details, "0 produits ajoutés") {
		t.Fatalf("réimport : %+v", r)
	}
}
