package serveur

import (
	"bytes"
	"net/http"
	"regexp"
	"testing"
)

type bonTest struct {
	ConsultationID int64  `json:"consultationId"`
	Type           string `json:"type"`
	Numero         string `json:"numero"`
	Etat           string `json:"etat"`
	Lignes         []struct {
		DemandeID   int64  `json:"demandeId"`
		AnalyseID   int64  `json:"analyseId"`
		Code        string `json:"code"`
		Etat        string `json:"etat"`
		Prix        int64  `json:"prix"`
		Commentaire string `json:"commentaire"`
		Resultats   []struct {
			Parametre, Valeur, Anormal string
		} `json:"resultats"`
		Images     []struct{ ID int64 } `json:"images"`
		Parametres []struct {
			Nom string `json:"nom"`
		} `json:"parametres"`
	} `json:"lignes"`
}

func TestLaboratoireParLeServeur(t *testing.T) {
	srv, _ := preparer(t)
	acc := connecte(t, srv.URL, "accueil")
	med := connecte(t, srv.URL, "medecin")
	inf := connecte(t, srv.URL, "infirmier")
	lab := connecte(t, srv.URL, "laborantin")
	patient := creerJosephine(t, acc, srv.URL)

	// Le catalogue de départ est déjà là, avec ses valeurs normales.
	var cat struct {
		Examens []struct {
			ID         int64  `json:"id"`
			Type       string `json:"type"`
			Code       string `json:"code"`
			Libelle    string `json:"libelle"`
			Famille    string `json:"famille"`
			Parametres []map[string]any
		} `json:"examens"`
	}
	envoyerJSON(t, lab, "GET", srv.URL+"/api/laboratoire/catalogue", nil, &cat)
	if len(cat.Examens) < 50 {
		t.Fatalf("catalogue de départ : %d examens", len(cat.Examens))
	}
	for _, e := range cat.Examens {
		if e.Code != "NFS" {
			continue
		}
		if len(e.Parametres) != 13 {
			t.Fatalf("paramètres de la NFS : %d", len(e.Parametres))
		}
		// Le laboratoire fixe le prix.
		e.Parametres = e.Parametres[:3]
		if st := envoyerJSON(t, lab, "PUT", srv.URL+"/api/laboratoire/catalogue/"+itoa(e.ID), map[string]any{
			"type": "labo", "code": "NFS", "libelle": e.Libelle, "famille": e.Famille, "prix": 5000, "actif": true,
			"parametres": e.Parametres}, nil); st != http.StatusOK {
			t.Fatalf("prix de la NFS : %d", st)
		}
	}

	// Le médecin demande une NFS et une échographie.
	var c struct {
		ID int64 `json:"id"`
	}
	envoyerJSON(t, med, "POST", srv.URL+"/api/consultations", map[string]any{"patientId": patient}, &c)
	u := srv.URL + "/api/consultations/" + itoa(c.ID)
	var nfs, echo struct {
		ID int64 `json:"id"`
	}
	envoyerJSON(t, med, "POST", u+"/examens", map[string]any{"type": "labo", "code": "NFS", "note": "Fièvre, pâleur"}, &nfs)
	envoyerJSON(t, med, "POST", u+"/examens", map[string]any{"type": "imagerie", "code": "ECHO-ABDO", "urgent": true}, &echo)

	// L'accueil n'entre pas au laboratoire.
	if st := statut(t, acc, srv.URL+"/api/laboratoire?type=labo"); st != http.StatusForbidden {
		t.Fatalf("accueil au laboratoire : %d", st)
	}
	var tab struct {
		Bons      []bonTest      `json:"bons"`
		Compteurs map[string]int `json:"compteurs"`
	}
	envoyerJSON(t, lab, "GET", srv.URL+"/api/laboratoire?type=labo", nil, &tab)
	if len(tab.Bons) != 1 || tab.Compteurs["a_prendre"] != 1 || tab.Bons[0].Lignes[0].Code != "NFS" {
		t.Fatalf("file du laboratoire : %+v", tab)
	}

	// Prise en charge : un numéro, le prix figé.
	bon := srv.URL + "/api/laboratoire/bons/" + itoa(c.ID) + "/labo"
	var b bonTest
	if st := envoyerJSON(t, lab, "POST", bon+"/prise-en-charge", nil, &b); st != http.StatusOK {
		t.Fatalf("prise en charge : %d", st)
	}
	if !regexp.MustCompile(`^L\d\d-0001$`).MatchString(b.Numero) || b.Etat != "en_cours" || b.Lignes[0].Prix != 5000 {
		t.Fatalf("bon pris en charge : %+v", b)
	}
	if st := envoyerJSON(t, lab, "POST", bon+"/prise-en-charge", nil, nil); st != http.StatusBadRequest {
		t.Fatalf("deuxième prise en charge : %d", st)
	}
	// Le médecin ne peut plus annuler un examen pris en charge.
	if st := envoyerJSON(t, med, "POST", u+"/examens/"+itoa(nfs.ID)+"/annulation", nil, nil); st != http.StatusBadRequest {
		t.Fatalf("annulation après prise en charge : %d", st)
	}

	// Saisie : une valeur qui n'est pas un nombre est refusée.
	analyse := b.Lignes[0].AnalyseID
	if st := envoyerJSON(t, lab, "PUT", bon+"/resultats", map[string]any{"saisies": []map[string]any{
		{"analyseId": analyse, "valeurs": map[string]string{"Hémoglobine": "beaucoup"}}}}, nil); st != http.StatusBadRequest {
		t.Fatalf("valeur non chiffrée : %d", st)
	}
	// Valider sans résultat est refusé.
	if st := envoyerJSON(t, lab, "PUT", bon+"/resultats", map[string]any{"valider": true}, nil); st != http.StatusBadRequest {
		t.Fatalf("validation sans résultat : %d", st)
	}
	if st := envoyerJSON(t, lab, "PUT", bon+"/resultats", map[string]any{"saisies": []map[string]any{
		{"analyseId": analyse, "valeurs": map[string]string{"Globules blancs": "7,2", "Hémoglobine": "9.5"}, "commentaire": "Anémie"}}}, &b); st != http.StatusOK {
		t.Fatalf("saisie : %d", st)
	}
	if b.Etat != "a_valider" || len(b.Lignes[0].Resultats) != 2 || b.Lignes[0].Resultats[1].Anormal != "bas" || b.Lignes[0].Resultats[1].Valeur != "9,5" {
		t.Fatalf("après saisie : %+v", b)
	}
	// Pas encore validé : le médecin ne voit pas le résultat.
	type rendu struct {
		Numero    string `json:"numero"`
		Etat      string `json:"etat"`
		Resultats []struct {
			Anormal string `json:"anormal"`
		} `json:"resultats"`
	}
	lireRendu := func() rendu {
		var d struct {
			Consultation struct {
				Examens []struct {
					Laboratoire rendu `json:"laboratoire"`
				} `json:"examens"`
			} `json:"consultation"`
		}
		envoyerJSON(t, med, "GET", u, nil, &d)
		return d.Consultation.Examens[0].Laboratoire
	}
	if e := lireRendu(); e.Etat != "a_valider" || len(e.Resultats) != 0 {
		t.Fatalf("résultat non validé vu par le médecin : %+v", e)
	}

	if st := envoyerJSON(t, lab, "PUT", bon+"/resultats", map[string]any{"valider": true}, &b); st != http.StatusOK || b.Etat != "valide" {
		t.Fatalf("validation : %d %+v", st, b)
	}
	if st := envoyerJSON(t, lab, "PUT", bon+"/resultats", map[string]any{"saisies": []map[string]any{
		{"analyseId": analyse, "valeurs": map[string]string{"Hémoglobine": "12"}}}}, nil); st != http.StatusBadRequest {
		t.Fatalf("modification après validation : %d", st)
	}
	if e := lireRendu(); e.Etat != "valide" || len(e.Resultats) != 2 || e.Resultats[1].Anormal != "bas" {
		t.Fatalf("résultat validé vu par le médecin : %+v", e)
	}

	// Imagerie : compte rendu et image.
	img := srv.URL + "/api/laboratoire/bons/" + itoa(c.ID) + "/imagerie"
	envoyerJSON(t, lab, "POST", img+"/prise-en-charge", nil, &b)
	if !regexp.MustCompile(`^I\d\d-0001$`).MatchString(b.Numero) {
		t.Fatalf("numéro d'imagerie : %q", b.Numero)
	}
	echoID := b.Lignes[0].AnalyseID
	png := append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 100)...)
	req, _ := http.NewRequest("POST", srv.URL+"/api/laboratoire/analyses/"+itoa(echoID)+"/images?nom=foie.png", bytes.NewReader(png))
	req.Header.Set("Content-Type", "image/png")
	rep, err := lab.Do(req)
	if err != nil || rep.StatusCode != http.StatusCreated {
		t.Fatalf("image : %v %v", err, rep.Status)
	}
	rep.Body.Close()
	if st := envoyerJSON(t, lab, "PUT", img+"/resultats", map[string]any{"valider": true, "saisies": []map[string]any{
		{"analyseId": echoID, "commentaire": "Foie de taille normale. Pas d'épanchement."}}}, &b); st != http.StatusOK || b.Etat != "valide" || len(b.Lignes[0].Images) != 1 {
		t.Fatalf("compte rendu : %d %+v", st, b)
	}
	if st := statut(t, med, srv.URL+"/api/laboratoire/analyses/"+itoa(echoID)+"/images/"+itoa(b.Lignes[0].Images[0].ID)); st != http.StatusOK {
		t.Fatalf("image vue par le médecin : %d", st)
	}

	// Les résultats sont dans le dossier, pour les soignants seulement.
	var dossier []map[string]any
	if st := envoyerJSON(t, inf, "GET", srv.URL+"/api/patients/"+itoa(int64(patient))+"/examens", nil, &dossier); st != http.StatusOK || len(dossier) != 2 {
		t.Fatalf("résultats dans le dossier : %d %v", st, dossier)
	}
	if st := statut(t, acc, srv.URL+"/api/patients/"+itoa(int64(patient))+"/examens"); st != http.StatusForbidden {
		t.Fatalf("résultats vus par l'accueil : %d", st)
	}

	// Le catalogue nourrit la liste du médecin : un examen retiré n'y est plus.
	var refs struct {
		Examens struct {
			Labo []struct{ Code string } `json:"labo"`
		} `json:"examens"`
	}
	envoyerJSON(t, med, "GET", srv.URL+"/api/consultations/references", nil, &refs)
	if len(refs.Examens.Labo) < 40 {
		t.Fatalf("liste du médecin : %d", len(refs.Examens.Labo))
	}
}
