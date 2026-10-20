package patients

import (
	"database/sql"
	"fmt"
	"math"
	"strings"
	"time"
)

// Constantes est une prise de constantes vitales. Une valeur non mesurée
// est nil.
type Constantes struct {
	ID                 int64    `json:"id"`
	PriseLe            string   `json:"priseLe"`
	Temperature        *float64 `json:"temperature"`        // °C
	TensionSystolique  *float64 `json:"tensionSystolique"`  // mmHg
	TensionDiastolique *float64 `json:"tensionDiastolique"` // mmHg
	Pouls              *float64 `json:"pouls"`              // /min
	FrequenceResp      *float64 `json:"frequenceResp"`      // /min
	SpO2               *float64 `json:"spo2"`               // %
	Glycemie           *float64 `json:"glycemie"`           // g/L
	Poids              *float64 `json:"poids"`              // kg
	Taille             *float64 `json:"taille"`             // cm
	PerimetreCranien   *float64 `json:"perimetreCranien"`   // cm
	PerimetreAbdominal *float64 `json:"perimetreAbdominal"` // cm
	SaisiPar           string   `json:"saisiPar"`

	// Calculés, seulement si les valeurs nécessaires sont saisies.
	IMC *float64 `json:"imc"` // poids / taille², kg/m²
	PAM *float64 `json:"pam"` // pression artérielle moyenne, mmHg
	// Anomalies : pour chaque valeur hors des normes, « bas » ou « haut ».
	Anomalies map[string]string `json:"anomalies"`
}

// limite décrit les valeurs possibles d'une mesure (au-delà, c'est une
// faute de frappe) et, si elles sont connues, ses normes.
type limite struct {
	cle, libelle string
	min, max     float64 // valeurs possibles
	bas, haut    float64 // normes : bas = sous la norme, haut = au-dessus (0 = pas de norme)
	adulte       bool    // norme valable seulement pour un adulte
}

// Normes simples de l'adulte. Chez l'enfant, le pouls, la respiration,
// la tension et l'IMC ont d'autres normes : on ne les colore pas.
var limites = []limite{
	{"temperature", "La température", 30, 45, 36, 38, false},
	{"tensionSystolique", "La tension systolique", 40, 300, 90, 140, true},
	{"tensionDiastolique", "La tension diastolique", 20, 200, 60, 90, true},
	{"pouls", "Le pouls", 20, 250, 60, 100, true},
	{"frequenceResp", "La fréquence respiratoire", 4, 90, 12, 20, true},
	{"spo2", "La SpO₂", 50, 100, 95, 0, false},
	{"glycemie", "La glycémie", 0.2, 6, 0.7, 1.26, false},
	{"poids", "Le poids", 0.3, 350, 0, 0, false},
	{"taille", "La taille", 25, 250, 0, 0, false},
	{"perimetreCranien", "Le périmètre crânien", 20, 70, 0, 0, false},
	{"perimetreAbdominal", "Le périmètre abdominal", 20, 250, 0, 0, false},
	{"imc", "", 0, 0, 18.5, 30, true},
}

func (c *Constantes) valeurs() map[string]**float64 {
	return map[string]**float64{
		"temperature": &c.Temperature, "tensionSystolique": &c.TensionSystolique,
		"tensionDiastolique": &c.TensionDiastolique, "pouls": &c.Pouls, "frequenceResp": &c.FrequenceResp,
		"spo2": &c.SpO2, "glycemie": &c.Glycemie, "poids": &c.Poids, "taille": &c.Taille,
		"perimetreCranien": &c.PerimetreCranien, "perimetreAbdominal": &c.PerimetreAbdominal, "imc": &c.IMC,
	}
}

// verifier refuse les valeurs impossibles (fautes de frappe).
func (c *Constantes) verifier() error {
	v := c.valeurs()
	saisies := 0
	for _, l := range limites {
		if l.cle == "imc" {
			continue
		}
		p := *v[l.cle]
		if p == nil {
			continue
		}
		saisies++
		if math.IsNaN(*p) || *p < l.min || *p > l.max {
			return ErreurSaisie(fmt.Sprintf("%s doit être entre %s et %s : vérifiez la saisie.",
				l.libelle, nombre(l.min), nombre(l.max)))
		}
	}
	if saisies == 0 {
		return ErreurSaisie("Saisissez au moins une constante.")
	}
	if (c.TensionSystolique == nil) != (c.TensionDiastolique == nil) {
		return ErreurSaisie("Saisissez les deux chiffres de la tension (par exemple 120 et 80).")
	}
	if c.TensionSystolique != nil && *c.TensionDiastolique >= *c.TensionSystolique {
		return ErreurSaisie("La tension diastolique doit être plus basse que la systolique.")
	}
	return nil
}

// calculer remplit l'IMC, la PAM et les anomalies. age vaut -1 s'il est
// inconnu (on applique alors les normes de l'adulte).
func (c *Constantes) calculer(age int) {
	c.IMC, c.PAM = nil, nil
	if c.Poids != nil && c.Taille != nil {
		m := *c.Taille / 100
		imc := math.Round(*c.Poids/(m*m)*10) / 10
		c.IMC = &imc
	}
	if c.TensionSystolique != nil && c.TensionDiastolique != nil {
		pam := math.Round((*c.TensionSystolique + 2**c.TensionDiastolique) / 3)
		c.PAM = &pam
	}
	adulte := age < 0 || age >= 18
	c.Anomalies = map[string]string{}
	v := c.valeurs()
	for _, l := range limites {
		p := *v[l.cle]
		if p == nil || (l.adulte && !adulte) {
			continue
		}
		if l.bas != 0 && *p < l.bas {
			c.Anomalies[l.cle] = "bas"
		}
		if l.haut != 0 && *p >= l.haut {
			c.Anomalies[l.cle] = "haut"
		}
	}
}

// AjouterConstantes enregistre une prise de constantes, datée de maintenant.
func AjouterConstantes(db *sql.DB, patientID int64, c Constantes, auteur string) (*Constantes, error) {
	p, err := Lire(db, patientID)
	if err != nil {
		return nil, err
	}
	if err := c.verifier(); err != nil {
		return nil, err
	}
	c.PriseLe = horodatage(time.Now())
	c.SaisiPar = auteur
	res, err := db.Exec(`INSERT INTO constantes (patient_id, prise_le, temperature, tension_systolique,
		tension_diastolique, pouls, frequence_resp, spo2, glycemie, poids, taille, perimetre_cranien,
		perimetre_abdominal, saisi_par) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		patientID, c.PriseLe, c.Temperature, c.TensionSystolique, c.TensionDiastolique, c.Pouls, c.FrequenceResp,
		c.SpO2, c.Glycemie, c.Poids, c.Taille, c.PerimetreCranien, c.PerimetreAbdominal, auteur)
	if err != nil {
		return nil, err
	}
	c.ID, _ = res.LastInsertId()
	c.calculer(p.Age(time.Now()))
	return &c, nil
}

// HistoriqueConstantes renvoie les prises de constantes, de la plus
// ancienne à la plus récente (pour les courbes).
func HistoriqueConstantes(db *sql.DB, patientID int64, age int) ([]Constantes, error) {
	rows, err := db.Query(`SELECT id, prise_le, temperature, tension_systolique, tension_diastolique, pouls,
		frequence_resp, spo2, glycemie, poids, taille, perimetre_cranien, perimetre_abdominal, saisi_par
		FROM constantes WHERE patient_id = ? ORDER BY prise_le, id`, patientID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	res := []Constantes{}
	for rows.Next() {
		var c Constantes
		if err := rows.Scan(&c.ID, &c.PriseLe, &c.Temperature, &c.TensionSystolique, &c.TensionDiastolique,
			&c.Pouls, &c.FrequenceResp, &c.SpO2, &c.Glycemie, &c.Poids, &c.Taille, &c.PerimetreCranien,
			&c.PerimetreAbdominal, &c.SaisiPar); err != nil {
			return nil, err
		}
		c.calculer(age)
		res = append(res, c)
	}
	return res, rows.Err()
}

func nombre(f float64) string {
	if f == math.Trunc(f) {
		return fmt.Sprintf("%.0f", f)
	}
	return strings.Replace(fmt.Sprintf("%g", f), ".", ",", 1)
}
