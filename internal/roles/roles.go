// Package roles définit les rôles du personnel et les modules auxquels
// chacun a droit (contrôle d'accès par rôle, ou RBAC).
package roles

// Role est le rôle d'un utilisateur dans sa clinique.
type Role string

const (
	Accueil    Role = "accueil"
	Infirmier  Role = "infirmier"
	Medecin    Role = "medecin"
	Laborantin Role = "laborantin"
	Pharmacien Role = "pharmacien"
	Caissier   Role = "caissier"
	Directeur  Role = "directeur"
	Patient    Role = "patient"

	// Administrateur est l'administrateur kassMedical+. Son compte vit dans
	// la base de la plateforme, jamais dans celle d'une clinique.
	Administrateur Role = "administrateur"
)

// Libelles donne le nom affiché de chaque rôle.
var Libelles = map[Role]string{
	Accueil:    "Accueil / Secrétariat",
	Infirmier:  "Infirmier / Sage-femme",
	Medecin:    "Médecin",
	Laborantin: "Technicien de laboratoire",
	Pharmacien: "Pharmacien",
	Caissier:   "Caissier",
	Directeur:  "Directeur de la clinique",
	Patient:    "Patient",

	Administrateur: "Administrateur kassMedical+",
}

// Personnel liste les rôles qu'un directeur peut donner à un compte de sa
// clinique (ni patient, ni administrateur kassMedical+).
var Personnel = []Role{Accueil, Infirmier, Medecin, Laborantin, Pharmacien, Caissier, Directeur}

// EstPersonnel indique si r est un rôle du personnel d'une clinique.
func EstPersonnel(r Role) bool {
	for _, p := range Personnel {
		if p == r {
			return true
		}
	}
	return false
}

// Valide indique si r est un rôle connu.
func Valide(r Role) bool {
	_, ok := Libelles[r]
	return ok
}

// Module est une partie de l'application (une page du menu).
type Module struct {
	ID          string `json:"id"`
	Titre       string `json:"titre"`
	Description string `json:"description"`
	// Etape du plan de développement où le module sera construit.
	Etape int    `json:"etape"`
	roles []Role // rôles autorisés
}

// Modules liste tous les modules de la V1, dans l'ordre du menu.
// C'est la seule source de vérité des droits : le serveur refuse
// toute page à un rôle qui n'est pas listé ici.
var Modules = []Module{
	{ID: "patients", Titre: "Patients", Description: "Fiches patients, antécédents, allergies et constantes vitales.", Etape: 3,
		roles: []Role{Accueil, Infirmier, Medecin}},
	{ID: "rendez-vous", Titre: "Rendez-vous et file d'attente", Description: "Agenda des médecins et suivi des patients du jour.", Etape: 4,
		roles: []Role{Accueil, Infirmier, Medecin}},
	{ID: "consultations", Titre: "Consultations", Description: "Motif, examen clinique, diagnostic CIM-10 et prescriptions.", Etape: 5,
		roles: []Role{Medecin}},
	{ID: "pharmacie", Titre: "Pharmacie et stock", Description: "Délivrance des ordonnances et gestion du stock.", Etape: 7,
		roles: []Role{Pharmacien}},
	{ID: "laboratoire", Titre: "Laboratoire", Description: "Demandes d'examens, saisie et validation des résultats.", Etape: 8,
		roles: []Role{Laborantin, Medecin}},
	{ID: "caisse", Titre: "Facturation et caisse", Description: "Factures, encaissements, reçus et clôture du jour.", Etape: 9,
		roles: []Role{Caissier, Directeur}},
	{ID: "hospitalisation", Titre: "Hospitalisation", Description: "Carte des lits, admissions, transferts et sorties.", Etape: 12,
		roles: []Role{Medecin, Infirmier}},
	{ID: "statistiques", Titre: "Statistiques", Description: "Chiffres clés de la clinique.", Etape: 15,
		roles: []Role{Directeur}},
	{ID: "parametres", Titre: "Paramètres de la clinique", Description: "Coordonnées, logo, services, salles, tarifs, organismes conventionnés et comptes du personnel.", Etape: 2,
		roles: []Role{Directeur}},
	{ID: "application", Titre: "Application kassMedical+", Description: "Abonnement à kassMedical+ et mise à jour du logiciel.", Etape: 2,
		roles: []Role{Directeur}},
	{ID: "journal", Titre: "Journal d'audit", Description: "Qui a fait quoi, et quand.", Etape: 1,
		roles: []Role{Directeur}},
}

// Le dossier patient a deux parties : l'identité, que voit tout le module
// « patients », et la partie médicale, réservée aux soignants (le
// secrétariat ne voit ni antécédents, ni allergies, ni constantes).

// VoitMedical indique si r peut lire la partie médicale d'un dossier.
func VoitMedical(r Role) bool { return r == Medecin || r == Infirmier }

// ModifieMedical indique si r peut modifier les antécédents, le groupe
// sanguin et l'électrophorèse.
func ModifieMedical(r Role) bool { return r == Medecin }

// SaisitConstantes indique si r peut saisir constantes et allergies.
func SaisitConstantes(r Role) bool { return r == Medecin || r == Infirmier }

// Trouver renvoie le module d'identifiant id.
func Trouver(id string) (Module, bool) {
	for _, m := range Modules {
		if m.ID == id {
			return m, true
		}
	}
	return Module{}, false
}

// Peut indique si le rôle r a accès au module m.
func (m Module) Peut(r Role) bool {
	for _, autorise := range m.roles {
		if autorise == r {
			return true
		}
	}
	return false
}

// Autorises renvoie les modules accessibles au rôle r.
func Autorises(r Role) []Module {
	var res []Module
	for _, m := range Modules {
		if m.Peut(r) {
			res = append(res, m)
		}
	}
	return res
}
