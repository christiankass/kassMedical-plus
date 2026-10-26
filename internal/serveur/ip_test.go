package serveur

import (
	"net/http/httptest"
	"testing"
)

func TestIPDerriereIIS(t *testing.T) {
	cas := []struct{ distante, transmise, attendue string }{
		{"41.243.10.5:52114", "", "41.243.10.5"},
		{"41.243.10.5:52114", "1.2.3.4", "41.243.10.5"}, // en-tête inventé par l'appareil : ignoré
		{"127.0.0.1:60000", "", "127.0.0.1"},
		{"127.0.0.1:60000", "41.243.10.5:52114", "41.243.10.5"},
		{"127.0.0.1:60000", "8.8.8.8, 41.243.10.5", "41.243.10.5"}, // seule la dernière vient d'IIS
		{"[::1]:60000", "[2001:db8::1]:52114", "2001:db8::1"},
		{"127.0.0.1:60000", "n'importe quoi", "127.0.0.1"},
	}
	for _, c := range cas {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = c.distante
		if c.transmise != "" {
			r.Header.Set("X-Forwarded-For", c.transmise)
		}
		if got := ip(r); got != c.attendue {
			t.Errorf("%s + %q : %q, attendu %q", c.distante, c.transmise, got, c.attendue)
		}
	}
}

func TestSansCodeDerriereIIS(t *testing.T) {
	s := &Serveur{Service: true}
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "127.0.0.1:60000"
	if !s.sansCode(r) {
		t.Fatal("le poste du serveur doit pouvoir installer sans code")
	}
	r.Header.Set("X-Forwarded-For", "41.243.10.5:52114")
	if s.sansCode(r) {
		t.Fatal("une demande venue d'internet par IIS ne doit pas installer sans code")
	}
}
