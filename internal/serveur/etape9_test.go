package serveur

import (
	"net/http"
	"regexp"
	"testing"
	"time"
)

type factureTest struct {
	ID            int64  `json:"id"`
	Numero        string `json:"numero"`
	Statut        string `json:"statut"`
	Total         int64  `json:"total"`
	Remise        int64  `json:"remise"`
	PartOrganisme int64  `json:"partOrganisme"`
	PartPatient   int64  `json:"partPatient"`
	Paye          int64  `json:"paye"`
	Reste         int64  `json:"reste"`
	Echeance      string `json:"echeance"`
	Lignes        []struct {
		Source  string `json:"source"`
		Libelle string `json:"libelle"`
		Montant int64  `json:"montant"`
	} `json:"lignes"`
}

type elementTest struct {
	Source   string `json:"source"`
	SourceID int64  `json:"sourceId"`
	Total    int64  `json:"total"`
}

func TestCaisseParLeServeur(t *testing.T) {
	srv, _ := preparer(t)
	dir := connecte(t, srv.URL, "directeur")
	acc := connecte(t, srv.URL, "accueil")
	med := connecte(t, srv.URL, "medecin")
	lab := connecte(t, srv.URL, "laborantin")
	pha := connecte(t, srv.URL, "pharmacien")
	cai := connecte(t, srv.URL, "caissier")

	// Paramétrage : un tarif, un organisme à 80 %, un acte.
	var id struct {
		ID int64 `json:"id"`
	}
	envoyerJSON(t, dir, "POST", srv.URL+"/api/parametres/types-consultation", map[string]any{"nom": "Consultation générale", "prix": 20000, "actif": true}, &id)
	typeID := id.ID
	envoyerJSON(t, dir, "POST", srv.URL+"/api/parametres/organismes", map[string]any{"nom": "Mutuelle des enseignants", "type": "mutuelle", "tauxPriseEnCharge": 80, "actif": true}, &id)
	mutuelle := id.ID
	if st := envoyerJSON(t, dir, "POST", srv.URL+"/api/parametres/actes", map[string]any{"code": "pans", "nom": "Pansement simple", "prix": 3000, "actif": true}, &id); st != http.StatusCreated {
		t.Fatalf("acte : %d", st)
	}
	pansement := id.ID
	if st := envoyerJSON(t, dir, "PUT", srv.URL+"/api/parametres/caisse", map[string]any{"remiseMax": 150}, nil); st != http.StatusBadRequest {
		t.Fatalf("remise maximale de 150 %% : %d", st)
	}

	// Deux patients arrivent : Joséphine (privée) et Paul (conventionné).
	josephine := int64(creerJosephine(t, acc, srv.URL))
	var paul struct {
		ID int64 `json:"id"`
	}
	envoyerJSON(t, acc, "POST", srv.URL+"/api/patients", map[string]any{"nom": "Ilunga", "prenom": "Paul", "sexe": "M"}, &paul)
	if st := envoyerJSON(t, acc, "POST", srv.URL+"/api/patients/"+itoa(paul.ID)+"/prise-en-charge",
		map[string]any{"organismeId": mutuelle, "matricule": "ENS-0042"}, nil); st >= 300 {
		t.Fatalf("prise en charge : %d", st)
	}
	var ref struct {
		Medecins []struct {
			ID int64 `json:"id"`
		} `json:"medecins"`
	}
	envoyerJSON(t, acc, "GET", srv.URL+"/api/accueil/references", nil, &ref)
	for _, p := range []int64{josephine, paul.ID} {
		var e map[string]any
		if st := envoyerJSON(t, acc, "POST", srv.URL+"/api/accueil/file", map[string]any{"patientId": p,
			"medecinId": ref.Medecins[0].ID, "typeConsultationId": typeID}, &e); st != http.StatusCreated {
			t.Fatalf("arrivée : %d %v", st, e)
		}
	}

	// Le médecin demande une NFS pour Joséphine ; le laboratoire en fixe le prix.
	var cat struct {
		Examens []struct {
			ID         int64            `json:"id"`
			Code       string           `json:"code"`
			Libelle    string           `json:"libelle"`
			Famille    string           `json:"famille"`
			Parametres []map[string]any `json:"parametres"`
		} `json:"examens"`
	}
	envoyerJSON(t, lab, "GET", srv.URL+"/api/laboratoire/catalogue", nil, &cat)
	for _, e := range cat.Examens {
		if e.Code == "NFS" {
			envoyerJSON(t, lab, "PUT", srv.URL+"/api/laboratoire/catalogue/"+itoa(e.ID), map[string]any{
				"type": "labo", "code": "NFS", "libelle": e.Libelle, "famille": e.Famille, "prix": 5000, "actif": true,
				"parametres": e.Parametres}, nil)
		}
	}
	envoyerJSON(t, med, "POST", srv.URL+"/api/consultations", map[string]any{"patientId": josephine}, &id)
	envoyerJSON(t, med, "POST", srv.URL+"/api/consultations/"+itoa(id.ID)+"/examens", map[string]any{"type": "labo", "code": "NFS"}, nil)

	// Une vente au comptoir à un passant.
	envoyerJSON(t, pha, "POST", srv.URL+"/api/pharmacie/catalogue-de-depart", nil, nil)
	var produits []struct {
		ID    int64  `json:"id"`
		Code  string `json:"code"`
		Nom   string `json:"nom"`
		Unite string `json:"unite"`
	}
	envoyerJSON(t, pha, "GET", srv.URL+"/api/pharmacie/produits?q=AMOX500", nil, &produits)
	amox := produits[0]
	envoyerJSON(t, pha, "PUT", srv.URL+"/api/pharmacie/produits/"+itoa(amox.ID), map[string]any{
		"code": amox.Code, "nom": amox.Nom, "unite": amox.Unite, "prixVente": 150, "actif": true}, nil)
	envoyerJSON(t, pha, "POST", srv.URL+"/api/pharmacie/livraisons", map[string]any{"fournisseur": "Shalina",
		"lignes": []map[string]any{{"produitId": amox.ID, "peremption": time.Now().AddDate(1, 0, 0).Format(time.DateOnly), "quantite": 100}}}, nil)
	var vente struct {
		ID int64 `json:"id"`
	}
	envoyerJSON(t, pha, "POST", srv.URL+"/api/pharmacie/ventes", map[string]any{"client": "Passant",
		"lignes": []map[string]any{{"produitId": amox.ID, "quantite": 10}}}, &vente)

	// La caisse est fermée à l'accueil et au médecin.
	for _, c := range []*http.Client{acc, med} {
		if st := statut(t, c, srv.URL+"/api/caisse"); st != http.StatusForbidden {
			t.Fatalf("caisse ouverte à un autre rôle : %d", st)
		}
	}
	type tableau struct {
		Attente []struct {
			Patient *struct {
				ID int64 `json:"id"`
			} `json:"patient"`
			VenteID int64    `json:"venteId"`
			Titres  []string `json:"titres"`
			Total   int64    `json:"total"`
		} `json:"attente"`
	}
	var tab tableau
	envoyerJSON(t, cai, "GET", srv.URL+"/api/caisse", nil, &tab)
	if len(tab.Attente) != 3 || tab.Attente[0].Total != 25000 || tab.Attente[1].Total != 20000 || tab.Attente[2].VenteID != vente.ID {
		t.Fatalf("file de la caisse : %+v", tab)
	}

	// Ce que Joséphine doit : la consultation et la NFS.
	var dette struct {
		Elements []elementTest `json:"elements"`
	}
	envoyerJSON(t, cai, "GET", srv.URL+"/api/caisse/patients/"+itoa(josephine), nil, &dette)
	if len(dette.Elements) != 2 {
		t.Fatalf("à facturer : %+v", dette)
	}
	cles := []map[string]any{}
	for _, e := range dette.Elements {
		cles = append(cles, map[string]any{"source": e.Source, "sourceId": e.SourceID})
	}
	nouvelle := map[string]any{"patientId": josephine, "elements": cles,
		"ajouts": []map[string]any{{"type": "acte", "id": pansement, "quantite": 1}}, "remise": 5600, "motifRemise": "Famille du personnel"}

	// 20 % de remise : au-delà de ce que le caissier peut accorder seul.
	if st := envoyerJSON(t, cai, "POST", srv.URL+"/api/caisse/factures", nouvelle, nil); st != http.StatusBadRequest {
		t.Fatalf("remise de 20 %% : %d", st)
	}
	nouvelle["remise"] = 2800
	var f factureTest
	if st := envoyerJSON(t, cai, "POST", srv.URL+"/api/caisse/factures", nouvelle, &f); st != http.StatusCreated {
		t.Fatalf("facture : %d", st)
	}
	if !regexp.MustCompile(`^F\d\d-0001$`).MatchString(f.Numero) || f.Total != 28000 || f.PartPatient != 25200 || f.Statut != "a_payer" || len(f.Lignes) != 3 {
		t.Fatalf("facture créée : %+v", f)
	}
	// Les mêmes lignes ne se facturent pas deux fois.
	if st := envoyerJSON(t, cai, "POST", srv.URL+"/api/caisse/factures", nouvelle, nil); st != http.StatusBadRequest {
		t.Fatalf("double facturation : %d", st)
	}

	// Acompte en francs, avec la date prévue pour le reste.
	paie := func(c *http.Client, facture int64, corps map[string]any) (factureTest, int64, int) {
		var r struct {
			Facture  factureTest `json:"facture"`
			Paiement struct {
				Rendu int64 `json:"rendu"`
			} `json:"paiement"`
		}
		st := envoyerJSON(t, c, "POST", srv.URL+"/api/caisse/factures/"+itoa(facture)+"/paiements", corps, &r)
		return r.Facture, r.Paiement.Rendu, st
	}
	demain := time.Now().AddDate(0, 0, 7).Format(time.DateOnly)
	f, _, st := paie(cai, f.ID, map[string]any{"mode": "especes", "recu": 20000, "echeance": demain})
	if st != http.StatusCreated || f.Statut != "partielle" || f.Reste != 5200 || f.Echeance != demain {
		t.Fatalf("acompte : %d %+v", st, f)
	}
	// Le reste en dollars : il faut d'abord le taux du jour.
	if _, _, st := paie(cai, f.ID, map[string]any{"mode": "especes", "monnaie": "USD", "recu": 2}); st != http.StatusBadRequest {
		t.Fatalf("dollars sans taux : %d", st)
	}
	if st := envoyerJSON(t, cai, "PUT", srv.URL+"/api/caisse/taux", map[string]any{"taux": 2800}, nil); st != http.StatusOK {
		t.Fatalf("taux : %d", st)
	}
	f, rendu, st := paie(cai, f.ID, map[string]any{"mode": "especes", "monnaie": "USD", "recu": 2})
	if st != http.StatusCreated || f.Statut != "payee" || f.Reste != 0 || rendu != 400 {
		t.Fatalf("solde en dollars : %d %+v rendu %d", st, f, rendu)
	}
	if _, _, st := paie(cai, f.ID, map[string]any{"mode": "especes", "recu": 100}); st != http.StatusBadRequest {
		t.Fatalf("facture payée encaissée encore : %d", st)
	}

	// Paul : l'organisme paie 80 %, Paul paie 4 000 par carte.
	envoyerJSON(t, cai, "GET", srv.URL+"/api/caisse/patients/"+itoa(paul.ID), nil, &dette)
	facturerPaul := func() factureTest {
		var fp factureTest
		envoyerJSON(t, cai, "POST", srv.URL+"/api/caisse/factures", map[string]any{"patientId": paul.ID,
			"elements": []map[string]any{{"source": "consultation", "sourceId": dette.Elements[0].SourceID}}}, &fp)
		if fp.PartOrganisme != 16000 || fp.PartPatient != 4000 {
			t.Fatalf("facture de Paul : %+v", fp)
		}
		return fp
	}
	fp := facturerPaul()
	if _, _, st := paie(cai, fp.ID, map[string]any{"mode": "carte", "recu": 5000}); st != http.StatusBadRequest {
		t.Fatalf("carte au-delà du reste : %d", st)
	}
	if fp, _, st = paie(cai, fp.ID, map[string]any{"mode": "carte", "recu": 4000}); st != http.StatusCreated || fp.Statut != "payee" {
		t.Fatalf("carte : %d %+v", st, fp)
	}

	// Erreur : on annule la facture de Paul. Il est remboursé et sa
	// consultation redevient à facturer.
	if st := envoyerJSON(t, cai, "POST", srv.URL+"/api/caisse/factures/"+itoa(fp.ID)+"/annulation", map[string]any{"motif": ""}, nil); st != http.StatusBadRequest {
		t.Fatalf("annulation sans motif : %d", st)
	}
	if st := envoyerJSON(t, cai, "POST", srv.URL+"/api/caisse/factures/"+itoa(fp.ID)+"/annulation", map[string]any{"motif": "Mauvais type de consultation"}, &fp); st != http.StatusOK || fp.Statut != "annulee" {
		t.Fatalf("annulation : %d %+v", st, fp)
	}
	fp = facturerPaul()
	paie(cai, fp.ID, map[string]any{"mode": "especes", "recu": 4000})

	// La vente au comptoir : 1 500, le passant donne 2 000.
	var v struct {
		Elements []elementTest `json:"elements"`
	}
	envoyerJSON(t, cai, "GET", srv.URL+"/api/caisse/ventes/"+itoa(vente.ID), nil, &v)
	var fv factureTest
	if st := envoyerJSON(t, cai, "POST", srv.URL+"/api/caisse/factures", map[string]any{"elements": []map[string]any{
		{"source": "vente", "sourceId": vente.ID}}}, &fv); st != http.StatusCreated || fv.PartPatient != 1500 {
		t.Fatalf("facture de la vente : %d %+v", st, fv)
	}
	if _, rendu, _ := paie(cai, fv.ID, map[string]any{"mode": "especes", "recu": 2000}); rendu != 500 {
		t.Fatalf("monnaie rendue : %d", rendu)
	}
	envoyerJSON(t, cai, "GET", srv.URL+"/api/caisse", nil, &tab)
	if len(tab.Attente) != 0 {
		t.Fatalf("file après encaissement : %+v", tab)
	}

	// Relevé du mois de la mutuelle : la facture annulée n'y est pas.
	mois := time.Now().Format("2006-01")
	var rel struct {
		Releve struct {
			Organisme struct {
				Total int64 `json:"total"`
			} `json:"organisme"`
			Lignes []struct {
				Matricule     string `json:"matricule"`
				PartOrganisme int64  `json:"partOrganisme"`
			} `json:"lignes"`
		} `json:"releve"`
	}
	if st := envoyerJSON(t, cai, "GET", srv.URL+"/api/caisse/releves/"+itoa(mutuelle)+"?mois="+mois, nil, &rel); st != http.StatusOK ||
		len(rel.Releve.Lignes) != 1 || rel.Releve.Lignes[0].Matricule != "ENS-0042" || rel.Releve.Organisme.Total != 16000 {
		t.Fatalf("relevé : %d %+v", st, rel)
	}

	// Factures dues : aucune. Factures annulées : celle de Paul.
	var liste []map[string]any
	envoyerJSON(t, cai, "GET", srv.URL+"/api/caisse/factures?etat=annulees", nil, &liste)
	if len(liste) != 1 {
		t.Fatalf("factures annulées : %v", liste)
	}

	// Clôture : espèces 20 000 − 400 rendus − 4 000 remboursés + 4 000
	// + 1 500 = 21 100 ; 2 dollars ; 4 000 par carte.
	var clo struct {
		Caisse struct {
			Totaux struct {
				Nombre         int   `json:"nombre"`
				Especes        int64 `json:"especes"`
				Devise         int64 `json:"devise"`
				Carte          int64 `json:"carte"`
				Remboursements int64 `json:"remboursements"`
			} `json:"totaux"`
		} `json:"caisse"`
	}
	envoyerJSON(t, cai, "GET", srv.URL+"/api/caisse/cloture", nil, &clo)
	if tot := clo.Caisse.Totaux; tot.Nombre != 6 || tot.Especes != 21100 || tot.Devise != 200 || tot.Carte != 4000 || tot.Remboursements != 4000 {
		t.Fatalf("caisse ouverte : %+v", tot)
	}
	var c struct {
		EcartEspeces int64 `json:"ecartEspeces"`
		EcartDevise  int64 `json:"ecartDevise"`
	}
	if st := envoyerJSON(t, cai, "POST", srv.URL+"/api/caisse/cloture", map[string]any{"especesComptees": 21000, "deviseComptee": 2}, &c); st != http.StatusCreated || c.EcartEspeces != -100 || c.EcartDevise != 0 {
		t.Fatalf("clôture : %d %+v", st, c)
	}
	if st := envoyerJSON(t, cai, "POST", srv.URL+"/api/caisse/cloture", map[string]any{"especesComptees": 0}, nil); st != http.StatusBadRequest {
		t.Fatalf("clôture vide : %d", st)
	}

	// Le directeur accorde une remise plus forte (ici sur une pro forma).
	var pf factureTest
	if st := envoyerJSON(t, dir, "POST", srv.URL+"/api/caisse/factures", map[string]any{"client": "Entreprise Kasaï", "proForma": true,
		"ajouts": []map[string]any{{"type": "acte", "id": pansement, "quantite": 10}}, "remise": 15000, "motifRemise": "Convention en cours"}, &pf); st != http.StatusCreated ||
		!regexp.MustCompile(`^P\d\d-0001$`).MatchString(pf.Numero) || pf.PartPatient != 15000 {
		t.Fatalf("pro forma : %d %+v", st, pf)
	}
	if _, _, st := paie(dir, pf.ID, map[string]any{"mode": "especes", "recu": 15000}); st != http.StatusBadRequest {
		t.Fatalf("pro forma encaissée : %d", st)
	}

	// L'annulation est au journal du directeur.
	var journal []struct {
		Action string `json:"action"`
	}
	envoyerJSON(t, dir, "GET", srv.URL+"/api/journal", nil, &journal)
	trouve := false
	for _, e := range journal {
		trouve = trouve || e.Action == "annulation_facture"
	}
	if !trouve {
		t.Fatal("annulation absente du journal")
	}
}
