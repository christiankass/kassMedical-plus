package serveur

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/christiankass/kassmedical-plus/internal/audit"
	"github.com/christiankass/kassmedical-plus/internal/auth"
	"github.com/christiankass/kassmedical-plus/internal/clinique"
	"github.com/christiankass/kassmedical-plus/internal/parametres"
	"github.com/christiankass/kassmedical-plus/internal/plateforme"
	"github.com/christiankass/kassmedical-plus/internal/relais"
	"github.com/christiankass/kassmedical-plus/internal/roles"
	"github.com/christiankass/kassmedical-plus/internal/synchro"
)

// Téléconsultation depuis chez le médecin.
//
// Le médecin se connecte au serveur en ligne (mot de passe puis code de
// son téléphone, comme le directeur). Il n'y voit que ses
// téléconsultations. Rien de ce qu'il fait n'est lu ni écrit dans la
// copie du serveur en ligne : chaque demande est relayée jusqu'au serveur
// de la clinique (package relais), qui la fait lui-même, comme si le
// médecin était dans la clinique. La clinique reste ainsi la seule à
// écrire dans ses données ; la copie en ligne suit au prochain envoi.
//
// Sans internet à la clinique, le médecin voit « le serveur de la
// clinique ne répond pas » : rien n'est fait à moitié.

// routeMedecin est une adresse que le médecin peut utiliser depuis chez
// lui. Dans motif, « # » est un nombre.
type routeMedecin struct {
	methode, motif string
	// quoi dit à quoi se rapporte le nombre : « consultation »,
	// « rendez-vous » ou « ordonnance ».
	quoi string
}

var routesMedecin = []routeMedecin{
	{"GET", "/api/consultations", ""},
	{"GET", "/api/consultations/references", ""},
	{"GET", "/api/consultations/cim10", ""},
	{"GET", "/api/consultations/produits", ""},
	{"POST", "/api/teleconsultations/#/debut", "rendez-vous"},
	{"GET", "/api/consultations/#", "consultation"},
	{"PUT", "/api/consultations/#", "consultation"},
	{"PUT", "/api/consultations/#/diagnostics", "consultation"},
	{"POST", "/api/consultations/#/examens", "consultation"},
	{"POST", "/api/consultations/#/examens/#/annulation", "consultation"},
	{"POST", "/api/consultations/#/avis", "consultation"},
	{"POST", "/api/consultations/#/cloture", "consultation"},
	{"PUT", "/api/consultations/#/ordonnance", "consultation"},
	{"POST", "/api/consultations/#/appel", "consultation"},
	{"GET", "/api/ordonnances/#", "ordonnance"},
}

// trouverRouteMedecin dit si l'adresse est permise au médecin à distance
// et renvoie le premier nombre de l'adresse.
func trouverRouteMedecin(methode, chemin string) (routeMedecin, int64, bool) {
	morceaux := strings.Split(strings.Trim(chemin, "/"), "/")
	for _, rt := range routesMedecin {
		if rt.methode != methode {
			continue
		}
		motif := strings.Split(strings.Trim(rt.motif, "/"), "/")
		if len(motif) != len(morceaux) {
			continue
		}
		var id int64
		ok := true
		for i, m := range motif {
			if m == "#" {
				n, err := strconv.ParseInt(morceaux[i], 10, 64)
				if err != nil || n <= 0 {
					ok = false
					break
				}
				if id == 0 {
					id = n
				}
				continue
			}
			if m != morceaux[i] {
				ok = false
				break
			}
		}
		if ok {
			return rt, id, true
		}
	}
	return routeMedecin{}, 0, false
}

// ---------- Serveur en ligne ----------

// abonnementOuvert dit si la clinique est abonnée et non suspendue.
// Sinon, il répond lui-même.
func (s *Serveur) abonnementOuvert(w http.ResponseWriter, c *clinique.Clinique) bool {
	a, err := s.Plateforme.LireAbonnement(c.Code)
	if err != nil {
		erreur(w, http.StatusUnauthorized, "Code clinique, identifiant ou mot de passe incorrect.")
		return false
	}
	if a.Suspendue {
		erreur(w, http.StatusForbidden, "L'accès à kassMedical+ est suspendu pour cette clinique. Contactez kassMedical+.")
		return false
	}
	return true
}

// accesMedecinOuvert dit si la clinique laisse ses médecins travailler
// depuis chez eux. Sinon, il répond lui-même.
func (s *Serveur) accesMedecinOuvert(w http.ResponseWriter, c *clinique.Clinique) bool {
	if !s.abonnementOuvert(w, c) {
		return false
	}
	coord, err := parametres.LireCoordonnees(c.DB)
	if err != nil {
		erreurInterne(w, err)
		return false
	}
	if !coord.MedecinsDistance {
		erreur(w, http.StatusForbidden, "La téléconsultation depuis chez soi n'est pas ouverte pour cette clinique. "+
			"Le directeur l'autorise dans Paramètres, sur le serveur de la clinique.")
		return false
	}
	return true
}

// accesSelonRole vérifie que la clinique ouvre l'accès à distance pour ce
// rôle (directeur ou médecin).
func (s *Serveur) accesSelonRole(w http.ResponseWriter, c *clinique.Clinique, role roles.Role) bool {
	switch role {
	case roles.Directeur:
		return s.accesDistanceOuvert(w, c)
	case roles.Medecin:
		return s.accesMedecinOuvert(w, c)
	}
	erreur(w, http.StatusForbidden, "Depuis internet, seuls le directeur et les médecins (pour leurs téléconsultations) "+
		"peuvent se connecter. Le reste du personnel travaille sur le serveur de la clinique.")
	return false
}

// medecinDistance contrôle chaque requête d'un médecin connecté au
// serveur en ligne : les adresses de ses téléconsultations partent vers
// la clinique, tout le reste est refusé. Il renvoie vrai quand la requête
// a reçu sa réponse.
func (s *Serveur) medecinDistance(w http.ResponseWriter, r *http.Request, c *clinique.Clinique, u *auth.Utilisateur) bool {
	if !s.accesMedecinOuvert(w, c) {
		return true
	}
	switch {
	case r.URL.Path == "/api/moi", r.URL.Path == "/api/deconnexion":
		return false
	case r.Method == http.MethodGet && r.URL.Path == "/api/modules/consultations":
		return false
	}
	if _, _, ok := trouverRouteMedecin(r.Method, r.URL.Path); !ok {
		erreur(w, http.StatusForbidden, "Depuis chez vous, seules vos téléconsultations sont ouvertes. "+
			"Pour le reste, travaillez sur le serveur de la clinique.")
		return true
	}
	s.relayer(w, r, c, u)
	return true
}

// relayer envoie la requête du médecin au serveur de la clinique et
// renvoie sa réponse.
func (s *Serveur) relayer(w http.ResponseWriter, r *http.Request, c *clinique.Clinique, u *auth.Utilisateur) {
	if s.Relais == nil {
		erreur(w, http.StatusServiceUnavailable, "Le relais vers les cliniques n'est pas démarré.")
		return
	}
	corps, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		erreur(w, http.StatusRequestEntityTooLarge, "Demande trop grosse.")
		return
	}
	rep, err := s.Relais.Envoyer(r.Context(), c.Code, relais.Demande{
		UtilisateurID: u.ID, Methode: r.Method, Chemin: r.URL.Path, Requete: r.URL.RawQuery, Corps: corps, IP: ip(r),
	})
	switch {
	case errors.Is(err, relais.ErrInjoignable):
		erreur(w, http.StatusServiceUnavailable, "Le serveur de la clinique ne répond pas (pas d'internet à la clinique ?). "+
			"Rien n'a été enregistré. Réessayez dans un instant.")
		return
	case errors.Is(err, relais.ErrDelai):
		erreur(w, http.StatusGatewayTimeout, "Le serveur de la clinique a mis trop de temps à répondre. "+
			"Vérifiez si votre saisie a été enregistrée avant de recommencer.")
		return
	case err != nil:
		return // le médecin a quitté la page
	}
	if rep.Type != "" {
		w.Header().Set("Content-Type", rep.Type)
	}
	if rep.Statut == 0 {
		rep.Statut = http.StatusOK
	}
	w.WriteHeader(rep.Statut)
	w.Write(rep.Corps)
}

// cliniqueDeLaCle vérifie la clé de liaison envoyée par le serveur d'une
// clinique. Sinon, il répond lui-même.
func (s *Serveur) cliniqueDeLaCle(w http.ResponseWriter, r *http.Request, code string) bool {
	cle, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	ab, err := s.Plateforme.VerifierCle(cle)
	if errors.Is(err, plateforme.ErrCleRefusee) {
		erreur(w, http.StatusUnauthorized, "Clé de liaison refusée. Vérifiez-la dans l'espace administrateur de la clinique.")
		return false
	}
	if err != nil {
		erreurInterne(w, err)
		return false
	}
	if code != ab.Code {
		erreur(w, http.StatusForbidden, "Cette clé de liaison n'est pas celle de cette clinique.")
		return false
	}
	if ab.Suspendue {
		erreur(w, http.StatusForbidden, "L'accès à kassMedical+ est suspendu pour cette clinique.")
		return false
	}
	return true
}

// prendreRelais : le serveur d'une clinique attend les demandes de ses
// médecins.
func (s *Serveur) prendreRelais(w http.ResponseWriter, r *http.Request) {
	if !s.EnLigne || s.Relais == nil {
		erreur(w, http.StatusNotFound, "Adresse inconnue.")
		return
	}
	var req synchro.PriseRelais
	if !lireJSON(w, r, &req) || !s.cliniqueDeLaCle(w, r, req.Clinique) {
		return
	}
	demandes := s.Relais.Prendre(r.Context(), req.Clinique, synchro.AttenteRelais)
	if demandes == nil {
		demandes = []relais.Demande{}
	}
	envoyer(w, synchro.ReponsePriseRelais{Demandes: demandes})
}

// repondreRelais : le serveur d'une clinique renvoie une réponse.
func (s *Serveur) repondreRelais(w http.ResponseWriter, r *http.Request) {
	if !s.EnLigne || s.Relais == nil {
		erreur(w, http.StatusNotFound, "Adresse inconnue.")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 12<<20)
	var req synchro.RetourRelais
	if !lireJSON(w, r, &req) || !s.cliniqueDeLaCle(w, r, req.Clinique) {
		return
	}
	s.Relais.Repondre(req.Clinique, req.Reponse)
	w.WriteHeader(http.StatusNoContent)
}

// ---------- Serveur de la clinique ----------

// cleRelais marque une requête refaite pour un médecin à distance. Elle
// n'existe que dans le programme : aucune requête venue du réseau ne la
// porte.
type cleRelais struct{}

// medecinPeutVoir vérifie que la consultation, le rendez-vous ou
// l'ordonnance est une téléconsultation de ce médecin.
func medecinPeutVoir(db *sql.DB, quoi string, id, medecinID int64) (bool, error) {
	var requete string
	switch quoi {
	case "":
		return true, nil
	case "rendez-vous":
		requete = `SELECT count(*) FROM rendez_vous WHERE id = ? AND medecin_id = ? AND teleconsultation = 1`
	case "consultation":
		requete = `SELECT count(*) FROM consultations c
			JOIN passages p ON p.id = c.passage_id
			JOIN rendez_vous rv ON rv.id = p.rendez_vous_id
			WHERE c.id = ? AND c.medecin_id = ? AND rv.teleconsultation = 1`
	case "ordonnance":
		requete = `SELECT count(*) FROM ordonnances o
			JOIN consultations c ON c.id = o.consultation_id
			JOIN passages p ON p.id = c.passage_id
			JOIN rendez_vous rv ON rv.id = p.rendez_vous_id
			WHERE o.id = ? AND c.medecin_id = ? AND rv.teleconsultation = 1`
	default:
		return false, nil
	}
	var n int
	err := db.QueryRow(requete, id, medecinID).Scan(&n)
	return n > 0, err
}

// reponseErreur fabrique une réponse d'erreur au format habituel.
func reponseErreur(d relais.Demande, statut int, message string) relais.Reponse {
	rec := httptest.NewRecorder()
	erreur(rec, statut, message)
	return relais.Reponse{ID: d.ID, Statut: rec.Code, Type: rec.Header().Get("Content-Type"), Corps: rec.Body.Bytes()}
}

// ExecuterRelais fait, sur le serveur de la clinique, la demande d'un
// médecin connecté au serveur en ligne. Tout est revérifié ici : la
// clinique décide.
func (s *Serveur) ExecuterRelais(ctx context.Context, c *clinique.Clinique, d relais.Demande) relais.Reponse {
	u, err := auth.Lire(c.DB, d.UtilisateurID)
	if err != nil || u.Role != roles.Medecin {
		return reponseErreur(d, http.StatusForbidden, "Ce compte n'est pas (ou plus) un compte de médecin actif à la clinique.")
	}
	coord, err := parametres.LireCoordonnees(c.DB)
	if err != nil {
		return reponseErreur(d, http.StatusInternalServerError, "Erreur interne du serveur de la clinique.")
	}
	if !coord.MedecinsDistance {
		return reponseErreur(d, http.StatusForbidden, "La clinique a fermé la téléconsultation depuis chez soi.")
	}
	rt, id, ok := trouverRouteMedecin(d.Methode, d.Chemin)
	if !ok {
		return reponseErreur(d, http.StatusForbidden, "Depuis chez vous, seules vos téléconsultations sont ouvertes.")
	}
	if peut, err := medecinPeutVoir(c.DB, rt.quoi, id, u.ID); err != nil {
		return reponseErreur(d, http.StatusInternalServerError, "Erreur interne du serveur de la clinique.")
	} else if !peut {
		audit.Enregistrer(c.DB, audit.Entree{UtilisateurID: &u.ID, Identifiant: u.Identifiant, Action: audit.AccesRefuse,
			Cible: d.Chemin, Details: "depuis chez lui : pas une de ses téléconsultations", AdresseIP: d.IP})
		return reponseErreur(d, http.StatusForbidden, "Depuis chez vous, seules vos téléconsultations sont ouvertes.")
	}
	adresse := d.Chemin
	if d.Requete != "" {
		adresse += "?" + d.Requete
	}
	ctx = context.WithValue(ctx, cleRelais{}, &session{clinique: c, utilisateur: u, distance: true})
	req, err := http.NewRequestWithContext(ctx, d.Methode, adresse, bytes.NewReader(d.Corps))
	if err != nil {
		return reponseErreur(d, http.StatusBadRequest, "Demande illisible.")
	}
	if len(d.Corps) > 0 {
		req.Header.Set("Content-Type", "application/json")
	}
	req.RemoteAddr = d.IP + ":0"
	rec := httptest.NewRecorder()
	s.gestionnaire().ServeHTTP(rec, req)
	return relais.Reponse{ID: d.ID, Statut: rec.Code, Type: rec.Header().Get("Content-Type"), Corps: rec.Body.Bytes()}
}

// gestionnaire renvoie les routes, construites une seule fois.
func (s *Serveur) gestionnaire() http.Handler {
	s.routesUneFois.Do(func() { s.routes = s.Handler() })
	return s.routes
}

// AttenteApresErreurRelais : pause après une erreur (pas d'internet…).
var AttenteApresErreurRelais = 15 * time.Second

// RelayerMedecinsEnBoucle garde, pour chaque clinique qui l'a ouvert, une
// demande en attente chez le serveur en ligne, pour faire aussitôt ce que
// ses médecins y demandent.
func (s *Serveur) RelayerMedecinsEnBoucle(ctx context.Context) {
	var mu sync.Mutex
	actives := map[string]bool{}
	for {
		if codes, err := s.Cliniques.Codes(); err == nil {
			for _, code := range codes {
				mu.Lock()
				deja := actives[code]
				if !deja {
					actives[code] = true
				}
				mu.Unlock()
				if deja {
					continue
				}
				go func(code string) {
					s.relayerMedecins(ctx, code)
					mu.Lock()
					delete(actives, code)
					mu.Unlock()
				}(code)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(30 * time.Second):
		}
	}
}

// relayerMedecins tourne tant que la clinique laisse ses médecins
// travailler depuis chez eux.
func (s *Serveur) relayerMedecins(ctx context.Context, code string) {
	for ctx.Err() == nil {
		c, err := s.Cliniques.Ouvrir(code)
		if err != nil {
			return
		}
		coord, err := parametres.LireCoordonnees(c.DB)
		if err != nil || !coord.MedecinsDistance {
			return
		}
		if desactivee, err := clinique.Desactivee(c.DB); err != nil || desactivee {
			return
		}
		demandes, err := synchro.PrendreRelais(ctx, clientSynchro, c.DB, code)
		if err != nil {
			if errors.Is(err, synchro.ErrSansLiaison) || errors.Is(err, context.Canceled) {
				return
			}
			if !errors.Is(err, synchro.ErrRelaisAbsent) {
				log.Printf("téléconsultation depuis chez le médecin (%s) : %v", code, err)
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(AttenteApresErreurRelais):
			}
			continue
		}
		for _, d := range demandes {
			go func(d relais.Demande) {
				rep := s.ExecuterRelais(ctx, c, d)
				if err := synchro.RepondreRelais(ctx, clientSynchro, c.DB, code, rep); err != nil {
					log.Printf("réponse au médecin à distance (%s) : %v", code, err)
				}
			}(d)
		}
	}
}

// modifierMedecinsDistance ouvre ou ferme la téléconsultation depuis chez
// soi pour les médecins de la clinique.
func (s *Serveur) modifierMedecinsDistance(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Autorise bool `json:"autorise"`
	}
	if !lireJSON(w, r, &req) {
		return
	}
	if !s.resultat(w, parametres.DefinirMedecinsDistance(sessionDe(r).clinique.DB, req.Autorise)) {
		return
	}
	if req.Autorise {
		s.tracer(r, "medecins-distance", "téléconsultation depuis chez soi ouverte aux médecins")
	} else {
		s.tracer(r, "medecins-distance", "téléconsultation depuis chez soi fermée aux médecins")
	}
	w.WriteHeader(http.StatusNoContent)
}
