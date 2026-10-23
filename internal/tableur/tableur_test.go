package tableur

import (
	"reflect"
	"testing"
)

func TestAllerRetour(t *testing.T) {
	lignes := [][]string{
		{"Nom", "Téléphone", "Date"},
		{"MBUYI & fils", "+243 810 000 000", "15/03/1990"},
		{"KABEYA", "", "<rien>"},
	}
	lu, err := Lire(Ecrire("Patients", lignes))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(lu, lignes) {
		t.Fatalf("lu %q", lu)
	}
}

func TestCSV(t *testing.T) {
	// Point-virgule (Excel français) et Windows-1252 : « é » = 0xE9.
	lu, err := Lire([]byte("Nom;Pr\xe9nom\r\nKABILA;Andr\xe9\r\n"))
	if err != nil {
		t.Fatal(err)
	}
	if lu[0][1] != "Prénom" || lu[1][1] != "André" {
		t.Fatalf("lu %q", lu)
	}
	lu, _ = Lire([]byte("\xEF\xBB\xBFa,b\n1,2\n"))
	if lu[0][0] != "a" || lu[1][1] != "2" {
		t.Fatalf("lu %q", lu)
	}
}

func TestDivers(t *testing.T) {
	if d, _ := DateExcel("32947"); d != "1990-03-15" {
		t.Fatal(d)
	}
	if nombre("8.1E8") != "810000000" || nombre("12.50") != "12.5" {
		t.Fatal(nombre("8.1E8"))
	}
	if c, _ := colonne("AB7"); c != 27 || nomColonne(27) != "AB" {
		t.Fatal(c)
	}
	if _, err := Lire([]byte{0xD0, 0xCF, 0x11, 0xE0, 0}); err == nil {
		t.Fatal("xls accepté")
	}
}

func TestDates(t *testing.T) {
	for v, attendu := range map[string]string{
		"15/03/1990": "1990-03-15", "5-3-90": "1990-03-05", "1990-03-15": "1990-03-15",
		"1990-03-15 00:00:00": "1990-03-15", "15 mars 1990": "1990-03-15", "1er août 2001": "2001-08-01",
		"32947": "1990-03-15", "31/02/1990": "", "1985": "", "inconnue": "",
	} {
		if d, _ := Date(v); d != attendu {
			t.Errorf("%q → %q, attendu %q", v, d, attendu)
		}
	}
}
