package tableur

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	dateISO      = regexp.MustCompile(`^(\d{4})[-/.](\d{1,2})[-/.](\d{1,2})(?:[ T].*)?$`)
	dateFrancais = regexp.MustCompile(`^(\d{1,2})[-/.](\d{1,2})[-/.](\d{2}|\d{4})(?: .*)?$`)
	moisNoms     = map[string]int{"janvier": 1, "janv": 1, "fevrier": 2, "fevr": 2, "fev": 2, "mars": 3, "avril": 4, "avr": 4,
		"mai": 5, "juin": 6, "juillet": 7, "juil": 7, "aout": 8, "septembre": 9, "sept": 9, "octobre": 10, "oct": 10,
		"novembre": 11, "nov": 11, "decembre": 12, "dec": 12}
)

// Date reconnaît une date écrite comme dans les registres des cliniques :
// 15/03/1990, 15-03-90, 1990-03-15, 15 mars 1990, ou un numéro de jour
// d'Excel. Le jour vient avant le mois. Elle renvoie AAAA-MM-JJ.
func Date(v string) (string, bool) {
	v = strings.TrimSpace(v)
	if v == "" {
		return "", false
	}
	if f, err := strconv.ParseFloat(v, 64); err == nil && !strings.ContainsAny(v, "/-") {
		if f >= 1800 && f <= 2300 {
			return "", false // une année seule, pas un jour d'Excel
		}
		return DateExcel(v)
	}
	var a, m, j int
	if p := dateISO.FindStringSubmatch(v); p != nil {
		a, _ = strconv.Atoi(p[1])
		m, _ = strconv.Atoi(p[2])
		j, _ = strconv.Atoi(p[3])
	} else if p := dateFrancais.FindStringSubmatch(v); p != nil {
		j, _ = strconv.Atoi(p[1])
		m, _ = strconv.Atoi(p[2])
		a, _ = strconv.Atoi(p[3])
		if len(p[3]) == 2 {
			// 90 → 1990, 05 → 2005 : une année à deux chiffres plus grande
			// que l'année en cours est au siècle précédent.
			if a > time.Now().Year()%100 {
				a += 1900
			} else {
				a += 2000
			}
		}
	} else {
		mots := strings.Fields(strings.NewReplacer("é", "e", "è", "e", "û", "u", ".", " ", "er ", " ").Replace(strings.ToLower(v)))
		if len(mots) != 3 {
			return "", false
		}
		j, _ = strconv.Atoi(mots[0])
		m = moisNoms[mots[1]]
		a, _ = strconv.Atoi(mots[2])
	}
	d := time.Date(a, time.Month(m), j, 0, 0, 0, 0, time.UTC)
	if a < 1850 || a > 2200 || d.Day() != j || int(d.Month()) != m {
		return "", false
	}
	return d.Format(time.DateOnly), true
}
