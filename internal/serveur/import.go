package serveur

import (
	"io"
	"mime"
	"net/http"
	"strconv"

	"github.com/christiankass/kassmedical-plus/internal/audit"
	"github.com/christiankass/kassmedical-plus/internal/patients"
	"github.com/christiankass/kassmedical-plus/internal/pharmacie"
	"github.com/christiankass/kassmedical-plus/internal/tableur"
)

// Import des données existantes d'une clinique (étape 10), dans les
// paramètres du directeur : patients et stock de la pharmacie, depuis un
// fichier Excel ou CSV. Le fichier est d'abord analysé (essai), puis
// importé quand le directeur confirme.

// TailleMaxImport limite le fichier envoyé.
const TailleMaxImport = 15 << 20

// typesImport sont les types annoncés acceptés pour un fichier importé.
// Comme pour les documents, jamais ceux d'un formulaire.
var typesImport = map[string]bool{
	"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet": true,
	"application/vnd.ms-excel": true, "text/csv": true, "text/plain": true, "application/octet-stream": true,
}

type champImport struct {
	Titre       string   `json:"titre"`
	Autres      []string `json:"autres"`
	Obligatoire bool     `json:"obligatoire"`
	Exemple     string   `json:"exemple"`
}

func decrire(champs []tableur.Champ) []champImport {
	var res []champImport
	for _, c := range champs {
		if c.Cle == "nomcomplet" {
			continue // décrit avec le nom
		}
		res = append(res, champImport{c.Titre, c.Autres, c.Obligatoire || c.Cle == "nom" || c.Cle == "sexe", c.Exemple})
	}
	return res
}

func (s *Serveur) champsImport(w http.ResponseWriter, r *http.Request) {
	envoyer(w, map[string]any{
		"patients": decrire(patients.ChampsImport),
		"stock":    decrire(pharmacie.ChampsImport),
	})
}

func (s *Serveur) modeleImport(w http.ResponseWriter, r *http.Request) {
	var (
		titres   []string
		exemples [][]string
		nom      string
	)
	switch r.PathValue("quoi") {
	case "patients":
		for _, c := range patients.ChampsImport {
			if c.Cle != "nomcomplet" {
				titres = append(titres, c.Titre)
			}
		}
		exemples, nom = patients.ExemplesImport, "modele-patients.xlsx"
	case "stock":
		titres, exemples, nom = tableur.Modele(pharmacie.ChampsImport), pharmacie.ExemplesImport, "modele-stock.xlsx"
	default:
		erreur(w, http.StatusNotFound, "Import inconnu.")
		return
	}
	contenu := tableur.Ecrire(map[string]string{"patients": "Patients", "stock": "Stock"}[r.PathValue("quoi")],
		append([][]string{titres}, exemples...))
	h := w.Header()
	h.Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	h.Set("Content-Disposition", `attachment; filename="`+nom+`"`)
	h.Set("Content-Length", strconv.Itoa(len(contenu)))
	w.Write(contenu)
}

func (s *Serveur) importer(w http.ResponseWriter, r *http.Request) {
	quoi := r.PathValue("quoi")
	if quoi != "patients" && quoi != "stock" {
		erreur(w, http.StatusNotFound, "Import inconnu.")
		return
	}
	if t, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); !typesImport[t] {
		erreur(w, http.StatusUnsupportedMediaType, "Choisissez un classeur Excel (.xlsx) ou un fichier CSV.")
		return
	}
	contenu, err := io.ReadAll(http.MaxBytesReader(w, r.Body, TailleMaxImport+1))
	if err != nil {
		erreur(w, http.StatusRequestEntityTooLarge, "Le fichier est trop lourd : 15 Mo au maximum. Découpez-le en plusieurs fichiers.")
		return
	}
	se := sessionDe(r)
	essai := r.URL.Query().Get("essai") == "1"
	fichier := r.URL.Query().Get("nom")
	var rapport *tableur.Rapport
	if quoi == "patients" {
		rapport, err = patients.Importer(se.clinique.DB, contenu, se.utilisateur.Identifiant, essai)
	} else {
		rapport, err = pharmacie.ImporterStock(se.clinique.DB, contenu, fichier, se.utilisateur.Identifiant, essai)
	}
	if !s.resultat(w, err) {
		return
	}
	if !essai && rapport.Importes > 0 {
		action, details := audit.ImportPatients, itoa(int64(rapport.Importes))+" patients importés"
		if rapport.Details != "" && quoi == "patients" {
			details += " (" + rapport.Details + ")"
		}
		if quoi == "stock" {
			action, details = audit.ImportStock, rapport.Details
		}
		if fichier != "" {
			details += ", fichier « " + fichier + " »"
		}
		audit.Enregistrer(se.clinique.DB, audit.Entree{UtilisateurID: &se.utilisateur.ID, Identifiant: se.utilisateur.Identifiant,
			Action: action, Cible: quoi, Details: details, AdresseIP: ip(r)})
	}
	envoyer(w, rapport)
}
