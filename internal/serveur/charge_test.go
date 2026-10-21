//go:build charge

// Test de charge : simule plusieurs postes de travail (accueil, médecins,
// infirmiers) qui utilisent le serveur en même temps, puis affiche les
// temps de réponse et les erreurs.
//
//	go test -tags charge -run TestCharge -v -timeout 30m ./internal/serveur
//
// Réglages (variables d'environnement) :
//
//	KM_POSTES    nombre de postes simultanés (30)
//	KM_DUREE     durée de la simulation (60s)
//	KM_PAUSE     pause maximale entre deux actions d'un poste (2s ; 0 = sans pause)
//	KM_PATIENTS  nombre de dossiers déjà présents dans la base (10000)
package serveur

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"net/http/cookiejar"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/christiankass/kassmedical-plus/internal/auth"
	"github.com/christiankass/kassmedical-plus/internal/demo"
	"github.com/christiankass/kassmedical-plus/internal/patients"
	"github.com/christiankass/kassmedical-plus/internal/roles"
)

var (
	nomsCharge    = []string{"Mbuyi", "Kabila", "Tshisekedi", "Lukusa", "Ilunga", "Kasongo", "Mukendi", "Ngoy", "Kalala", "Mutombo", "Banza", "Kyungu"}
	prenomsCharge = []string{"Joséphine", "Jean", "Marie", "Patrick", "Grâce", "Didier", "Esther", "Fabrice", "Rachel", "Olivier"}
)

func reglage(nom string, defaut int) int {
	if v, err := strconv.Atoi(os.Getenv(nom)); err == nil {
		return v
	}
	return defaut
}

func reglageDuree(nom string, defaut time.Duration) time.Duration {
	if v, err := time.ParseDuration(os.Getenv(nom)); err == nil {
		return v
	}
	return defaut
}

// mesures regroupe les temps de réponse par action.
type mesures struct {
	mu      sync.Mutex
	durees  map[string][]time.Duration
	erreurs map[string]int // erreurs techniques (5xx, réseau)
	refus   map[string]int // réponses 4xx inattendues
	exemple map[string]string
}

func (m *mesures) noter(action string, d time.Duration, statut int, corps string, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.durees[action] = append(m.durees[action], d)
	switch {
	case err != nil || statut >= 500:
		m.erreurs[action]++
		if _, ok := m.exemple[action]; !ok {
			if err != nil {
				corps = err.Error()
			}
			m.exemple[action] = fmt.Sprintf("%d %s", statut, strings.TrimSpace(corps))
		}
	case statut >= 400:
		m.refus[action]++
		if _, ok := m.exemple[action]; !ok {
			m.exemple[action] = fmt.Sprintf("%d %s", statut, strings.TrimSpace(corps))
		}
	}
}

// poste est un ordinateur de la clinique, avec la session d'un employé.
type poste struct {
	url string
	c   *http.Client
	m   *mesures
	rnd *rand.Rand
}

func (p *poste) appel(action, methode, chemin string, corps any, rep any) int {
	var b io.Reader
	if corps != nil {
		j, _ := json.Marshal(corps)
		b = bytes.NewReader(j)
	}
	req, _ := http.NewRequest(methode, p.url+chemin, b)
	req.Header.Set("Content-Type", "application/json")
	debut := time.Now()
	r, err := p.c.Do(req)
	if err != nil {
		p.m.noter(action, time.Since(debut), 0, "", err)
		return 0
	}
	donnees, _ := io.ReadAll(r.Body)
	r.Body.Close()
	p.m.noter(action, time.Since(debut), r.StatusCode, string(donnees), nil)
	if rep != nil && r.StatusCode < 300 {
		json.Unmarshal(donnees, rep)
	}
	return r.StatusCode
}

func (p *poste) nomAuHasard() string { return nomsCharge[p.rnd.Intn(len(nomsCharge))] }

func (p *poste) identiteAuHasard() map[string]any {
	return map[string]any{
		"nom": p.nomAuHasard(), "prenom": prenomsCharge[p.rnd.Intn(len(prenomsCharge))],
		"postNom": fmt.Sprintf("Charge%d", p.rnd.Int63()), "sexe": []string{"F", "M"}[p.rnd.Intn(2)],
		"dateNaissance": fmt.Sprintf("%d-0%d-1%d", 1950+p.rnd.Intn(70), 1+p.rnd.Intn(9), p.rnd.Intn(9)),
		"telephone1":    fmt.Sprintf("+243 81 %07d", p.rnd.Intn(10000000)), "ville": "Kinshasa",
	}
}

// accueil : cherche un patient, en crée parfois un, l'inscrit dans la file
// d'un médecin et regarde la file et l'agenda.
func (p *poste) accueil(medecins []int64) {
	var trouves []struct {
		ID int64 `json:"id"`
	}
	p.appel("recherche patient", "GET", "/api/patients?q="+p.nomAuHasard(), nil, &trouves)
	var id int64
	if len(trouves) == 0 || p.rnd.Intn(3) == 0 {
		var cree struct {
			ID int64 `json:"id"`
		}
		p.appel("création patient", "POST", "/api/patients", p.identiteAuHasard(), &cree)
		id = cree.ID
	} else {
		id = trouves[p.rnd.Intn(len(trouves))].ID
		p.appel("lecture dossier", "GET", "/api/patients/"+itoa(id), nil, nil)
	}
	if id != 0 {
		// 400 attendu si le patient est déjà dans la file : ce n'est pas une erreur.
		var b io.Reader
		j, _ := json.Marshal(map[string]any{"patientId": id, "medecinId": medecins[p.rnd.Intn(len(medecins))], "motif": "Fièvre"})
		b = bytes.NewReader(j)
		req, _ := http.NewRequest("POST", p.url+"/api/accueil/file", b)
		req.Header.Set("Content-Type", "application/json")
		debut := time.Now()
		r, err := p.c.Do(req)
		st, corps := 0, ""
		if err == nil {
			d, _ := io.ReadAll(r.Body)
			r.Body.Close()
			st, corps = r.StatusCode, string(d)
			if st == http.StatusBadRequest && strings.Contains(corps, "déjà dans la file") {
				st = http.StatusOK
			}
		}
		p.m.noter("inscription file", time.Since(debut), st, corps, err)
	}
	p.appel("lecture file", "GET", "/api/accueil/file", nil, nil)
	if p.rnd.Intn(3) == 0 {
		p.appel("lecture agenda", "GET", "/api/accueil/agenda", nil, nil)
	}
}

// medecin : ouvre le tableau, prend le patient suivant et mène la
// consultation jusqu'à la clôture.
func (p *poste) medecin(pause func()) {
	var tab struct {
		AVoir []struct {
			ID      int64 `json:"id"`
			Patient struct {
				ID int64 `json:"id"`
			} `json:"patient"`
		} `json:"aVoir"`
	}
	p.appel("tableau médecin", "GET", "/api/consultations", nil, &tab)
	if len(tab.AVoir) == 0 {
		return
	}
	suivant := tab.AVoir[0]
	var c struct {
		ID int64 `json:"id"`
	}
	st := p.appel("ouverture consultation", "POST", "/api/consultations",
		map[string]any{"patientId": suivant.Patient.ID, "passageId": suivant.ID}, &c)
	if st >= 300 || c.ID == 0 {
		return
	}
	u := "/api/consultations/" + itoa(c.ID)
	p.appel("lecture dossier", "GET", "/api/patients/"+itoa(suivant.Patient.ID), nil, nil)
	pause()
	p.appel("lecture consultation", "GET", u, nil, nil)
	p.appel("écriture consultation", "PUT", u, map[string]string{
		"plainte": "Fièvre depuis 3 jours", "examenPhysique": "T° 38,5, abdomen souple", "conduite": "Goutte épaisse"}, nil)
	pause()
	p.appel("recherche CIM-10", "GET", "/api/consultations/cim10?q=B5", nil, nil)
	p.appel("diagnostics", "PUT", u+"/diagnostics", []map[string]any{{"code": "B54"}}, nil)
	if p.rnd.Intn(2) == 0 {
		p.appel("demande examen", "POST", u+"/examens", map[string]any{"type": "imagerie", "code": "RX-THORAX"}, nil)
	}
	pause()
	p.appel("clôture consultation", "POST", u+"/cloture", map[string]bool{"sortir": true}, nil)
}

// infirmier : retrouve un patient, ouvre son dossier et saisit ses constantes.
func (p *poste) infirmier() {
	var trouves []struct {
		ID int64 `json:"id"`
	}
	p.appel("recherche patient", "GET", "/api/patients?q="+p.nomAuHasard(), nil, &trouves)
	if len(trouves) == 0 {
		return
	}
	id := trouves[p.rnd.Intn(len(trouves))].ID
	p.appel("lecture dossier", "GET", "/api/patients/"+itoa(id), nil, nil)
	p.appel("saisie constantes", "POST", "/api/patients/"+itoa(id)+"/constantes", map[string]any{
		"temperature": 37 + p.rnd.Float64()*2, "poids": 50 + p.rnd.Intn(40)}, nil)
}

func centile(d []time.Duration, q float64) time.Duration {
	if len(d) == 0 {
		return 0
	}
	i := int(float64(len(d)-1) * q)
	return d[i]
}

func ms(d time.Duration) string { return fmt.Sprintf("%.1f ms", float64(d.Microseconds())/1000) }

func TestCharge(t *testing.T) {
	nbPostes := reglage("KM_POSTES", 30)
	duree := reglageDuree("KM_DUREE", 60*time.Second)
	pauseMax := reglageDuree("KM_PAUSE", 2*time.Second)
	nbPatients := reglage("KM_PATIENTS", 10000)

	srv, reg := preparer(t)
	c, err := reg.Ouvrir(demo.Code)
	if err != nil {
		t.Fatal(err)
	}

	// Une base déjà remplie, comme dans une clinique en service.
	debut := time.Now()
	rnd := rand.New(rand.NewSource(1))
	for i := 0; i < nbPatients; i++ {
		_, err := patients.Creer(c.DB, patients.Identite{
			Nom: nomsCharge[rnd.Intn(len(nomsCharge))], Prenom: prenomsCharge[rnd.Intn(len(prenomsCharge))],
			PostNom: fmt.Sprintf("Ancien%d", i), Sexe: "F", Telephone1: fmt.Sprintf("+243 99 %07d", i), Ville: "Kinshasa",
		}, "systeme", true)
		if err != nil {
			t.Fatal(err)
		}
	}
	t.Logf("%d dossiers patients créés en %s", nbPatients, time.Since(debut).Round(time.Second))

	// Répartition des postes : 30 % accueil, 40 % médecins, 30 % infirmiers.
	type employe struct {
		role        roles.Role
		identifiant string
	}
	var employes []employe
	var medecins []int64
	for i := 0; i < nbPostes; i++ {
		role := roles.Infirmier
		switch {
		case i%10 < 3:
			role = roles.Accueil
		case i%10 < 7:
			role = roles.Medecin
		}
		ident := fmt.Sprintf("poste%02d", i)
		id, err := auth.CreerUtilisateur(c.DB, ident, "Poste "+strconv.Itoa(i), role, demo.MotDePasse)
		if err != nil {
			t.Fatal(err)
		}
		if role == roles.Medecin {
			medecins = append(medecins, id)
		}
		employes = append(employes, employe{role, ident})
	}

	m := &mesures{durees: map[string][]time.Duration{}, erreurs: map[string]int{}, refus: map[string]int{}, exemple: map[string]string{}}
	postes := make([]*poste, nbPostes)
	for i, e := range employes {
		jar, _ := cookiejar.New(nil)
		p := &poste{url: srv.URL, c: &http.Client{Jar: jar, Timeout: 30 * time.Second}, m: m, rnd: rand.New(rand.NewSource(int64(i) + 100))}
		postes[i] = p
		_ = e
	}

	// Tous les employés se connectent en même temps (arrivée du matin).
	var wg sync.WaitGroup
	for i, p := range postes {
		wg.Add(1)
		go func(p *poste, ident string) {
			defer wg.Done()
			p.appel("connexion", "POST", "/api/connexion",
				map[string]string{"clinique": demo.Code, "identifiant": ident, "motDePasse": demo.MotDePasse}, nil)
		}(p, employes[i].identifiant)
	}
	wg.Wait()

	fin := time.Now().Add(duree)
	debut = time.Now()
	for i, p := range postes {
		wg.Add(1)
		go func(p *poste, role roles.Role) {
			defer wg.Done()
			pause := func() {
				if pauseMax > 0 {
					time.Sleep(time.Duration(p.rnd.Int63n(int64(pauseMax))))
				}
			}
			for time.Now().Before(fin) {
				switch role {
				case roles.Accueil:
					p.accueil(medecins)
				case roles.Medecin:
					p.medecin(pause)
				default:
					p.infirmier()
				}
				pause()
				if role == roles.Medecin && pauseMax == 0 {
					time.Sleep(10 * time.Millisecond) // évite de tourner à vide quand la file est vide
				}
			}
		}(p, employes[i].role)
	}
	wg.Wait()
	ecoule := time.Since(debut)

	// Rapport
	var actions []string
	total, totalErreurs, totalRefus := 0, 0, 0
	var toutes []time.Duration
	for a, d := range m.durees {
		actions = append(actions, a)
		sort.Slice(d, func(i, j int) bool { return d[i] < d[j] })
		total += len(d)
		totalErreurs += m.erreurs[a]
		totalRefus += m.refus[a]
		toutes = append(toutes, d...)
	}
	sort.Strings(actions)
	sort.Slice(toutes, func(i, j int) bool { return toutes[i] < toutes[j] })
	var sb strings.Builder
	fmt.Fprintf(&sb, "\n%d postes, %s, pause max %s, %d patients en base\n", nbPostes, duree, pauseMax, nbPatients)
	fmt.Fprintf(&sb, "%-24s %7s %10s %10s %10s %8s %6s\n", "action", "nombre", "médiane", "p95", "max", "erreurs", "refus")
	for _, a := range actions {
		d := m.durees[a]
		fmt.Fprintf(&sb, "%-24s %7d %10s %10s %10s %8d %6d\n", a, len(d), ms(centile(d, .5)), ms(centile(d, .95)), ms(d[len(d)-1]), m.erreurs[a], m.refus[a])
	}
	fmt.Fprintf(&sb, "%-24s %7d %10s %10s %10s %8d %6d\n", "TOTAL", total, ms(centile(toutes, .5)), ms(centile(toutes, .95)), ms(toutes[len(toutes)-1]), totalErreurs, totalRefus)
	fmt.Fprintf(&sb, "débit : %.0f requêtes/seconde\n", float64(total)/ecoule.Seconds())
	for _, a := range actions {
		if e, ok := m.exemple[a]; ok {
			fmt.Fprintf(&sb, "exemple d'échec « %s » : %s\n", a, e)
		}
	}
	t.Log(sb.String())
	if totalErreurs > 0 {
		t.Errorf("%d erreurs techniques", totalErreurs)
	}
}
