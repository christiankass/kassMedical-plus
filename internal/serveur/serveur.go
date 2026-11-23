// Package serveur expose l'API HTTP et les écrans de kassMedical+.
package serveur

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"mime"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/christiankass/kassmedical-plus/internal/appel"
	"github.com/christiankass/kassmedical-plus/internal/audit"
	"github.com/christiankass/kassmedical-plus/internal/auth"
	"github.com/christiankass/kassmedical-plus/internal/clinique"
	"github.com/christiankass/kassmedical-plus/internal/miseajour"
	"github.com/christiankass/kassmedical-plus/internal/parametres"
	"github.com/christiankass/kassmedical-plus/internal/plateforme"
	"github.com/christiankass/kassmedical-plus/internal/relais"
	"github.com/christiankass/kassmedical-plus/internal/roles"
	"github.com/christiankass/kassmedical-plus/internal/web"
)

// NomCookie est le nom du cookie de session. Sa valeur est
// « <code clinique>.<jeton> » : le code dit dans quelle base chercher la
// session, et un jeton n'est valable que dans la base de sa clinique.
const NomCookie = "km_session"

// Serveur regroupe les dépendances des gestionnaires HTTP.
type Serveur struct {
	Cliniques  *clinique.Registre
	Plateforme *plateforme.Plateforme

	// EnLigne est vrai sur le serveur en ligne de kassMedical+, qui reçoit
	// une copie des données des cliniques (option -en-ligne).
	EnLigne bool

	// EmpreinteCertificat est l'empreinte du certificat que le serveur en
	// ligne a fabriqué lui-même (pas encore de nom de domaine). Elle est
	// ajoutée aux clés de liaison : les cliniques n'acceptent que ce
	// certificat. Vide avec un vrai certificat ou sans HTTPS.
	EmpreinteCertificat string

	// Service est vrai quand kassMedical+ tourne comme service Windows,
	// sans fenêtre : le code d'installation n'est alors visible par
	// personne. Le premier compte administrateur se crée sans code, mais
	// seulement depuis l'ordinateur où kassMedical+ est installé.
	Service bool

	// Appels de téléconsultation : seulement sur le serveur en ligne
	// (DemarrerAppels).
	Appels *appel.Service

	// Relais : demandes des médecins connectés au serveur en ligne,
	// en attente du serveur de leur clinique (serveur en ligne seulement).
	Relais *relais.Files

	routesUneFois sync.Once
	routes        http.Handler

	// EnvoiImmediat : la copie part vers le serveur en ligne dès la fin
	// d'une téléconsultation (pas dans les tests, qui synchronisent à la
	// main).
	EnvoiImmediat bool

	// Mise à jour automatique (absente dans les tests).
	MiseAJour  *miseajour.Gestionnaire
	Exe        string           // chemin du programme en cours
	Redemarrer func(numero int) // relance le serveur après installation
}

// Handler renvoie le routeur HTTP complet.
func (s *Serveur) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/config", s.config)
	mux.HandleFunc("POST /api/connexion", s.connexion)
	mux.HandleFunc("POST /api/connexion/code", s.codeDistance)
	mux.HandleFunc("POST /api/deconnexion", s.authentifie(s.deconnexion))
	mux.HandleFunc("GET /api/moi", s.authentifie(s.moi))
	mux.HandleFunc("GET /api/modules/{id}", s.authentifie(s.module))
	mux.HandleFunc("GET /api/journal", s.authentifie(s.autorise("journal", s.journal)))
	mux.HandleFunc("GET /api/pays", s.listePays)
	mux.HandleFunc("GET /api/logo/{code}", s.logo)

	// Paramètres de la clinique (directeur)
	param := func(h http.HandlerFunc) http.HandlerFunc { return s.authentifie(s.autorise("parametres", h)) }
	mux.HandleFunc("GET /api/parametres", param(s.lireParametres))
	mux.HandleFunc("PUT /api/parametres/clinique", param(s.modifierCoordonnees))
	mux.HandleFunc("PUT /api/parametres/logo", param(s.modifierLogo))
	mux.HandleFunc("PUT /api/parametres/caisse", param(s.modifierRemiseMax))
	mux.HandleFunc("PUT /api/parametres/acces-distance", param(s.modifierAccesDistance))
	mux.HandleFunc("PUT /api/parametres/medecins-distance", param(s.modifierMedecinsDistance))
	mux.HandleFunc("PUT /api/parametres/marque-site", param(s.modifierMarqueSite))
	mux.HandleFunc("GET /api/parametres/import", param(s.champsImport))
	mux.HandleFunc("GET /api/parametres/import/{quoi}/modele", param(s.modeleImport))
	mux.HandleFunc("POST /api/parametres/import/medicosoft", param(s.importerMedicoSoft))
	mux.HandleFunc("POST /api/parametres/import/{quoi}", param(s.importer))
	mux.HandleFunc("POST /api/parametres/personnel", param(s.creerCompte))
	mux.HandleFunc("PUT /api/parametres/personnel/{id}", param(s.modifierCompte))
	mux.HandleFunc("GET /api/parametres/personnel/groupe", param(s.personnelDuGroupe))
	mux.HandleFunc("POST /api/parametres/personnel/groupe", param(s.donnerAccesAuSite))
	mux.HandleFunc("GET /api/parametres/paiement", param(s.comptePaiement))
	mux.HandleFunc("PUT /api/parametres/paiement", param(s.enregistrerComptePaiement))
	mux.HandleFunc("DELETE /api/parametres/paiement", param(s.retirerComptePaiement))
	mux.HandleFunc("PUT /api/parametres/paiement/espace-patient", param(s.ouvrirPaiementPatient))
	mux.HandleFunc("POST /api/parametres/paiement/essai", param(s.paiementDEssai))
	appli := func(h http.HandlerFunc) http.HandlerFunc { return s.authentifie(s.autorise("application", h)) }
	mux.HandleFunc("GET /api/abonnement", appli(s.abonnementClinique))
	mux.HandleFunc("POST /api/abonnement/paiement", appli(s.payerAbonnement))
	mux.HandleFunc("GET /api/abonnement/paiement/{ref}", appli(s.suivrePaiementAbonnement))
	mux.HandleFunc("GET /api/parametres/paiement/essai/{id}", param(s.suivrePaiementDEssai))
	mux.HandleFunc("POST /api/parametres/{liste}", param(s.enregistrerListe))
	mux.HandleFunc("PUT /api/parametres/{liste}/{id}", param(s.enregistrerListe))

	// Dossier patient (accueil et soignants ; la partie médicale est vérifiée en plus)
	pat := func(h http.HandlerFunc) http.HandlerFunc { return s.authentifie(s.autorise("patients", h)) }
	mux.HandleFunc("GET /api/patients", pat(s.chercherPatients))
	mux.HandleFunc("POST /api/patients", pat(s.creerPatient))
	mux.HandleFunc("GET /api/patients/groupe", pat(s.chercherDansLeGroupe))
	mux.HandleFunc("POST /api/patients/groupe/reprendre", pat(s.reprendreDossier))
	mux.HandleFunc("GET /api/patients/{id}", pat(s.lirePatient))
	mux.HandleFunc("PUT /api/patients/{id}", pat(s.modifierPatient))
	mux.HandleFunc("PUT /api/patients/{id}/actif", pat(s.activerPatient))
	mux.HandleFunc("POST /api/patients/{id}/prise-en-charge", pat(s.changerPriseEnCharge))
	mux.HandleFunc("PUT /api/patients/{id}/medical", pat(s.enregistrerMedical))
	mux.HandleFunc("POST /api/patients/{id}/allergies", pat(s.ajouterAllergie))
	mux.HandleFunc("PUT /api/patients/{id}/allergies/{aid}", pat(s.activerAllergie))
	mux.HandleFunc("POST /api/patients/{id}/constantes", pat(s.ajouterConstantes))
	mux.HandleFunc("POST /api/patients/{id}/documents", pat(s.ajouterDocument))
	mux.HandleFunc("GET /api/patients/{id}/documents/{did}", pat(s.lireDocument))
	mux.HandleFunc("PUT /api/patients/{id}/documents/{did}", pat(s.activerDocument))
	mux.HandleFunc("GET /api/patients/{id}/acces", pat(s.accesPatient))
	mux.HandleFunc("POST /api/patients/{id}/acces", pat(s.donnerCodePatient))
	mux.HandleFunc("DELETE /api/patients/{id}/acces", pat(s.retirerAccesPatient))

	// Rendez-vous et file d'attente
	rdv := func(h http.HandlerFunc) http.HandlerFunc { return s.authentifie(s.autorise("rendez-vous", h)) }
	mux.HandleFunc("GET /api/accueil/references", rdv(s.references))
	mux.HandleFunc("GET /api/accueil/file", rdv(s.lireFile))
	mux.HandleFunc("POST /api/accueil/file", rdv(s.enregistrerArrivee))
	mux.HandleFunc("PUT /api/accueil/file/{id}/statut", rdv(s.changerStatutPassage))
	mux.HandleFunc("PUT /api/accueil/file/{id}/orientation", rdv(s.reorienter))
	mux.HandleFunc("GET /api/accueil/agenda", rdv(s.lireAgenda))
	mux.HandleFunc("POST /api/accueil/rendez-vous", rdv(s.prendreRendezVous))
	mux.HandleFunc("PUT /api/accueil/rendez-vous/{id}/statut", rdv(s.changerStatutRendezVous))

	// Consultations (médecins seulement)
	cons := func(h http.HandlerFunc) http.HandlerFunc { return s.authentifie(s.autorise("consultations", h)) }
	mux.HandleFunc("GET /api/consultations", cons(s.tableauConsultations))
	mux.HandleFunc("GET /api/consultations/references", cons(s.referencesConsultation))
	mux.HandleFunc("GET /api/consultations/cim10", cons(s.chercherCIM10))
	mux.HandleFunc("POST /api/consultations", cons(s.commencerConsultation))
	mux.HandleFunc("POST /api/teleconsultations/{id}/debut", cons(s.commencerTeleconsultation))
	mux.HandleFunc("POST /api/consultations/{id}/appel", cons(s.inviterMedecin))
	mux.HandleFunc("GET /api/consultations/{id}", cons(s.lireConsultation))
	mux.HandleFunc("PUT /api/consultations/{id}", cons(s.enregistrerConsultation))
	mux.HandleFunc("PUT /api/consultations/{id}/diagnostics", cons(s.definirDiagnostics))
	mux.HandleFunc("POST /api/consultations/{id}/examens", cons(s.demanderExamen))
	mux.HandleFunc("POST /api/consultations/{id}/examens/{eid}/annulation", cons(s.annulerExamen))
	mux.HandleFunc("POST /api/consultations/{id}/avis", cons(s.demanderAvis))
	mux.HandleFunc("POST /api/consultations/{id}/cloture", cons(s.cloturerConsultation))
	mux.HandleFunc("POST /api/avis/{id}/reponse", cons(s.repondreAvis))
	mux.HandleFunc("GET /api/consultations/produits", cons(s.produitsPrescription))
	mux.HandleFunc("PUT /api/consultations/{id}/ordonnance", cons(s.definirOrdonnance))

	// Pharmacie (étape 7)
	pha := func(h http.HandlerFunc) http.HandlerFunc { return s.authentifie(s.autorise("pharmacie", h)) }
	mux.HandleFunc("GET /api/ordonnances/{id}", s.authentifie(s.lireOrdonnance))
	mux.HandleFunc("GET /api/pharmacie", pha(s.tableauPharmacie))
	mux.HandleFunc("GET /api/pharmacie/produits", pha(s.produitsPharmacie))
	mux.HandleFunc("POST /api/pharmacie/produits", pha(s.enregistrerProduit))
	mux.HandleFunc("GET /api/pharmacie/produits/{id}", pha(s.ficheProduit))
	mux.HandleFunc("PUT /api/pharmacie/produits/{id}", pha(s.enregistrerProduit))
	mux.HandleFunc("POST /api/pharmacie/catalogue-de-depart", pha(s.catalogueDeDepart))
	mux.HandleFunc("PUT /api/pharmacie/lots/{id}", pha(s.ajusterLot))
	mux.HandleFunc("GET /api/pharmacie/livraisons", pha(s.livraisons))
	mux.HandleFunc("POST /api/pharmacie/livraisons", pha(s.enregistrerLivraison))
	mux.HandleFunc("POST /api/pharmacie/ordonnances/{id}/delivrance", pha(s.delivrerOrdonnance))
	mux.HandleFunc("POST /api/pharmacie/ventes", pha(s.vendre))

	// Laboratoire et imagerie (étape 8)
	lab := func(h http.HandlerFunc) http.HandlerFunc { return s.authentifie(s.autorise("laboratoire", h)) }
	mux.HandleFunc("GET /api/laboratoire", lab(s.tableauLaboratoire))
	mux.HandleFunc("GET /api/laboratoire/catalogue", lab(s.catalogueLaboratoire))
	mux.HandleFunc("POST /api/laboratoire/catalogue", lab(s.enregistrerExamen))
	mux.HandleFunc("PUT /api/laboratoire/catalogue/{id}", lab(s.enregistrerExamen))
	mux.HandleFunc("GET /api/laboratoire/bons/{id}/{type}", lab(s.lireBon))
	mux.HandleFunc("POST /api/laboratoire/bons/{id}/{type}/prise-en-charge", lab(s.prendreBon))
	mux.HandleFunc("PUT /api/laboratoire/bons/{id}/{type}/resultats", lab(s.enregistrerResultats))
	mux.HandleFunc("POST /api/laboratoire/analyses/{id}/images", lab(s.ajouterImage))
	mux.HandleFunc("GET /api/laboratoire/analyses/{id}/images/{did}", lab(s.lireImage))
	mux.HandleFunc("DELETE /api/laboratoire/analyses/{id}/images/{did}", lab(s.retirerImage))
	mux.HandleFunc("GET /api/patients/{id}/examens", pat(s.resultatsPatient))

	// Facturation et caisse (étape 9)
	cai := func(h http.HandlerFunc) http.HandlerFunc { return s.authentifie(s.autorise("caisse", h)) }
	mux.HandleFunc("GET /api/caisse", cai(s.tableauCaisse))
	mux.HandleFunc("PUT /api/caisse/taux", cai(s.definirTaux))
	mux.HandleFunc("GET /api/caisse/patients", cai(s.chercherPatientsCaisse))
	mux.HandleFunc("GET /api/caisse/patients/{id}", cai(s.patientCaisse))
	mux.HandleFunc("GET /api/caisse/ventes/{id}", cai(s.venteCaisse))
	mux.HandleFunc("GET /api/caisse/tarifs", cai(s.tarifsCaisse))
	mux.HandleFunc("GET /api/caisse/factures", cai(s.listeFactures))
	mux.HandleFunc("POST /api/caisse/factures", cai(s.creerFacture))
	mux.HandleFunc("GET /api/caisse/factures/{id}", cai(s.lireFacture))
	mux.HandleFunc("POST /api/caisse/factures/{id}/paiements", cai(s.encaisser))
	mux.HandleFunc("POST /api/caisse/factures/{id}/annulation", cai(s.annulerFacture))
	mux.HandleFunc("POST /api/caisse/factures/{id}/mobile", cai(s.demanderMobile))
	mux.HandleFunc("GET /api/caisse/mobile/{id}", cai(s.suivreMobile))
	mux.HandleFunc("GET /api/caisse/cloture", cai(s.clotureCaisse))
	mux.HandleFunc("POST /api/caisse/cloture", cai(s.cloturer))
	mux.HandleFunc("GET /api/caisse/releves", cai(s.organismesReleve))
	mux.HandleFunc("GET /api/caisse/releves/{id}", cai(s.releve))

	// Hospitalisation (étape 12)
	hos := func(h http.HandlerFunc) http.HandlerFunc { return s.authentifie(s.autorise("hospitalisation", h)) }
	mux.HandleFunc("GET /api/hospitalisation", hos(s.carteLits))
	mux.HandleFunc("POST /api/hospitalisation/sejours", hos(s.admettre))
	mux.HandleFunc("GET /api/hospitalisation/sejours/{id}", hos(s.lireSejour))
	mux.HandleFunc("POST /api/hospitalisation/sejours/{id}/transfert", hos(s.transferer))
	mux.HandleFunc("POST /api/hospitalisation/sejours/{id}/sortie", hos(s.sortieSejour))
	mux.HandleFunc("PUT /api/hospitalisation/lits/{id}/statut", hos(s.changerStatutLit))
	mux.HandleFunc("GET /api/hospitalisation/sejours/{id}/dossier", hos(s.dossierSejour))
	mux.HandleFunc("POST /api/hospitalisation/sejours/{id}/traitement", hos(s.prescrire))
	mux.HandleFunc("POST /api/hospitalisation/traitement/{id}/arret", hos(s.arreterTraitement))
	mux.HandleFunc("POST /api/hospitalisation/traitement/{id}/prises", hos(s.noterPrise))
	mux.HandleFunc("POST /api/hospitalisation/sejours/{id}/observations", hos(s.observer))
	mux.HandleFunc("POST /api/hospitalisation/sejours/{id}/comptes-rendus", hos(s.enregistrerCompteRendu))
	mux.HandleFunc("GET /api/hospitalisation/comptes-rendus/{id}", hos(s.lireCompteRendu))
	mux.HandleFunc("PUT /api/hospitalisation/comptes-rendus/{id}", hos(s.enregistrerCompteRendu))
	mux.HandleFunc("POST /api/hospitalisation/modeles-operatoires", hos(s.enregistrerModeleOperatoire))

	// Tableau de bord du directeur (étape 15)
	mux.HandleFunc("GET /api/statistiques", s.authentifie(s.autorise("statistiques", s.tableauDeBord)))
	mux.HandleFunc("GET /api/statistiques/groupe", s.authentifie(s.autorise("statistiques", s.statistiquesDuGroupe)))

	// Espace patient (étape 14), sur le serveur de la clinique et en ligne
	mux.HandleFunc("POST /api/patient/connexion", s.connexionPatient)
	mux.HandleFunc("POST /api/patient/deconnexion", s.patientConnecte(s.deconnexionPatient))
	mux.HandleFunc("GET /api/patient/moi", s.patientConnecte(s.moiPatient))
	mux.HandleFunc("GET /api/patient/dossier", s.patientConnecte(s.dossierPatient))
	mux.HandleFunc("GET /api/patient/factures/{id}", s.patientConnecte(s.facturePatient))
	mux.HandleFunc("POST /api/patient/factures/{id}/mobile", s.patientConnecte(s.payerFacturePatient))
	mux.HandleFunc("GET /api/patient/mobile/{ref}", s.patientConnecte(s.suivrePaiementPatient))
	mux.HandleFunc("GET /api/patient/images/{id}/{did}", s.patientConnecte(s.imagePatient))
	mux.HandleFunc("POST /api/patient/rendez-vous/{id}/appel", s.patientConnecte(s.inviterPatient))

	// Appels de téléconsultation (serveur en ligne) : on y entre avec une
	// invitation signée, sans compte.
	mux.HandleFunc("POST /api/synchro/appel", s.invitationClinique)
	mux.HandleFunc("GET /api/appel/{jeton}", s.infosAppel)
	mux.HandleFunc("GET /api/appel/{jeton}/messages", s.messagesAppel)
	mux.HandleFunc("POST /api/appel/{jeton}/messages", s.posterAppel)

	// Mise à jour du programme (directeur et administrateur kassMedical+)
	mux.HandleFunc("GET /api/mise-a-jour", s.authentifie(s.autorise("application", s.etatMiseAJour)))
	mux.HandleFunc("POST /api/mise-a-jour/installation", s.authentifie(s.autorise("application", s.installerMiseAJour)))
	mux.HandleFunc("GET /api/admin/mise-a-jour", s.administrateur(s.etatMiseAJour))
	mux.HandleFunc("POST /api/admin/mise-a-jour/installation", s.administrateur(s.installerMiseAJour))

	// Synchronisation avec le serveur en ligne
	mux.HandleFunc("GET /api/synchro", s.authentifie(s.autorise("parametres", s.etatSynchro)))
	mux.HandleFunc("GET /api/admin/cliniques/{code}/liaison", s.administrateur(s.liaisonAdmin))
	mux.HandleFunc("PUT /api/admin/cliniques/{code}/liaison", s.administrateur(s.lierClinique))
	mux.HandleFunc("DELETE /api/admin/cliniques/{code}/liaison", s.administrateur(s.delierClinique))
	mux.HandleFunc("POST /api/admin/cliniques/{code}/liaison/envoi", s.administrateur(s.envoyerClinique))
	mux.HandleFunc("POST /api/synchro/envoi", s.recevoir)
	mux.HandleFunc("POST /api/synchro/groupe", s.envoyerAuGroupe)
	mux.HandleFunc("POST /api/synchro/demandes", s.echangerDemandes)
	mux.HandleFunc("POST /api/synchro/relais", s.prendreRelais)
	mux.HandleFunc("POST /api/synchro/relais/reponse", s.repondreRelais)
	mux.HandleFunc("POST /api/synchro/abonnement", s.recevoirPaiementAbonnement)
	mux.HandleFunc("POST /api/synchro/abonnement/suivi", s.suivreAbonnementEnLigne)
	mux.HandleFunc("GET /api/admin/paiement", s.administrateur(s.comptePaiementAdmin))
	mux.HandleFunc("PUT /api/admin/paiement", s.administrateur(s.enregistrerComptePaiementAdmin))
	mux.HandleFunc("DELETE /api/admin/paiement", s.administrateur(s.retirerComptePaiementAdmin))
	mux.HandleFunc("PUT /api/admin/abonnements/{code}/tarif", s.administrateur(s.definirTarif))
	mux.HandleFunc("GET /api/admin/abonnements", s.administrateur(s.abonnements))
	mux.HandleFunc("POST /api/admin/abonnements", s.administrateur(s.creerAbonnement))
	mux.HandleFunc("POST /api/admin/abonnements/{code}/cle", s.administrateur(s.nouvelleCle))
	mux.HandleFunc("POST /api/admin/abonnements/{code}/suspension", s.administrateur(s.suspendre))
	mux.HandleFunc("PUT /api/admin/abonnements/{code}/groupe", s.administrateur(s.rangerSite))
	mux.HandleFunc("GET /api/admin/groupes", s.administrateur(s.groupes))
	mux.HandleFunc("POST /api/admin/groupes", s.administrateur(s.creerGroupe))
	mux.HandleFunc("PUT /api/admin/groupes/{id}", s.administrateur(s.modifierGroupe))
	mux.HandleFunc("DELETE /api/admin/groupes/{id}", s.administrateur(s.supprimerGroupe))
	mux.HandleFunc("POST /api/admin/groupes/{id}/suspension", s.administrateur(s.suspendreGroupe))

	// Espace administrateur kassMedical+
	mux.HandleFunc("POST /api/installation", s.installation)
	mux.HandleFunc("POST /api/admin/connexion", s.connexionAdmin)
	mux.HandleFunc("POST /api/admin/connexion/code", s.codeAdmin)
	mux.HandleFunc("POST /api/admin/deconnexion", s.administrateur(s.deconnexionAdmin))
	mux.HandleFunc("GET /api/admin/moi", s.administrateur(s.moiAdmin))
	mux.HandleFunc("GET /api/admin/cliniques", s.administrateur(s.cliniquesAdmin))
	mux.HandleFunc("POST /api/admin/cliniques", s.administrateur(s.creerClinique))
	mux.HandleFunc("PUT /api/admin/cliniques/{code}/activation", s.administrateur(s.activerClinique))
	mux.HandleFunc("DELETE /api/admin/cliniques/{code}", s.administrateur(s.supprimerClinique))
	mux.HandleFunc("GET /api/admin/journal", s.administrateur(s.journalAdmin))
	mux.HandleFunc("PUT /api/admin/mot-de-passe", s.administrateur(s.monMotDePasseAdmin))
	mux.HandleFunc("GET /api/admin/cliniques/{code}/comptes", s.administrateur(s.comptesAdmin))
	mux.HandleFunc("POST /api/admin/cliniques/{code}/comptes/{id}/mot-de-passe", s.administrateur(s.reinitialiserAdmin))
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		erreur(w, http.StatusNotFound, "Adresse inconnue.")
	})
	mux.Handle("/", ecrans())
	return entetesSecurite(mux)
}

// ---------- Contexte de la requête ----------

type cleContexte struct{}

type session struct {
	clinique    *clinique.Clinique
	utilisateur *auth.Utilisateur
	jeton       string
	// distance : requête d'un médecin connecté au serveur en ligne,
	// refaite par le serveur de la clinique.
	distance bool
}

func sessionDe(r *http.Request) *session {
	return r.Context().Value(cleContexte{}).(*session)
}

// authentifie n'appelle suivant que si la requête porte une session valide.
func (s *Serveur) authentifie(suivant http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Demande d'un médecin à distance, refaite ici par le relais : le
		// médecin et ses droits ont été vérifiés (ExecuterRelais).
		if se, ok := r.Context().Value(cleRelais{}).(*session); ok && !s.EnLigne {
			if s.cliniqueFermee(w, se.clinique) {
				return
			}
			suivant(w, r.WithContext(context.WithValue(r.Context(), cleContexte{}, se)))
			return
		}
		cookie, err := r.Cookie(NomCookie)
		if err != nil {
			erreur(w, http.StatusUnauthorized, "Veuillez vous connecter.")
			return
		}
		code, jeton, ok := strings.Cut(cookie.Value, ".")
		if !ok {
			erreur(w, http.StatusUnauthorized, "Veuillez vous connecter.")
			return
		}
		c, err := s.Cliniques.Ouvrir(code)
		if err != nil {
			erreur(w, http.StatusUnauthorized, "Veuillez vous connecter.")
			return
		}
		u, err := auth.Session(c.DB, jeton)
		if errors.Is(err, auth.ErrSessionExpiree) {
			s.noter(c, audit.Entree{UtilisateurID: &u.ID, Identifiant: u.Identifiant,
				Action: audit.SessionExpiree, AdresseIP: ip(r)})
			effacerCookie(w)
			erreur(w, http.StatusUnauthorized, "Votre session a expiré après une période d'inactivité. Veuillez vous reconnecter.")
			return
		}
		if err != nil {
			if !errors.Is(err, auth.ErrSession) {
				log.Printf("session : %v", err)
			}
			effacerCookie(w)
			erreur(w, http.StatusUnauthorized, "Veuillez vous connecter.")
			return
		}
		if s.EnLigne {
			if s.distanceFermee(w, r, c, u) {
				return
			}
		} else if s.cliniqueFermee(w, c) {
			return
		}
		ctx := context.WithValue(r.Context(), cleContexte{}, &session{clinique: c, utilisateur: u, jeton: jeton})
		suivant(w, r.WithContext(ctx))
	}
}

// autorise n'appelle suivant que si le rôle a accès au module. Chaque
// refus est inscrit au journal d'audit.
func (s *Serveur) autorise(idModule string, suivant http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		m, _ := roles.Trouver(idModule)
		if !s.verifierAcces(w, r, m) {
			return
		}
		suivant(w, r)
	}
}

func (s *Serveur) verifierAcces(w http.ResponseWriter, r *http.Request, m roles.Module) bool {
	se := sessionDe(r)
	if m.Peut(se.utilisateur.Role) {
		return true
	}
	s.noter(se.clinique, audit.Entree{UtilisateurID: &se.utilisateur.ID,
		Identifiant: se.utilisateur.Identifiant, Action: audit.AccesRefuse, Cible: m.ID, AdresseIP: ip(r)})
	erreur(w, http.StatusForbidden, "Accès refusé : votre rôle ne permet pas d'ouvrir cette page.")
	return false
}

// ---------- Gestionnaires ----------

func (s *Serveur) config(w http.ResponseWriter, r *http.Request) {
	// Sur le serveur local d'une clinique, il n'y a qu'une clinique :
	// l'écran de connexion n'a alors pas besoin de demander son code.
	type cliniqueJSON struct {
		Code string `json:"code"`
		Nom  string `json:"nom"`
		Logo bool   `json:"logo"`
	}
	var rep struct {
		Clinique *cliniqueJSON `json:"clinique"`
		Demo     bool          `json:"demo"`
		// Installation est vrai tant que le compte administrateur
		// kassMedical+ n'a pas été créé.
		Installation bool `json:"installation"`
		// Version est le numéro du programme (0 : version de test).
		Version int `json:"version"`
		// EnLigne est vrai sur le serveur en ligne de kassMedical+.
		EnLigne bool `json:"enLigne"`
		// CodeRequis : l'installation demande le code d'installation.
		CodeRequis bool `json:"codeRequis"`
		Service    bool `json:"service"`
	}
	installee, err := s.Plateforme.Installee()
	if err != nil {
		erreurInterne(w, err)
		return
	}
	rep.Installation = !installee
	rep.CodeRequis = rep.Installation && !s.sansCode(r)
	rep.EnLigne, rep.Service = s.EnLigne, s.Service
	if s.MiseAJour != nil {
		rep.Version = s.MiseAJour.Actuelle
	}
	codes, err := s.Cliniques.Codes()
	if err != nil {
		erreurInterne(w, err)
		return
	}
	if len(codes) == 1 && !s.EnLigne {
		if c, err := s.Cliniques.Ouvrir(codes[0]); err == nil {
			if coord, err := parametres.LireCoordonnees(c.DB); err == nil {
				rep.Clinique = &cliniqueJSON{Code: c.Code, Nom: coord.Nom, Logo: coord.Logo}
				rep.Demo = c.Code == "demo"
			}
		}
	}
	envoyer(w, rep)
}

func (s *Serveur) connexion(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Clinique    string `json:"clinique"`
		Identifiant string `json:"identifiant"`
		MotDePasse  string `json:"motDePasse"`
	}
	if !lireJSON(w, r, &req) {
		return
	}
	req.Clinique = strings.ToLower(strings.TrimSpace(req.Clinique))
	req.Identifiant = strings.TrimSpace(req.Identifiant)

	c, err := s.Cliniques.Ouvrir(req.Clinique)
	if err != nil {
		erreur(w, http.StatusUnauthorized, "Code clinique, identifiant ou mot de passe incorrect.")
		return
	}
	if s.EnLigne {
		s.connexionDistance(w, r, c, req.Identifiant, req.MotDePasse)
		return
	}
	if s.cliniqueFermee(w, c) {
		return
	}
	u, err := auth.Authentifier(c.DB, req.Identifiant, req.MotDePasse)
	entree := audit.Entree{Identifiant: req.Identifiant, AdresseIP: ip(r)}
	if u != nil {
		entree.UtilisateurID = &u.ID
	}
	switch {
	case errors.Is(err, auth.ErrBloque):
		entree.Action = audit.CompteBloque
		audit.Enregistrer(c.DB, entree)
		erreur(w, http.StatusTooManyRequests, "Trop d'essais incorrects : ce compte est bloqué pendant 5 minutes.")
		return
	case errors.Is(err, auth.ErrIdentifiants):
		entree.Action = audit.EchecConnexion
		audit.Enregistrer(c.DB, entree)
		erreur(w, http.StatusUnauthorized, "Code clinique, identifiant ou mot de passe incorrect.")
		return
	case err != nil:
		erreurInterne(w, err)
		return
	}
	jeton, err := auth.OuvrirSession(c.DB, u.ID)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	entree.Action = audit.Connexion
	audit.Enregistrer(c.DB, entree)
	s.ouvrirSession(w, r, c, u, jeton)
}

// ouvrirSession pose le cookie de session et renvoie le compte connecté.
func (s *Serveur) ouvrirSession(w http.ResponseWriter, r *http.Request, c *clinique.Clinique, u *auth.Utilisateur, jeton string) {
	http.SetCookie(w, &http.Cookie{
		Name:  NomCookie,
		Value: c.Code + "." + jeton,
		Path:  "/",
		// Le cookie survit à la fermeture de la fenêtre : on reste connecté
		// tant que la session vit (30 min sans activité, 12 h au plus).
		Expires:  time.Now().Add(auth.DureeMax),
		HttpOnly: true,
		Secure:   r.TLS != nil,
		SameSite: http.SameSiteStrictMode,
	})
	s.envoyerMoi(w, c, u)
}

func (s *Serveur) deconnexion(w http.ResponseWriter, r *http.Request) {
	se := sessionDe(r)
	if err := auth.FermerSession(se.clinique.DB, se.jeton); err != nil {
		erreurInterne(w, err)
		return
	}
	s.noter(se.clinique, audit.Entree{UtilisateurID: &se.utilisateur.ID,
		Identifiant: se.utilisateur.Identifiant, Action: audit.Deconnexion, AdresseIP: ip(r)})
	effacerCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Serveur) moi(w http.ResponseWriter, r *http.Request) {
	se := sessionDe(r)
	s.envoyerMoi(w, se.clinique, se.utilisateur)
}

func (s *Serveur) envoyerMoi(w http.ResponseWriter, c *clinique.Clinique, u *auth.Utilisateur) {
	modules := []roles.Module{}
	medecinDistance := s.EnLigne && u.Role == roles.Medecin
	for _, m := range roles.Autorises(u.Role) {
		// Abonnement et mise à jour se font sur le serveur de la clinique.
		if s.EnLigne && m.ID == "application" {
			continue
		}
		// Depuis chez lui, le médecin n'a que ses téléconsultations.
		if medecinDistance && m.ID != "consultations" {
			continue
		}
		modules = append(modules, m)
	}
	coord, err := parametres.LireCoordonnees(c.DB)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	rep := map[string]any{
		"utilisateur": u,
		"libelleRole": roles.Libelles[u.Role],
		"clinique":    coord,
		"modules":     modules,
	}
	if s.EnLigne {
		// Accès à distance : la page dit de quand date la copie.
		distance := map[string]any{"copieDu": ""}
		if a, err := s.Plateforme.LireAbonnement(c.Code); err == nil {
			distance["copieDu"] = a.DerniereSynchro
		}
		if medecinDistance {
			distance["medecin"] = true
			distance["joignable"] = s.Relais != nil && s.Relais.Joignable(c.Code)
		}
		rep["distance"] = distance
	}
	envoyer(w, rep)
}

func (s *Serveur) module(w http.ResponseWriter, r *http.Request) {
	m, ok := roles.Trouver(r.PathValue("id"))
	if !ok {
		erreur(w, http.StatusNotFound, "Cette page n'existe pas.")
		return
	}
	if !s.verifierAcces(w, r, m) {
		return
	}
	se := sessionDe(r)
	s.noter(se.clinique, audit.Entree{UtilisateurID: &se.utilisateur.ID,
		Identifiant: se.utilisateur.Identifiant, Action: audit.OuverturePage, Cible: m.ID, AdresseIP: ip(r)})
	envoyer(w, m)
}

func (s *Serveur) journal(w http.ResponseWriter, r *http.Request) {
	entrees, err := audit.Derniers(sessionDe(r).clinique.DB, 500)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	envoyer(w, entrees)
}

// ---------- Écrans ----------

func ecrans() http.Handler {
	fichiers, ok := web.Fichiers()
	if !ok {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.Write([]byte("Les écrans de kassMedical+ n'ont pas été compilés. Lancez « npm run build » dans le dossier web/, puis recompilez le serveur.\n"))
		})
	}
	statique := http.FileServerFS(fichiers)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Les écrans sont une application d'une seule page : toute adresse
		// inconnue renvoie index.html.
		chemin := strings.TrimPrefix(r.URL.Path, "/")
		if chemin != "" {
			if _, err := fs.Stat(fichiers, chemin); err != nil {
				r.URL.Path = "/"
			}
		}
		// index.html est toujours redemandé au serveur : sinon un
		// téléphone (Safari surtout) garde l'ancienne version des écrans
		// après une mise à jour. Les fichiers de assets/ portent une
		// empreinte dans leur nom : ils peuvent rester en cache.
		if strings.HasPrefix(r.URL.Path, "/assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		statique.ServeHTTP(w, r)
	})
}

// ---------- Utilitaires ----------

func entetesSecurite(suivant http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			h.Set("Cache-Control", "no-store")
		}
		suivant.ServeHTTP(w, r)
	})
}

// lireJSON décode le corps de la requête. Exiger le type JSON empêche un
// autre site d'envoyer un formulaire à la place de l'utilisateur.
func lireJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	if t, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); t != "application/json" {
		erreur(w, http.StatusUnsupportedMediaType, "Requête invalide.")
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		erreur(w, http.StatusBadRequest, "Requête invalide.")
		return false
	}
	return true
}

func envoyer(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(v)
}

func erreur(w http.ResponseWriter, statut int, message string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(statut)
	json.NewEncoder(w).Encode(map[string]string{"erreur": message})
}

func erreurInterne(w http.ResponseWriter, err error) {
	log.Printf("erreur interne : %v", err)
	erreur(w, http.StatusInternalServerError, "Erreur interne du serveur.")
}

func effacerCookie(w http.ResponseWriter) { effacerCookieNomme(w, NomCookie) }

func effacerCookieNomme(w http.ResponseWriter, nom string) {
	http.SetCookie(w, &http.Cookie{Name: nom, Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, SameSite: http.SameSiteStrictMode})
}

// sansCode dit si l'installation peut se faire sans code : en service
// Windows, depuis l'ordinateur du serveur lui-même.
func (s *Serveur) sansCode(r *http.Request) bool {
	a := net.ParseIP(ip(r))
	return s.Service && a != nil && a.IsLoopback()
}

// ip renvoie l'adresse de l'appareil qui fait la demande. Derrière IIS
// (app.kassmedical.com), la demande arrive de l'ordinateur lui-même :
// on prend alors l'adresse transmise par IIS dans X-Forwarded-For.
// Cet en-tête n'est cru que venant de l'ordinateur lui-même, sinon
// n'importe qui pourrait l'inventer.
func ip(r *http.Request) string {
	hote, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		hote = r.RemoteAddr
	}
	if a := net.ParseIP(hote); a == nil || !a.IsLoopback() {
		return hote
	}
	liste := strings.Split(r.Header.Get("X-Forwarded-For"), ",")
	transmise := strings.TrimSpace(liste[len(liste)-1])
	if transmise == "" {
		return hote
	}
	// IIS ajoute le port : « 41.243.10.5:52114 » ou « [2001:db8::1]:52114 ».
	if h, _, err := net.SplitHostPort(transmise); err == nil {
		transmise = h
	}
	if net.ParseIP(transmise) == nil {
		return hote
	}
	return transmise
}
