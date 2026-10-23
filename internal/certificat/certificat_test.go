package certificat

import "testing"

func TestMaisonEstGarde(t *testing.T) {
	dir := t.TempDir()
	_, e1, err := Maison(dir)
	if err != nil || len(e1) != 32 {
		t.Fatalf("%q %v", e1, err)
	}
	_, e2, err := Maison(dir)
	if err != nil || e2 != e1 {
		t.Fatalf("le certificat a changé : %q %q %v", e1, e2, err)
	}
}
