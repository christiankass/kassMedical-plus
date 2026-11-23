// Package audit tient le journal d'audit : qui a fait quoi, et quand.
// Le journal est en ajout seul (la base refuse toute modification).
package audit

import (
	"database/sql"
	"log"
	"time"
)

// Actions enregistrées.
const (
	Connexion      = "connexion"
	EchecConnexion = "echec_connexion"
	CompteBloque   = "compte_bloque"
	Deconnexion    = "deconnexion"
	SessionExpiree = "session_expiree"
	OuverturePage  = "ouverture_page"
	AccesRefuse    = "acces_refuse"
	CreationCompte = "creation_compte"

	// Étape 2
	Installation           = "installation"
	CreationClinique       = "creation_clinique"
	ModificationParametres = "modification_parametres"
	ModificationCompte     = "modification_compte"
	ChangementMotDePasse   = "changement_mot_de_passe"
	MiseAJour              = "mise_a_jour"

	// Étape 6
	LiaisonEnLigne        = "liaison_en_ligne"
	CreationAbonnement    = "creation_abonnement"
	NouvelleCleLiaison    = "nouvelle_cle_liaison"
	SuspensionClinique    = "suspension_clinique"
	ReactivationClinique  = "reactivation_clinique"
	DesactivationClinique = "desactivation_clinique"
	SuppressionClinique   = "suppression_clinique"

	// Étape 3
	CreationPatient      = "creation_patient"
	ModificationPatient  = "modification_patient"
	MajusculesPatients   = "majuscules_patients" // anciennes fiches patients mises en majuscules (une fois, à la mise à jour)
	OuvertureDossier     = "ouverture_dossier"
	ModificationMedicale = "modification_medicale"
	AjoutConstantes      = "ajout_constantes"
	AjoutDocument        = "ajout_document"
	ConsultationDocument = "consultation_document"

	// Étape 4
	RendezVous       = "rendez_vous"
	ArriveePatient   = "arrivee_patient"
	ModificationFile = "modification_file"

	// Étape 5
	OuvertureConsultation    = "ouverture_consultation"
	ModificationConsultation = "modification_consultation"
	DemandeExamen            = "demande_examen"
	DemandeAvis              = "demande_avis"
	ReponseAvis              = "reponse_avis"
	ClotureConsultation      = "cloture_consultation"

	// Étape 7
	RedactionOrdonnance  = "redaction_ordonnance"
	DelivranceOrdonnance = "delivrance_ordonnance"
	VenteComptoir        = "vente_comptoir"
	LivraisonPharmacie   = "livraison_pharmacie"
	AjustementStock      = "ajustement_stock"
	ModificationProduit  = "modification_produit"

	// Étape 8
	PriseEnChargeExamen   = "prise_en_charge_examen"
	SaisieResultats       = "saisie_resultats"
	ValidationResultats   = "validation_resultats"
	ConsultationResultats = "consultation_resultats"
	ModificationExamen    = "modification_examen"

	// Étape 9
	CreationFacture   = "creation_facture"
	Encaissement      = "encaissement"
	AnnulationFacture = "annulation_facture"
	ClotureCaisse     = "cloture_caisse"
	TauxChange        = "taux_change"

	// Étape 10
	ImportPatients = "import_patients"
	ImportStock    = "import_stock"
	// ImportMedicoSoft : reprise d'une sauvegarde de MedicoSoft.
	ImportMedicoSoft = "import_medicosoft"

	// Étape 12
	Admission             = "admission"
	Transfert             = "transfert"
	SortieHospitalisation = "sortie_hospitalisation"
	EtatLit               = "etat_lit"

	// Étape 13
	PrescriptionSejour    = "prescription_sejour"
	ArretTraitement       = "arret_traitement"
	PriseMedicament       = "prise_medicament"
	ObservationSoins      = "observation_soins"
	CompteRenduOperatoire = "compte_rendu_operatoire"
	ModeleOperatoire      = "modele_operatoire"

	// Étape 14
	AccesPatient          = "acces_patient"
	RetraitAccesPatient   = "retrait_acces_patient"
	ConnexionPatient      = "connexion_patient"
	EchecConnexionPatient = "echec_connexion_patient"

	// Multi-sites
	CreationGroupe     = "creation_groupe"
	ModificationGroupe = "modification_groupe"
	SuppressionGroupe  = "suppression_groupe"
	RangementSite      = "rangement_site"
	RepriseDossier     = "reprise_dossier"     // dossier d'un autre site ouvert ici
	FusionDossier      = "fusion_dossier"      // information prise d'un autre site, plus récente
	AccesGroupe        = "acces_groupe"        // compte d'un autre site ouvert ici
	MotDePasseGroupe   = "mot_de_passe_groupe" // mot de passe changé dans un autre site
	PaiementEssai      = "paiement_essai"      // paiement mobile d'essai (Paramètres)
	DemandeMobile      = "demande_mobile"      // demande Mobile Money envoyée au patient (caisse)
	PaiementAbonnement = "paiement_abonnement" // paiement de l'abonnement kassMedical+ par Mobile Money

	// Téléconsultation (V2, étapes 5 à 8)
	AppelTeleconsultation = "appel_teleconsultation" // le médecin ouvre l'appel vidéo
	TarifAbonnement       = "tarif_abonnement"       // prix ou date de fin d'un abonnement changé (administrateur)
	ComptePaiement        = "compte_paiement"        // compte pawaPay de kassMedical+ (administrateur)
)

// Entree est une ligne du journal.
type Entree struct {
	ID            int64  `json:"id"`
	Horodatage    string `json:"horodatage"`
	UtilisateurID *int64 `json:"utilisateurId,omitempty"`
	Identifiant   string `json:"identifiant"`
	Action        string `json:"action"`
	Cible         string `json:"cible"`
	Details       string `json:"details"`
	AdresseIP     string `json:"adresseIp"`
}

// Enregistrer ajoute une entrée au journal. Un échec d'écriture est
// signalé dans la console mais ne bloque pas l'utilisateur.
func Enregistrer(db *sql.DB, e Entree) {
	if e.Horodatage == "" {
		e.Horodatage = time.Now().UTC().Format(time.RFC3339)
	}
	_, err := db.Exec(`INSERT INTO journal_audit
		(horodatage, utilisateur_id, identifiant, action, cible, details, adresse_ip)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		e.Horodatage, e.UtilisateurID, e.Identifiant, e.Action, e.Cible, e.Details, e.AdresseIP)
	if err != nil {
		log.Printf("journal d'audit : %v", err)
	}
}

// Derniers renvoie les n entrées les plus récentes.
func Derniers(db *sql.DB, n int) ([]Entree, error) {
	rows, err := db.Query(`SELECT id, horodatage, utilisateur_id, identifiant, action, cible, details, adresse_ip
		FROM journal_audit ORDER BY id DESC LIMIT ?`, n)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	res := []Entree{}
	for rows.Next() {
		var e Entree
		if err := rows.Scan(&e.ID, &e.Horodatage, &e.UtilisateurID, &e.Identifiant,
			&e.Action, &e.Cible, &e.Details, &e.AdresseIP); err != nil {
			return nil, err
		}
		res = append(res, e)
	}
	return res, rows.Err()
}
