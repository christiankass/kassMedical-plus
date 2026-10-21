package synchro_test

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/christiankass/kassmedical-plus/internal/clinique"
	"github.com/christiankass/kassmedical-plus/internal/synchro"
)

// copieEnLigne imite le serveur en ligne : il recopie ce qu'il reçoit.
func copieEnLigne(t *testing.T, enLigne *clinique.Registre, suspendue *bool) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer essai.0123456789abcdefghijklmn" {
			http.Error(w, `{"erreur":"clé refusée"}`, http.StatusUnauthorized)
			return
		}
		p, err := synchro.LirePaquet(r, 64<<20)
		if err != nil {
			t.Error(err)
			http.Error(w, err.Error(), 400)
			return
		}
		c, err := enLigne.Copie(p.Clinique)
		if err == nil {
			err = synchro.Appliquer(r.Context(), c.DB, p)
		}
		if err != nil {
			t.Error(err)
			http.Error(w, err.Error(), 500)
			return
		}
		fmt.Fprintf(w, `{"recues":%d,"suspendue":%v,"motif":"essai"}`, len(p.Lignes), *suspendue)
	}))
}

// contenu renvoie toutes les lignes des tables synchronisées.
func contenu(t *testing.T, db *sql.DB) map[string][][]any {
	t.Helper()
	res := map[string][][]any{}
	tables, _ := db.Query(`SELECT name FROM sqlite_master WHERE type = 'table'`)
	var noms []string
	for tables.Next() {
		var n string
		tables.Scan(&n)
		if synchro.Synchronisee(n) {
			noms = append(noms, n)
		}
	}
	tables.Close()
	for _, n := range noms {
		rows, err := db.Query(`SELECT rowid, * FROM "` + n + `" ORDER BY rowid`)
		if err != nil {
			t.Fatal(err)
		}
		cols, _ := rows.Columns()
		for rows.Next() {
			v := make([]any, len(cols))
			p := make([]any, len(cols))
			for i := range v {
				p[i] = &v[i]
			}
			rows.Scan(p...)
			res[n] = append(res[n], v)
		}
		rows.Close()
	}
	return res
}

func TestSynchronisation(t *testing.T) {
	local, _ := clinique.NouveauRegistre(t.TempDir())
	local.Preparer = synchro.Preparer
	defer local.Fermer()
	enLigne, _ := clinique.NouveauRegistre(t.TempDir())
	defer enLigne.Fermer()
	suspendue := false
	srv := copieEnLigne(t, enLigne, &suspendue)
	defer srv.Close()

	c, err := local.Creer("essai", "Clinique d'essai")
	if err != nil {
		t.Fatal(err)
	}
	db := c.DB
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	// Des données existent avant la liaison.
	exec(`UPDATE clinique SET logo = ?`, []byte{0x89, 'P', 'N', 'G', 0, 1, 2})
	exec(`INSERT INTO utilisateurs (identifiant, nom_complet, role, mot_de_passe_hash, cree_le) VALUES ('medecin', 'Dr Kabeya', 'medecin', 'x', '2026-10-21')`)
	exec(`INSERT INTO journal_audit (horodatage, identifiant, action) VALUES ('2026-10-21', 'medecin', 'connexion')`)

	ctx := context.Background()
	schema := clinique.VersionSchema()
	envoyer := func() {
		t.Helper()
		if err := synchro.Envoyer(ctx, srv.Client(), db, "essai", schema); err != nil {
			t.Fatal(err)
		}
	}
	envoyer() // pas encore liée : rien ne part
	if _, err := enLigne.Ouvrir("essai"); err == nil {
		t.Fatal("rien ne devait partir avant la liaison")
	}

	if err := synchro.Lier(db, "autre", srv.URL, "essai.0123456789abcdefghijklmn"); err == nil {
		t.Fatal("clé d'une autre clinique acceptée")
	}
	if err := synchro.Lier(db, "essai", srv.URL, "essai.0123456789abcdefghijklmn"); err != nil {
		t.Fatal(err)
	}
	envoyer()
	copie, err := enLigne.Ouvrir("essai")
	if err != nil {
		t.Fatal(err)
	}
	if a, b := contenu(t, db), contenu(t, copie.DB); !reflect.DeepEqual(a, b) {
		t.Fatalf("copie différente :\n%v\n%v", a, b)
	}

	// Modifications, effacement, puis nouvel envoi.
	exec(`UPDATE utilisateurs SET nom_complet = 'Dr Kabeya Mulumba' WHERE identifiant = 'medecin'`)
	exec(`INSERT INTO utilisateurs (identifiant, nom_complet, role, mot_de_passe_hash, cree_le) VALUES ('accueil', 'Mme Ilunga', 'accueil', 'x', '2026-10-21')`)
	exec(`DELETE FROM utilisateurs WHERE identifiant = 'accueil'`)
	exec(`INSERT INTO journal_audit (horodatage, identifiant, action) VALUES ('2026-10-21', 'medecin', 'deconnexion')`)
	if e, _ := synchro.LireEtat(db); e.EnAttente == 0 {
		t.Fatal("des changements doivent attendre")
	}
	suspendue = true
	envoyer()
	if a, b := contenu(t, db), contenu(t, copie.DB); !reflect.DeepEqual(a, b) {
		t.Fatalf("copie différente après modification :\n%v\n%v", a, b)
	}
	e, err := synchro.LireEtat(db)
	if err != nil {
		t.Fatal(err)
	}
	if e.EnAttente != 0 || !e.Suspendue || e.Motif != "essai" || e.DerniereSynchro == "" || e.DerniereErreur != "" {
		t.Fatalf("état : %+v", e)
	}

	// Serveur injoignable : l'erreur est notée, les changements attendent.
	srv.Close()
	exec(`INSERT INTO journal_audit (horodatage, identifiant, action) VALUES ('2026-10-21', 'medecin', 'connexion')`)
	if err := synchro.Envoyer(ctx, http.DefaultClient, db, "essai", schema); err == nil {
		t.Fatal("erreur attendue")
	}
	if e, _ := synchro.LireEtat(db); e.EnAttente != 1 || e.DerniereErreur == "" {
		t.Fatalf("état hors ligne : %+v", e)
	}
}

// Beaucoup de lignes partent en plusieurs paquets, sans rien perdre.
func TestGrosEnvoi(t *testing.T) {
	local, _ := clinique.NouveauRegistre(t.TempDir())
	local.Preparer = synchro.Preparer
	defer local.Fermer()
	enLigne, _ := clinique.NouveauRegistre(t.TempDir())
	defer enLigne.Fermer()
	suspendue := false
	srv := copieEnLigne(t, enLigne, &suspendue)
	defer srv.Close()

	c, _ := local.Creer("essai", "Clinique d'essai")
	synchro.Lier(c.DB, "essai", srv.URL, "essai.0123456789abcdefghijklmn")
	for i := range 1234 {
		c.DB.Exec(`INSERT INTO journal_audit (horodatage, identifiant, action, details) VALUES ('2026-10-21', 'medecin', 'connexion', ?)`,
			fmt.Sprint(i))
	}
	if err := synchro.Envoyer(context.Background(), srv.Client(), c.DB, "essai", clinique.VersionSchema()); err != nil {
		t.Fatal(err)
	}
	copie, _ := enLigne.Ouvrir("essai")
	var n int
	copie.DB.QueryRow(`SELECT count(*) FROM journal_audit`).Scan(&n)
	if n != 1234 {
		t.Fatalf("%d lignes reçues", n)
	}
}
