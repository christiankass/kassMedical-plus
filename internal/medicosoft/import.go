package medicosoft

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/christiankass/kassmedical-plus/internal/patients"
	"github.com/christiankass/kassmedical-plus/internal/roles"
)

const logiciel = "medicosoft"

// Compte dit, pour une sorte de données, ce que contient la sauvegarde
// et ce qui en est repris.
type Compte struct {
	Total  int `json:"total"`  // dans la sauvegarde
	Repris int `json:"repris"` // ajouté ici par cet import
	Deja   int `json:"deja"`   // déjà là (import précédent, ou patient déjà enregistré)
	Ecarte int `json:"ecarte"` // non repris (voir Remarques)
}

// Rapport est le résultat d'un import (ou de son essai).
type Rapport struct {
	Essai         bool     `json:"essai"`
	Base          string   `json:"base"`
	Clinique      string   `json:"clinique"`
	Du            string   `json:"du"` // première et dernière consultation (AAAA-MM-JJ)
	Au            string   `json:"au"`
	Patients      Compte   `json:"patients"`
	Constantes    Compte   `json:"constantes"`
	Consultations Compte   `json:"consultations"`
	Diagnostics   Compte   `json:"diagnostics"`
	Traitements   Compte   `json:"traitements"`
	Examens       Compte   `json:"examens"`
	Antecedents   Compte   `json:"antecedents"`
	RendezVous    Compte   `json:"rendezVous"`
	Factures      int      `json:"factures"`
	Comptes       []string `json:"comptes"` // comptes du personnel créés (désactivés)
	Remarques     []string `json:"remarques"`
}

// maintenant est remplacée dans les tests.
var maintenant = time.Now

// Importer reprend la sauvegarde dans la base de la clinique, en une
// seule transaction. Avec essai, rien n'est enregistré : le rapport dit
// ce qui serait repris.
func Importer(db *sql.DB, s *Sauvegarde, auteur string, essai bool) (*Rapport, error) {
	tx, err := db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	im := &importeur{tx: tx, s: s, auteur: auteur, quand: maintenant(),
		r:        &Rapport{Essai: essai, Base: s.Base(), Comptes: []string{}, Remarques: []string{}},
		patients: map[string]int64{}, consultations: map[string]int64{}, comptes: map[string]int64{},
		noms: map[string]string{}}
	for _, etape := range []func() error{im.personnel, im.lirePatients, im.lireAntecedents, im.lireConstantes,
		im.lireConsultations, im.lireExamens, im.lireRendezVous} {
		if err := etape(); err != nil {
			return nil, err
		}
	}
	im.r.Factures = len(s.Lignes("invoice"))
	if essai {
		return im.r, nil
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return im.r, nil
}

type importeur struct {
	tx     *sql.Tx
	s      *Sauvegarde
	auteur string
	quand  time.Time
	r      *Rapport

	patients       map[string]int64 // identifiant MedicoSoft → patient ici
	consultations  map[string]int64
	numerosConsult map[string]string // identifiant MedicoSoft → numéro MedicoSoft (23FM0000001)
	comptes        map[string]int64  // utilisateur MedicoSoft → compte ici
	noms           map[string]string // utilisateur MedicoSoft → son nom
	personnes      map[string]Ligne  // utilisateurs MedicoSoft
}

// ---------- Registre des lignes reprises ----------

func (im *importeur) dejaRepris(tableau, ancien string) (int64, bool, error) {
	var id int64
	err := im.tx.QueryRow(`SELECT nouvel FROM reprises WHERE logiciel = ? AND tableau = ? AND ancien = ?`,
		logiciel, tableau, ancien).Scan(&id)
	if err == sql.ErrNoRows {
		return 0, false, nil
	}
	return id, err == nil, err
}

func (im *importeur) noter(tableau, ancien string, nouvel int64) error {
	_, err := im.tx.Exec(`INSERT OR REPLACE INTO reprises (logiciel, tableau, ancien, nouvel) VALUES (?, ?, ?, ?)`,
		logiciel, tableau, ancien, nouvel)
	return err
}

// ---------- Dates et textes ----------

// heure lit une date MedicoSoft (heure de la clinique, celle du serveur)
// et la rend comme kassMedical+ l'enregistre (UTC). Vide si illisible.
func heure(v string) string {
	t, ok := lireHeure(v)
	if !ok {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

func lireHeure(v string) (time.Time, bool) {
	v = strings.TrimSpace(v)
	for _, f := range []string{time.DateTime, time.DateOnly} {
		if t, err := time.ParseInLocation(f, v, time.Local); err == nil && t.Year() > 1900 {
			return t, true
		}
	}
	return time.Time{}, false
}

var (
	lignesPoints = regexp.MustCompile(`(?m)^[ \t.]*$`)
	lignesVides  = regexp.MustCompile(`\n{3,}`)
)

// texte nettoie un texte libre de MedicoSoft : fins de ligne Windows,
// lignes faites seulement de points, grands blancs.
func texte(v string) string {
	v = strings.ReplaceAll(v, "\r\n", "\n")
	v = strings.ReplaceAll(v, "\r", "\n")
	v = lignesPoints.ReplaceAllString(v, "")
	v = lignesVides.ReplaceAllString(v, "\n\n")
	return strings.TrimSpace(v)
}

// joindre met bout à bout les textes non vides.
func joindre(sep string, l ...string) string {
	var garde []string
	for _, v := range l {
		if v = strings.TrimSpace(v); v != "" {
			garde = append(garde, v)
		}
	}
	return strings.Join(garde, sep)
}

// champsJSON lit les champs « { "label1": "…", … } » de MedicoSoft.
func champsJSON(v string) string {
	var m map[string]any
	if json.Unmarshal([]byte(v), &m) != nil {
		return ""
	}
	cles := make([]string, 0, len(m))
	for k := range m {
		cles = append(cles, k)
	}
	sort.Slice(cles, func(i, j int) bool {
		a, _ := strconv.Atoi(strings.TrimLeft(cles[i], "label"))
		b, _ := strconv.Atoi(strings.TrimLeft(cles[j], "label"))
		return a < b
	})
	var l []string
	for _, k := range cles {
		if s, ok := m[k].(string); ok {
			if s = texte(s); s != "" {
				l = append(l, s)
			}
		}
	}
	return strings.Join(l, "\n")
}

var nombreTexte = regexp.MustCompile(`[0-9]+(?:[.,][0-9]+)?`)

// nombre lit le premier nombre d'une valeur (« 107 kg », « 37,5 »).
func nombre(v string) (float64, bool) {
	m := nombreTexte.FindString(v)
	if m == "" {
		return 0, false
	}
	f, err := strconv.ParseFloat(strings.ReplaceAll(m, ",", "."), 64)
	return f, err == nil
}

func (im *importeur) nom(utilisateur string) string {
	if n := im.noms[utilisateur]; n != "" {
		return n + " (MedicoSoft)"
	}
	return im.auteur
}

func supprime(l Ligne) bool { return l.Valeur("is_deleted") == "1" }

// ---------- Personnel ----------

var rolesMedicoSoft = map[string]roles.Role{
	"DOCTOR": roles.Medecin, "INFIRMIER": roles.Infirmier, "LABORANTIN": roles.Laborantin,
	"PHARMACIEN": roles.Pharmacien, "CAISSIER": roles.Caissier,
}

var identifiantPermis = regexp.MustCompile(`[^a-z0-9._-]+`)

func (im *importeur) personnel() error {
	im.personnes = map[string]Ligne{}
	for _, u := range im.s.Lignes("user") {
		im.personnes[u.Valeur("id")] = u
		im.noms[u.Valeur("id")] = u.Valeur("username")
	}
	for _, f := range im.s.Lignes("fosa") {
		if im.r.Clinique == "" {
			im.r.Clinique = f.Valeur("denomination")
		}
	}
	return nil
}

// compte renvoie le compte kassMedical+ d'un membre du personnel de
// MedicoSoft, en le créant (désactivé, sans mot de passe connu) la
// première fois. Le directeur pourra l'activer s'il travaille encore là.
func (im *importeur) compte(id string) (int64, error) {
	if c, ok := im.comptes[id]; ok {
		return c, nil
	}
	u := im.personnes[id]
	if u == nil || u.Valeur("user_type_id") != "DOCTOR" {
		// Seuls les médecins reçoivent un compte : une consultation saisie
		// par un autre membre du personnel va au « Médecin de MedicoSoft ».
		id = "inconnu"
		if c, ok := im.comptes[id]; ok {
			return c, nil
		}
		u = Ligne{"username": "Médecin de MedicoSoft", "login": "medecin", "user_type_id": "DOCTOR"}
	}
	if c, ok, err := im.dejaRepris("user", id); err != nil {
		return 0, err
	} else if ok {
		var existe int
		if err := im.tx.QueryRow(`SELECT count(*) FROM utilisateurs WHERE id = ?`, c).Scan(&existe); err != nil {
			return 0, err
		}
		if existe == 1 {
			im.comptes[id] = c
			return c, nil
		}
	}
	base := identifiantPermis.ReplaceAllString(strings.ToLower(u.Valeur("login")), "")
	if base == "" {
		base = "personnel"
	}
	base = "ms-" + base
	identifiant := base
	for k := 2; ; k++ {
		var n int
		if err := im.tx.QueryRow(`SELECT count(*) FROM utilisateurs WHERE identifiant = ?`, identifiant).Scan(&n); err != nil {
			return 0, err
		}
		if n == 0 {
			break
		}
		identifiant = fmt.Sprintf("%s-%d", base, k)
	}
	role := rolesMedicoSoft[u.Valeur("user_type_id")]
	if role == "" {
		role = roles.Accueil
	}
	// Mot de passe tiré au hasard et jamais montré : le compte est
	// désactivé ; l'espace administrateur en donne un nouveau si besoin.
	b := make([]byte, 18)
	rand.Read(b)
	hash, err := bcrypt.GenerateFromPassword([]byte(hex.EncodeToString(b)+"1"), bcrypt.MinCost)
	if err != nil {
		return 0, err
	}
	nom := strings.TrimSpace(u.Valeur("username"))
	if nom == "" {
		nom = identifiant
	}
	m := im.quand.UTC().Format(time.RFC3339)
	res, err := im.tx.Exec(`INSERT INTO utilisateurs (identifiant, nom_complet, role, mot_de_passe_hash, actif, cree_le, mdp_modifie_le)
		VALUES (?, ?, ?, ?, 0, ?, ?)`, identifiant, nom, string(role), string(hash), m, im.quand.UTC().Format("2006-01-02T15:04:05.000000Z"))
	if err != nil {
		return 0, err
	}
	c, _ := res.LastInsertId()
	if err := im.noter("user", id, c); err != nil {
		return 0, err
	}
	im.comptes[id] = c
	im.r.Comptes = append(im.r.Comptes, fmt.Sprintf("%s (%s)", nom, identifiant))
	return c, nil
}

// ---------- Patients ----------

func (im *importeur) lirePatients() error {
	lieux := map[string]Ligne{}
	for _, p := range im.s.Lignes("pcode") {
		lieux[p.Valeur("id")] = p
	}
	professions := map[string]string{}
	for _, p := range im.s.Lignes("profession") {
		professions[p.Valeur("id")] = p.Valeur("label")
	}
	reprise, err := patients.NouvelleReprise(im.tx, im.auteur, im.quand)
	if err != nil {
		return err
	}
	c := &im.r.Patients
	for _, p := range im.s.Lignes("patient") {
		if supprime(p) {
			continue
		}
		c.Total++
		ancienID := p.Valeur("id")
		if id, ok, err := im.dejaRepris("patient", ancienID); err != nil {
			return err
		} else if ok {
			im.patients[ancienID] = id
			c.Deja++
			continue
		}
		commune := lieux[p.Valeur("pcode_id")]
		ville := lieux[commune.Valeur("parent_id")]
		profession := p.Valeur("fonctions")
		if profession == "" && p.Valeur("profession_id") != "AUTRE" {
			profession = professions[p.Valeur("profession_id")]
		}
		i := patients.Identite{
			Nom: p.Valeur("name"), PostNom: p.Valeur("last_name"), Prenom: p.Valeur("first_name"),
			Sexe: p.Valeur("sex"), DateNaissance: p.Valeur("date_birth"), LieuNaissance: p.Valeur("place_of_birth"),
			Nationalite: p.Valeur("nationality"), Telephone1: p.Valeur("phone"), Telephone2: p.Valeur("phone1"),
			Telephone3: p.Valeur("phone2"), Email: p.Valeur("mail"), Profession: profession,
			EtatCivil: p.Valeur("civil_state"), Ville: ville.Valeur("label"), Commune: commune.Valeur("label"),
			Adresse: p.Valeur("address"), ContactNom: p.Valeur("person_emergency"),
			ContactTelephone: p.Valeur("person_emergency_phone"), NumeroFOSA: p.Valeur("fosa_number"),
		}
		if len(i.DateNaissance) > 10 {
			i.DateNaissance = i.DateNaissance[:10]
		}
		qui := joindre(" ", i.Nom, i.PostNom, i.Prenom)
		id, _, nouveau, _, err := reprise.Ajouter(p.Valeur("ipp"), i, heure(p.Valeur("date_create")))
		if err != nil {
			if _, saisie := err.(patients.ErreurSaisie); saisie {
				c.Ecarte++
				im.r.Remarques = append(im.r.Remarques, fmt.Sprintf("Patient %s (%s) non repris : %s", qui, p.Valeur("ipp"), err))
				continue
			}
			return err
		}
		if nouveau {
			c.Repris++
		} else {
			c.Deja++
		}
		im.patients[ancienID] = id
		if err := im.noter("patient", ancienID, id); err != nil {
			return err
		}
		if err := im.modeDeVie(id, p); err != nil {
			return err
		}
	}
	return nil
}

// modeDeVie reprend les habitudes et les antécédents familiaux notés
// sur la fiche du patient.
func (im *importeur) modeDeVie(patientID int64, p Ligne) error {
	var habitudes []string
	for _, h := range []struct{ col, nom string }{{"way_of_life_alcohol", "Alcool"},
		{"way_of_life_tobacco", "Tabac"}, {"way_of_life_dope", "Drogues"}} {
		if v := p.Valeur(h.col); v != "" {
			habitudes = append(habitudes, h.nom+" : "+strings.ToLower(v))
		}
	}
	vie := strings.Join(habitudes, ", ")
	if m := texte(strings.Trim(p.Valeur("way_of_life_medication"), "[] ")); m != "" {
		vie = joindre("\n", vie, "Médicaments : "+m)
	}
	return im.ajouterDossier(patientID, map[string]string{
		"mode_de_vie":           vie,
		"antecedents_familiaux": champsJSON(p.Valeur("family_history")),
		"groupe_sanguin":        p.Valeur("blood_group"),
		"electrophorese":        p.Valeur("electrophoresis"),
		"medecin_traitant":      p.Valeur("doctor"),
	})
}

// ajouterDossier complète la partie médicale du dossier : un texte déjà
// présent n'est pas répété, et rien de ce qui est noté ici n'est effacé.
func (im *importeur) ajouterDossier(patientID int64, ajouts map[string]string) error {
	vide := true
	for _, v := range ajouts {
		if strings.TrimSpace(v) != "" {
			vide = false
		}
	}
	if vide {
		return nil
	}
	m := im.quand.UTC().Format(time.RFC3339)
	if _, err := im.tx.Exec(`INSERT OR IGNORE INTO dossiers_medicaux (patient_id, modifie_le, modifie_par) VALUES (?, ?, ?)`,
		patientID, m, im.auteur); err != nil {
		return err
	}
	cols := make([]string, 0, len(ajouts))
	for col := range ajouts {
		cols = append(cols, col)
	}
	sort.Strings(cols)
	for _, col := range cols {
		v := strings.TrimSpace(ajouts[col])
		if v == "" {
			continue
		}
		var actuel string
		if err := im.tx.QueryRow(`SELECT `+col+` FROM dossiers_medicaux WHERE patient_id = ?`, patientID).Scan(&actuel); err != nil {
			return err
		}
		if strings.Contains(actuel, v) {
			continue
		}
		court := col == "groupe_sanguin" || col == "electrophorese" || col == "medecin_traitant"
		if court && actuel != "" {
			continue
		}
		if _, err := im.tx.Exec(`UPDATE dossiers_medicaux SET `+col+` = ?, modifie_le = ?, modifie_par = ? WHERE patient_id = ?`,
			joindre("\n\n", actuel, v), m, im.auteur, patientID); err != nil {
			return err
		}
	}
	return nil
}

func (im *importeur) lireAntecedents() error {
	colonnes := map[string]string{"CHIRURGICAUX": "antecedents_chirurgicaux", "FAMILIAUX": "antecedents_familiaux",
		"GYNECO": "antecedents_gyneco", "GYNECOLOGIQUES": "antecedents_gyneco"}
	c := &im.r.Antecedents
	for _, a := range im.s.Lignes("antecedent") {
		if supprime(a) {
			continue
		}
		c.Total++
		patientID, ok := im.patients[a.Valeur("patient_id")]
		v := texte(joindre(" : ", a.Valeur("label"), a.Valeur("comment")))
		if !ok || v == "" {
			c.Ecarte++
			continue
		}
		if _, deja, err := im.dejaRepris("antecedent", a.Valeur("id")); err != nil {
			return err
		} else if deja {
			c.Deja++
			continue
		}
		col := colonnes[a.Valeur("antecedent_type_id")]
		if col == "" {
			col = "antecedents_medicaux"
		}
		if t, ok := lireHeure(a.Valeur("date_create")); ok {
			v = t.Format("02/01/2006") + " : " + v
		}
		if err := im.ajouterDossier(patientID, map[string]string{col: v}); err != nil {
			return err
		}
		if err := im.noter("antecedent", a.Valeur("id"), patientID); err != nil {
			return err
		}
		c.Repris++
	}
	return nil
}

// ---------- Constantes ----------

func (im *importeur) lireConstantes() error {
	c := &im.r.Constantes
	insertion, err := im.tx.Prepare(`INSERT INTO constantes (patient_id, prise_le, temperature, tension_systolique,
		tension_diastolique, pouls, frequence_resp, spo2, poids, taille, saisi_par) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	defer insertion.Close()
	for _, v := range im.s.Lignes("vital_signs") {
		if supprime(v) {
			continue
		}
		c.Total++
		patientID, ok := im.patients[v.Valeur("patient_id")]
		quand := heure(v.Valeur("date_sv"))
		if quand == "" {
			quand = heure(v.Valeur("date_create"))
		}
		if !ok || quand == "" {
			c.Ecarte++
			continue
		}
		if _, deja, err := im.dejaRepris("vital_signs", v.Valeur("id")); err != nil {
			return err
		} else if deja {
			c.Deja++
			continue
		}
		mesure := func(col string, min, max float64) any {
			f, ok := nombre(v.Valeur(col))
			if !ok || f < min || f > max {
				return nil
			}
			return f
		}
		taille := mesure("size", 0.25, 250)
		if t, ok := taille.(float64); ok && t < 3 {
			taille = t * 100 // en mètres
		}
		if t, ok := taille.(float64); ok && t < 25 {
			taille = nil
		}
		sys, dia := mesure("pa", 40, 300), mesure("pad", 20, 200)
		if sys == nil || dia == nil || dia.(float64) >= sys.(float64) {
			sys, dia = nil, nil
		}
		valeurs := []any{mesure("temperature", 30, 45), sys, dia, mesure("pouls", 20, 250), mesure("fr", 4, 90),
			mesure("satoxy", 50, 100), mesure("weight", 0.3, 350), taille}
		vide := true
		for _, x := range valeurs {
			if x != nil {
				vide = false
			}
		}
		if vide {
			c.Ecarte++
			continue
		}
		args := append([]any{patientID, quand}, valeurs...)
		args = append(args, im.nom(v.Valeur("user_created_id")))
		res, err := insertion.Exec(args...)
		if err != nil {
			return err
		}
		id, _ := res.LastInsertId()
		if err := im.noter("vital_signs", v.Valeur("id"), id); err != nil {
			return err
		}
		c.Repris++
	}
	return nil
}

// ---------- Consultations ----------

func (im *importeur) lireConsultations() error {
	im.numerosConsult = map[string]string{}
	conclusions := map[string]string{}
	for _, l := range im.s.Lignes("consultation_conclusion") {
		conclusions[l.Valeur("id")] = l.Valeur("label")
	}
	sorties := map[string]string{}
	for _, l := range im.s.Lignes("output_mode") {
		sorties[l.Valeur("id")] = l.Valeur("label")
	}
	maladies := map[string]string{}
	for _, l := range im.s.Lignes("disease") {
		maladies[l.Valeur("id")] = l.Valeur("label")
	}
	diagnostics := map[string][]Ligne{}
	for _, d := range im.s.Lignes("diagnostic") {
		if !supprime(d) {
			diagnostics[d.Valeur("consultation_id")] = append(diagnostics[d.Valeur("consultation_id")], d)
			im.r.Diagnostics.Total++
		}
	}
	traitements := map[string][]Ligne{}
	for _, t := range im.s.Lignes("traitement") {
		if !supprime(t) {
			traitements[t.Valeur("consultation_id")] = append(traitements[t.Valeur("consultation_id")], t)
			im.r.Traitements.Total++
		}
	}
	insertion, err := im.tx.Prepare(`INSERT INTO consultations (patient_id, medecin_id, statut, plainte, histoire,
		interrogatoire, examen_physique, conduite, ordonnance_sortie, commence_le, modifie_le, cloture_le)
		VALUES (?, ?, 'cloturee', ?, ?, ?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	defer insertion.Close()

	c := &im.r.Consultations
	for _, l := range im.s.Lignes("consultation") {
		if supprime(l) {
			continue
		}
		c.Total++
		ancienID := l.Valeur("id")
		im.numerosConsult[ancienID] = l.Valeur("number")
		debut := heure(l.Valeur("date_consultation"))
		if j := l.Valeur("date_consultation"); len(j) >= 10 {
			if im.r.Du == "" || j[:10] < im.r.Du {
				im.r.Du = j[:10]
			}
			if j[:10] > im.r.Au {
				im.r.Au = j[:10]
			}
		}
		if id, ok, err := im.dejaRepris("consultation", ancienID); err != nil {
			return err
		} else if ok {
			im.consultations[ancienID] = id
			c.Deja++
			im.r.Diagnostics.Deja += len(diagnostics[ancienID])
			im.r.Traitements.Deja += len(traitements[ancienID])
			continue
		}
		patientID, ok := im.patients[l.Valeur("patient_id")]
		if !ok || debut == "" {
			c.Ecarte++
			im.r.Diagnostics.Ecarte += len(diagnostics[ancienID])
			im.r.Traitements.Ecarte += len(traitements[ancienID])
			continue
		}
		auteurID := l.Valeur("doctor_consultation_id")
		if auteurID == "" {
			auteurID = l.Valeur("user_orientation_id")
		}
		if auteurID == "" {
			auteurID = l.Valeur("user_create_id")
		}
		medecin, err := im.compte(auteurID)
		if err != nil {
			return err
		}
		examen := texte(l.Valeur("physical_exams"))
		if examen == "" {
			examen = champsJSON(l.Valeur("physical_exams_json"))
		}
		sortie := texte(l.Valeur("orientation_comment"))
		if mode := sorties[l.Valeur("output_mode_id")]; mode != "" {
			sortie = joindre("\n", "Sortie : "+strings.ToLower(mode), sortie)
		}
		conduite := joindre("\n\n",
			joindre(" — ", conclusions[l.Valeur("conclision_id")], texte(l.Valeur("conclusion_comment"))),
			sortie, texte(l.Valeur("comment")),
			"Consultation n° "+l.Valeur("number")+" dans MedicoSoft.")
		var ordonnance []string
		for _, t := range traitements[ancienID] {
			ligne := joindre(" — ", texte(t.Valeur("traitement")), texte(t.Valeur("posology")), texte(t.Valeur("duration")))
			if e := texte(t.Valeur("exceptions")); e != "" {
				ligne += " (" + e + ")"
			}
			if ligne != "" {
				ordonnance = append(ordonnance, "• "+ligne)
			}
		}
		fin := heure(l.Valeur("date_conclusion"))
		if fin == "" {
			fin = heure(l.Valeur("date_orientation"))
		}
		if fin == "" || fin < debut {
			fin = debut
		}
		res, err := insertion.Exec(patientID, medecin, texte(l.Valeur("reason")),
			joindre("\n\n", texte(l.Valeur("anamnese")), texte(l.Valeur("disease_history"))),
			champsJSON(l.Valeur("systemic_questioning")), examen, conduite, strings.Join(ordonnance, "\n"), debut, fin, fin)
		if err != nil {
			return err
		}
		id, _ := res.LastInsertId()
		im.consultations[ancienID] = id
		if err := im.noter("consultation", ancienID, id); err != nil {
			return err
		}
		c.Repris++
		im.r.Traitements.Repris += len(traitements[ancienID])
		for k, d := range diagnostics[ancienID] {
			libelle := maladies[d.Valeur("disease_id")]
			if com := texte(d.Valeur("comment")); com != "" && com != libelle {
				libelle = joindre(" — ", libelle, com)
			}
			if libelle == "" {
				im.r.Diagnostics.Ecarte++
				continue
			}
			principal := 0
			if d.Valeur("category") == "PRINCIPAL" {
				principal = 1
			}
			if _, err := im.tx.Exec(`INSERT INTO diagnostics (consultation_id, code, libelle, principal, ordre) VALUES (?, '', ?, ?, ?)`,
				id, libelle, principal, k+1); err != nil {
				return err
			}
			im.r.Diagnostics.Repris++
		}
	}
	return nil
}

// ---------- Examens ----------

// NoteNonRendu marque un examen demandé dans MedicoSoft mais jamais rendu.
// Il est enregistré comme demande close (statut « annule ») : il reste
// visible dans sa consultation sans entrer dans la file du laboratoire.
const NoteNonRendu = "Non rendu dans MedicoSoft"

// lireExamens reprend les examens rendus avec leur résultat, et ceux
// jamais rendus comme demandes closes (voir NoteNonRendu).
func (im *importeur) lireExamens() error {
	actes := map[string]Ligne{}
	for _, a := range im.s.Lignes("act") {
		actes[a.Valeur("id")] = a
	}
	familles := map[string]string{}
	for _, f := range im.s.Lignes("exam_category") {
		familles[f.Valeur("id")] = f.Valeur("label")
	}
	unites := map[string]string{}
	for _, u := range im.s.Lignes("unit") {
		unites[u.Valeur("id")] = u.Valeur("label")
	}
	demande, err := im.tx.Prepare(`INSERT INTO demandes_examens (consultation_id, patient_id, type, code, libelle, famille,
		demande_le, demande_par) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	defer demande.Close()
	analyse, err := im.tx.Prepare(`INSERT INTO analyses (demande_id, numero, etat, pris_le, pris_par, saisi_le, saisi_par,
		valide_le, valide_par, commentaire) VALUES (?, ?, 'valide', ?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	defer analyse.Close()

	nonRendu, err := im.tx.Prepare(`INSERT INTO demandes_examens (consultation_id, patient_id, type, code, libelle, famille,
		note, statut, demande_le, demande_par) VALUES (?, ?, ?, ?, ?, ?, ?, 'annule', ?, ?)`)
	if err != nil {
		return err
	}
	defer nonRendu.Close()

	c := &im.r.Examens
	nonRendus := 0
	for _, e := range im.s.Lignes("patient_exam") {
		if supprime(e) {
			continue
		}
		c.Total++
		if _, deja, err := im.dejaRepris("patient_exam", e.Valeur("id")); err != nil {
			return err
		} else if deja {
			c.Deja++
			continue
		}
		consultation, ok1 := im.consultations[e.Valeur("consultation_id")]
		patientID, ok2 := im.patients[e.Valeur("patient_id")]
		demandeLe := heure(e.Valeur("date_create"))
		if !ok1 || !ok2 || demandeLe == "" {
			c.Ecarte++
			continue
		}
		acte := actes[e.Valeur("act_id")]
		libelle := acte.Valeur("label")
		if libelle == "" {
			libelle = "Examen"
		}
		genre, lettre := "labo", "L"
		if e.Valeur("is_imagery") == "1" {
			genre, lettre = "imagerie", "I"
		}
		statut := e.Valeur("status")
		rendu := texte(e.Valeur("protocol")) != "" &&
			(statut == "PROTOCOLE VALIDE" || statut == "ATTENTE DE VALIDATION PROTOCOLE")
		if !rendu {
			// Demandé mais jamais rendu dans MedicoSoft : gardé dans la
			// consultation, hors de la file du laboratoire et de la caisse.
			res, err := nonRendu.Exec(consultation, patientID, genre, acte.Valeur("number"), libelle,
				familles[acte.Valeur("exam_category_id")], NoteNonRendu, demandeLe, im.nom(e.Valeur("user_create_id")))
			if err != nil {
				return err
			}
			id, _ := res.LastInsertId()
			if err := im.noter("patient_exam", e.Valeur("id"), id); err != nil {
				return err
			}
			c.Repris++
			nonRendus++
			continue
		}
		res, err := demande.Exec(consultation, patientID, genre, acte.Valeur("number"), libelle,
			familles[acte.Valeur("exam_category_id")], demandeLe, im.nom(e.Valeur("user_create_id")))
		if err != nil {
			return err
		}
		demandeID, _ := res.LastInsertId()
		saisiLe := heure(e.Valeur("date_protocol"))
		if saisiLe == "" {
			saisiLe = demandeLe
		}
		prisLe := heure(e.Valeur("date_supported"))
		if prisLe == "" {
			prisLe = saisiLe
		}
		valideLe := heure(e.Valeur("date_protocol_validation"))
		validePar := e.Valeur("user_protocol_validation_id")
		if valideLe == "" {
			valideLe, validePar = saisiLe, e.Valeur("user_protocol_id")
		}
		numero := "MS-" + joindre("-", im.numerosConsult[e.Valeur("consultation_id")], lettre)
		resultat := texte(e.Valeur("protocol"))
		commentaire := ""
		if genre == "imagerie" {
			commentaire = resultat
		}
		res, err = analyse.Exec(demandeID, numero, prisLe, im.nom(e.Valeur("user_supported_id")), saisiLe,
			im.nom(e.Valeur("user_protocol_id")), valideLe, im.nom(validePar), commentaire)
		if err != nil {
			return err
		}
		analyseID, _ := res.LastInsertId()
		if genre == "labo" {
			if _, err := im.tx.Exec(`INSERT INTO resultats (analyse_id, parametre, valeur, unite, normale, ordre)
				VALUES (?, ?, ?, ?, ?, 1)`, analyseID, libelle, resultat, unites[acte.Valeur("unit_id")],
				acte.Valeur("normal_values")); err != nil {
				return err
			}
		}
		if err := im.noter("patient_exam", e.Valeur("id"), analyseID); err != nil {
			return err
		}
		c.Repris++
	}
	if nonRendus > 0 {
		im.r.Remarques = append(im.r.Remarques, fmt.Sprintf(
			"Dont %d examens demandés dans MedicoSoft mais jamais rendus : ils sont repris dans leur consultation, marqués « non rendus », sans entrer dans la file du laboratoire ni à la caisse.", nonRendus))
	}
	return nil
}

// ---------- Rendez-vous ----------

// lireRendezVous reprend tous les rendez-vous. Un rendez-vous passé est
// noté « arrivé » quand le patient a eu une consultation ce jour-là ;
// sinon il reste « prévu » (MedicoSoft ne dit pas s'il est venu).
func (im *importeur) lireRendezVous() error {
	c := &im.r.RendezVous
	passes, venus := 0, 0
	for _, a := range im.s.Lignes("appointment") {
		if supprime(a) {
			continue
		}
		c.Total++
		t, ok := lireHeure(a.Valeur("date_appointment"))
		patientID, okP := im.patients[a.Valeur("patient_id")]
		if !ok || !okP {
			c.Ecarte++
			continue
		}
		if _, deja, err := im.dejaRepris("appointment", a.Valeur("id")); err != nil {
			return err
		} else if deja {
			c.Deja++
			continue
		}
		statut := "prevu"
		if t.Before(im.quand) {
			passes++
			jour := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
			var n int
			if err := im.tx.QueryRow(`SELECT count(*) FROM consultations WHERE patient_id = ? AND commence_le >= ? AND commence_le < ?`,
				patientID, jour.UTC().Format(time.RFC3339), jour.AddDate(0, 0, 1).UTC().Format(time.RFC3339)).Scan(&n); err != nil {
				return err
			}
			if n > 0 {
				statut = "arrive"
				venus++
			}
		}
		medecin, err := im.compte(a.Valeur("doctor_id"))
		if err != nil {
			return err
		}
		cree := heure(a.Valeur("date_create"))
		if cree == "" {
			cree = im.quand.UTC().Format(time.RFC3339)
		}
		qui := im.nom(a.Valeur("user_create_id"))
		res, err := im.tx.Exec(`INSERT INTO rendez_vous (patient_id, debut, duree, medecin_id, motif, statut, cree_le, cree_par,
			modifie_le, modifie_par) VALUES (?, ?, 30, ?, ?, ?, ?, ?, ?, ?)`,
			patientID, t.Format("2006-01-02T15:04"), medecin, texte(a.Valeur("pattern")), statut, cree, qui, cree, qui)
		if err != nil {
			return err
		}
		id, _ := res.LastInsertId()
		if err := im.noter("appointment", a.Valeur("id"), id); err != nil {
			return err
		}
		c.Repris++
	}
	if passes > 0 {
		im.r.Remarques = append(im.r.Remarques, fmt.Sprintf("Dont %d rendez-vous déjà passés, gardés dans l'agenda : %d notés « arrivé » (consultation le même jour), les autres restent « prévu » car MedicoSoft ne dit pas si le patient est venu.", passes, venus))
	}
	return nil
}
