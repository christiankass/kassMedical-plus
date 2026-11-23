package patients

import (
	"database/sql"
	"fmt"
	"net/mail"
	"regexp"
	"strings"
	"time"

	"github.com/christiankass/kassmedical-plus/internal/parametres"
	"github.com/christiankass/kassmedical-plus/internal/tableur"
)

// ChampsImport sont les colonnes reconnues dans un fichier de patients.
var ChampsImport = []tableur.Champ{
	{Cle: "ancien", Titre: "Ancien numéro", Autres: []string{"Numéro", "Numéro dossier", "N° dossier", "Dossier", "N° patient", "Numéro patient", "Code patient", "ID"}, Exemple: "PS-0412"},
	{Cle: "nom", Titre: "Nom", Autres: []string{"Nom de famille"}, Exemple: "MBUYI"},
	{Cle: "postnom", Titre: "Post-nom", Autres: []string{"Postnom"}, Exemple: "KALONJI"},
	{Cle: "prenom", Titre: "Prénom", Autres: []string{"Prénoms"}, Exemple: "Grâce"},
	{Cle: "nomcomplet", Titre: "Nom complet", Autres: []string{"Noms", "Nom et prénom", "Nom et prénoms", "Nom prénom", "Nom postnom prénom", "Patient", "Nom du patient", "Noms du patient"}},
	{Cle: "sexe", Titre: "Sexe", Autres: []string{"Genre"}, Exemple: "F"},
	{Cle: "naissance", Titre: "Date de naissance", Autres: []string{"Né le", "Née le", "Né(e) le", "Naissance", "Date naiss", "DDN"}, Exemple: "15/03/1990"},
	{Cle: "lieu", Titre: "Lieu de naissance", Exemple: "Kinshasa"},
	{Cle: "nationalite", Titre: "Nationalité", Exemple: "Congolaise"},
	{Cle: "tel1", Titre: "Téléphone", Autres: []string{"Tél", "Tel", "Téléphone 1", "Tél 1", "Numéro de téléphone", "GSM", "Portable", "Cellulaire"}, Exemple: "+243 810 000 001"},
	{Cle: "tel2", Titre: "Téléphone 2", Autres: []string{"Tél 2", "Tel 2", "Autre téléphone"}},
	{Cle: "tel3", Titre: "Téléphone 3", Autres: []string{"Tél 3", "Tel 3"}},
	{Cle: "email", Titre: "E-mail", Autres: []string{"Email", "Courriel", "Mail", "Adresse e-mail"}},
	{Cle: "profession", Titre: "Profession", Autres: []string{"Métier", "Fonction"}, Exemple: "Enseignante"},
	{Cle: "etatcivil", Titre: "État civil", Autres: []string{"Situation matrimoniale", "Statut matrimonial", "Situation familiale"}, Exemple: "Mariée"},
	{Cle: "ville", Titre: "Ville", Exemple: "Kinshasa"},
	{Cle: "commune", Titre: "Commune", Autres: []string{"Quartier", "Arrondissement"}, Exemple: "Lemba"},
	{Cle: "adresse", Titre: "Adresse", Autres: []string{"Avenue", "Domicile", "Adresse complète"}, Exemple: "12, av. de la Paix"},
	{Cle: "contactnom", Titre: "Personne à prévenir", Autres: []string{"Personne de contact", "Contact urgence", "En cas d'urgence"}, Exemple: "MBUYI Jean (époux)"},
	{Cle: "contacttel", Titre: "Téléphone à prévenir", Autres: []string{"Téléphone personne à prévenir", "Tél urgence", "Téléphone urgence", "Téléphone du contact"}, Exemple: "+243 990 000 002"},
	{Cle: "fosa", Titre: "Autre n° de dossier", Autres: []string{"Autre numéro", "Numéro FOSA", "FOSA", "N° FOSA", "Autre n°", "Numéro registre", "N° registre"}},
	{Cle: "organisme", Titre: "Organisme", Autres: []string{"Entreprise", "Société", "Mutuelle", "Assurance", "Convention", "Employeur", "Organisme payeur", "Prise en charge"}, Exemple: "Brasserie du Fleuve"},
	{Cle: "matricule", Titre: "Matricule", Autres: []string{"N° matricule", "Matricule agent", "Numéro adhérent", "N° adhérent"}, Exemple: "BF-2201"},
}

// ExemplesImport remplissent le fichier modèle (patients fictifs), dans
// l'ordre de ChampsImport sans la colonne « Nom complet ».
var ExemplesImport = [][]string{
	{"PS-0412", "MBUYI", "KALONJI", "Grâce", "F", "15/03/1990", "Kinshasa", "Congolaise", "+243 810 000 001", "", "", "",
		"Enseignante", "Mariée", "Kinshasa", "Lemba", "12, av. de la Paix", "MBUYI Jean (époux)", "+243 990 000 002", "", "", ""},
	{"PS-0413", "KABEYA", "", "Paul", "M", "02/11/1978", "", "", "0820000003", "", "", "",
		"Comptable", "", "Kinshasa", "Gombe", "", "", "", "", "Brasserie du Fleuve", "BF-2201"},
}

var (
	separeTelephones = regexp.MustCompile(`\s*[/;,|]\s*|\s+(?:ou|et)\s+`)
	sexes            = map[string]string{"f": "F", "femme": "F", "feminin": "F", "fille": "F", "fem": "F",
		"m": "M", "h": "M", "homme": "M", "masculin": "M", "garcon": "M", "masc": "M"}
	etatsCivils = map[string]string{"celibataire": "Célibataire", "c": "Célibataire", "marie": "Marié(e)", "mariee": "Marié(e)",
		"marie(e)": "Marié(e)", "m": "Marié(e)", "union libre": "Union libre", "concubinage": "Union libre",
		"divorce": "Divorcé(e)", "divorcee": "Divorcé(e)", "divorce(e)": "Divorcé(e)", "d": "Divorcé(e)",
		"veuf": "Veuf(ve)", "veuve": "Veuf(ve)", "veuf(ve)": "Veuf(ve)", "v": "Veuf(ve)"}
)

// cleDoublon est ce qui identifie un patient pour repérer les doublons.
type cleDoublon struct{ nom, autre string }

type dejaVu struct {
	numero string // numéro kassMedical+ du patient déjà enregistré, vide s'il est dans le fichier
	id     int64  // son identifiant, pour la reprise d'un autre logiciel
	ligne  int
}

// Importer lit un fichier de patients (Excel ou CSV) et enregistre les
// lignes valides. En essai, rien n'est enregistré : le rapport dit ce
// qui serait importé. Les patients déjà présents (même ancien numéro,
// même nom et même date de naissance, ou même nom et même téléphone) et
// les lignes en erreur sont écartés ; le reste est importé.
func Importer(db *sql.DB, contenu []byte, auteur string, essai bool) (*tableur.Rapport, error) {
	cases, err := tableur.Lire(contenu)
	if err != nil {
		return nil, ErreurSaisie(err.Error())
	}
	t, err := tableur.Organiser(cases, ChampsImport)
	if err != nil {
		return nil, ErreurSaisie(err.Error())
	}
	if !t.A("nom") && !t.A("nomcomplet") {
		return nil, ErreurSaisie("Il manque la colonne « Nom » (ou « Nom complet »).")
	}
	if !t.A("sexe") {
		return nil, ErreurSaisie("Il manque la colonne « Sexe » : kassMedical+ en a besoin pour chaque patient (F ou M).")
	}
	lignes := t.Lignes()
	if len(lignes) == 0 {
		return nil, ErreurSaisie("Le fichier ne contient aucun patient sous la ligne des titres.")
	}
	rapport := t.Commencer(essai)
	rapport.Lignes = len(lignes)
	rapport.ApercuTitres = []string{"Ligne", "Ancien n°", "Nom", "Sexe", "Naissance", "Téléphone", "Prise en charge"}

	organismes, err := lireOrganismes(db)
	if err != nil {
		return nil, err
	}
	vus, err := indexDoublons(db)
	if err != nil {
		return nil, err
	}

	type aImporter struct {
		ancien      string
		identite    Identite
		organismeID *int64
		matricule   string
	}
	var valides []aImporter
	maintenant := time.Now()
	for _, l := range lignes {
		var i Identite
		if t.A("nomcomplet") && l.Valeur("nom") == "" {
			// « MBUYI KALONJI Grâce » : nom, post-nom, puis prénom(s).
			mots := strings.Fields(l.Valeur("nomcomplet"))
			switch {
			case len(mots) >= 3:
				i.Nom, i.PostNom, i.Prenom = mots[0], mots[1], strings.Join(mots[2:], " ")
			case len(mots) == 2:
				i.Nom, i.Prenom = mots[0], mots[1]
			case len(mots) == 1:
				i.Nom = mots[0]
			}
		} else {
			i.Nom, i.PostNom, i.Prenom = l.Valeur("nom"), l.Valeur("postnom"), l.Valeur("prenom")
		}
		i.Nom = strings.ToUpper(i.Nom)
		qui := strings.TrimSpace(i.NomComplet())
		if qui == "" {
			rapport.Remarquer(l.Numero, "erreur", "", "Le nom est vide.")
			continue
		}
		sexe := l.Valeur("sexe")
		i.Sexe = sexes[parametres.Cle(strings.Trim(sexe, ". "))]
		if i.Sexe == "" {
			if sexe == "" {
				rapport.Remarquer(l.Numero, "erreur", qui, "Le sexe est vide : écrivez F ou M.")
			} else {
				rapport.Remarquer(l.Numero, "erreur", qui, fmt.Sprintf("Sexe « %s » non reconnu : écrivez F ou M.", sexe))
			}
			continue
		}
		if v := l.Valeur("naissance"); v != "" {
			d, ok := tableur.Date(v)
			if !ok {
				rapport.Remarquer(l.Numero, "avertissement", qui, fmt.Sprintf("Date de naissance « %s » non reconnue : laissée vide (écrivez-la comme 15/03/1990).", v))
			} else if d > maintenant.Format(time.DateOnly) || maintenant.Year()-atoiAnnee(d) > 130 {
				rapport.Remarquer(l.Numero, "avertissement", qui, fmt.Sprintf("Date de naissance « %s » impossible : laissée vide.", v))
			} else {
				i.DateNaissance = d
			}
		}
		i.LieuNaissance, i.Nationalite = l.Valeur("lieu"), l.Valeur("nationalite")
		i.Email, i.Profession = l.Valeur("email"), l.Valeur("profession")
		i.Ville, i.Commune, i.Adresse = l.Valeur("ville"), l.Valeur("commune"), l.Valeur("adresse")
		i.ContactNom, i.NumeroFOSA = l.Valeur("contactnom"), l.Valeur("fosa")
		if v := l.Valeur("etatcivil"); v != "" {
			if e, ok := etatsCivils[parametres.Cle(strings.Trim(v, ". "))]; ok {
				i.EtatCivil = e
			} else {
				i.EtatCivil = v
			}
		}
		// Les téléphones : une cellule peut en contenir plusieurs
		// (« 0810000001 / 0990000002 »). Un numéro non valide est écarté.
		var tels []string
		for _, c := range []string{"tel1", "tel2", "tel3"} {
			for _, tel := range separeTelephones.Split(l.Valeur(c), -1) {
				if tel = strings.TrimSpace(tel); tel == "" {
					continue
				}
				if !telephoneValide.MatchString(tel) {
					rapport.Remarquer(l.Numero, "avertissement", qui, fmt.Sprintf("Téléphone « %s » non valide : écarté.", tel))
					continue
				}
				if len(tels) < 3 {
					tels = append(tels, tel)
				}
			}
		}
		tels = append(tels, "", "", "")
		i.Telephone1, i.Telephone2, i.Telephone3 = tels[0], tels[1], tels[2]
		if tel := l.Valeur("contacttel"); tel != "" {
			if telephoneValide.MatchString(tel) {
				i.ContactTelephone = tel
			} else {
				rapport.Remarquer(l.Numero, "avertissement", qui, fmt.Sprintf("Téléphone à prévenir « %s » non valide : écarté.", tel))
			}
		}
		if i.Email != "" {
			if _, err := mail.ParseAddress(i.Email); err != nil || strings.ContainsAny(i.Email, " <>") {
				rapport.Remarquer(l.Numero, "avertissement", qui, fmt.Sprintf("E-mail « %s » non valide : écarté.", i.Email))
				i.Email = ""
			}
		}
		if err := i.nettoyer(maintenant); err != nil {
			rapport.Remarquer(l.Numero, "erreur", qui, err.Error())
			continue
		}

		var organismeID *int64
		matricule := l.Valeur("matricule")
		priseEnCharge := "Privé"
		if nom := l.Valeur("organisme"); nom != "" && !estPrive(nom) {
			if o, ok := organismes[parametres.Cle(nom)]; ok {
				organismeID = &o.id
				priseEnCharge = o.nom
			} else {
				rapport.Remarquer(l.Numero, "avertissement", qui, fmt.Sprintf("Organisme « %s » inconnu : patient importé comme privé. Créez l'organisme dans Paramètres pour l'y rattacher.", nom))
				matricule = ""
			}
		} else {
			matricule = ""
		}
		if len([]rune(matricule)) > 40 {
			matricule = string([]rune(matricule)[:40])
		}

		ancien := l.Valeur("ancien")
		if len([]rune(ancien)) > 40 {
			rapport.Remarquer(l.Numero, "erreur", qui, "L'ancien numéro est trop long (40 caractères au maximum).")
			continue
		}
		cles := clesDoublon(ancien, i)
		if d, raison, ok := vus.trouver(cles); ok {
			if d.numero != "" {
				rapport.Remarquer(l.Numero, "doublon", qui, fmt.Sprintf("Déjà enregistré sous le numéro %s (%s) : ligne non importée.", d.numero, raison))
			} else {
				rapport.Remarquer(l.Numero, "doublon", qui, fmt.Sprintf("Même patient qu'à la ligne %d (%s) : ligne non importée.", d.ligne, raison))
			}
			continue
		}
		vus.ajouter(cles, dejaVu{ligne: l.Numero})
		valides = append(valides, aImporter{ancien, i, organismeID, matricule})
		rapport.Montrer(fmt.Sprint(l.Numero), ancien, qui, i.Sexe, i.DateNaissance, i.Telephone1, priseEnCharge)
	}
	rapport.Importes = len(valides)
	if essai || len(valides) == 0 {
		return rapport, nil
	}

	tx, err := db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	prefixe, n, err := prochainRang(tx, maintenant.Year())
	if err != nil {
		return nil, err
	}
	m := horodatage(maintenant)
	insertion, err := tx.Prepare(`INSERT INTO patients (numero, ancien_numero, nom, post_nom, prenom, sexe, date_naissance,
		lieu_naissance, nationalite, telephone1, telephone2, telephone3, email, profession, etat_civil, ville, commune,
		adresse, contact_nom, contact_telephone, numero_fosa, recherche, cree_le, cree_par, modifie_le)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return nil, err
	}
	defer insertion.Close()
	for k, v := range valides {
		i := v.identite
		num := fmt.Sprintf("%s%05d", prefixe, n+k)
		res, err := insertion.Exec(num, v.ancien, i.Nom, i.PostNom, i.Prenom, i.Sexe, i.DateNaissance, i.LieuNaissance,
			i.Nationalite, i.Telephone1, i.Telephone2, i.Telephone3, i.Email, i.Profession, i.EtatCivil, i.Ville,
			i.Commune, i.Adresse, i.ContactNom, i.ContactTelephone, i.NumeroFOSA, texteRecherche(num, v.ancien, i), m, auteur, m)
		if err != nil {
			return nil, err
		}
		id, _ := res.LastInsertId()
		if _, err := tx.Exec(`INSERT INTO prises_en_charge (patient_id, organisme_id, matricule, depuis, enregistre_par)
			VALUES (?, ?, ?, ?, ?)`, id, v.organismeID, v.matricule, m, auteur); err != nil {
			return nil, err
		}
		if k == 0 {
			rapport.Details = num
		}
		if k == len(valides)-1 && k > 0 {
			rapport.Details += " à " + num
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return rapport, nil
}

func atoiAnnee(d string) int {
	var a int
	fmt.Sscanf(d, "%d", &a)
	return a
}

// estPrive reconnaît une cellule « Privé » ou « Non » dans la colonne
// de l'organisme.
func estPrive(nom string) bool {
	switch parametres.Cle(nom) {
	case "prive", "privee", "privé", "non", "aucun", "aucune", "-", "neant", "particulier":
		return true
	}
	return false
}

type organismeImport struct {
	id  int64
	nom string
}

func lireOrganismes(db *sql.DB) (map[string]organismeImport, error) {
	rows, err := db.Query(`SELECT id, nom FROM organismes WHERE actif = 1`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	res := map[string]organismeImport{}
	for rows.Next() {
		var o organismeImport
		if err := rows.Scan(&o.id, &o.nom); err != nil {
			return nil, err
		}
		res[parametres.Cle(o.nom)] = o
	}
	return res, rows.Err()
}

// clesDoublon renvoie les clés qui identifient un patient, avec la
// raison affichée quand l'une d'elles est déjà prise.
func clesDoublon(ancien string, i Identite) map[cleDoublon]string {
	nom := parametres.Cle(i.Nom + " " + i.PostNom + " " + i.Prenom)
	// Sans date de naissance, deux patients du même nom ne sont des
	// doublons que si l'autre n'en a pas non plus.
	raison := "même nom et même date de naissance"
	if i.DateNaissance == "" {
		raison = "même nom, sans date de naissance"
	}
	cles := map[cleDoublon]string{{nom, "naissance:" + i.DateNaissance}: raison}
	if ancien != "" {
		cles[cleDoublon{"", "ancien:" + parametres.Cle(ancien)}] = "même ancien numéro"
	}
	for _, t := range []string{i.Telephone1, i.Telephone2, i.Telephone3} {
		if c := chiffres(t); len(c) >= 6 {
			cles[cleDoublon{nom, "tel:" + dernierNeuf(c)}] = "même nom et même téléphone"
		}
	}
	return cles
}

type index map[cleDoublon]dejaVu

func (x index) trouver(cles map[cleDoublon]string) (dejaVu, string, bool) {
	for c, raison := range cles {
		if d, ok := x[c]; ok {
			return d, raison, true
		}
	}
	return dejaVu{}, "", false
}

func (x index) ajouter(cles map[cleDoublon]string, d dejaVu) {
	for c := range cles {
		if _, ok := x[c]; !ok {
			x[c] = d
		}
	}
}

// indexDoublons lit une seule fois les patients déjà enregistrés.
func indexDoublons(db interface {
	Query(string, ...any) (*sql.Rows, error)
}) (index, error) {
	rows, err := db.Query(`SELECT ` + colonnesPatient + ` FROM patients`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	x := index{}
	for rows.Next() {
		p, err := scanner(rows)
		if err != nil {
			return nil, err
		}
		x.ajouter(clesDoublon(p.AncienNumero, p.Identite), dejaVu{numero: p.Numero, id: p.ID})
	}
	return x, rows.Err()
}
