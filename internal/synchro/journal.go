// Package synchro envoie les données de chaque clinique vers le serveur
// en ligne de kassMedical+.
//
// La règle, choisie par christian le 21/10/2026 : seule la clinique
// modifie ses données. Le serveur en ligne en garde une copie, qu'il ne
// modifie jamais lui-même : il ne peut donc pas y avoir de conflit.
//
// Côté clinique, des déclencheurs SQLite notent dans synchro_journal
// chaque ligne ajoutée, modifiée ou effacée. Quand internet est là, on
// envoie l'état actuel de ces lignes par paquets ; le serveur en ligne
// les recopie dans sa base de la clinique, puis on efface du journal ce
// qui a été reçu. Sans internet, le journal attend simplement.
package synchro

import (
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
)

// exclues sont les tables qui ne partent jamais : les sessions (jetons
// de connexion et essais des patients, propres à chaque serveur), le
// compte de paiement (son jeton est un secret), les demandes de
// paiement faites sur le serveur en ligne et la synchronisation elle-même.
var exclues = map[string]bool{
	"sessions":            true,
	"sessions_patients":   true,
	"connexions_patients": true,
	"synchro_journal":     true,
	"synchro_etat":        true,
	"partage_sites":       true,
	"partage_lignes":      true,
	"groupe_journal":      true,
	"fusion_en_cours":     true,
	"paiement_compte":     true,
	"demandes_en_ligne":   true,
}

// Synchronisee dit si la table est recopiée sur le serveur en ligne.
func Synchronisee(table string) bool {
	return !exclues[table] && !strings.HasPrefix(table, "sqlite_")
}

// tables renvoie les tables synchronisées de la base.
func tables(q interface {
	Query(string, ...any) (*sql.Rows, error)
}) ([]string, error) {
	rows, err := q.Query(`SELECT name FROM sqlite_master WHERE type = 'table' ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var l []string
	for rows.Next() {
		var nom string
		if err := rows.Scan(&nom); err != nil {
			return nil, err
		}
		if Synchronisee(nom) {
			l = append(l, nom)
		}
	}
	return l, rows.Err()
}

func guillemets(nom string) string { return `"` + strings.ReplaceAll(nom, `"`, `""`) + `"` }

// Preparer pose les déclencheurs qui notent chaque changement dans
// synchro_journal. Il est appelé à chaque ouverture d'une base de
// clinique, sur le serveur de la clinique : une table ajoutée par une
// nouvelle version reçoit ainsi ses déclencheurs.
func Preparer(db *sql.DB) error {
	l, err := tables(db)
	if err != nil {
		return err
	}
	for _, t := range l {
		for _, d := range []struct{ quand, ligne string }{
			{"INSERT", "NEW.rowid"}, {"UPDATE", "NEW.rowid"}, {"DELETE", "OLD.rowid"},
		} {
			nom := guillemets("synchro_" + t + "_" + strings.ToLower(d.quand))
			_, err := db.Exec(fmt.Sprintf(
				`CREATE TRIGGER IF NOT EXISTS %s AFTER %s ON %s BEGIN INSERT INTO synchro_journal (tableau, ligne) VALUES ('%s', %s); END`,
				nom, d.quand, guillemets(t), strings.ReplaceAll(t, "'", "''"), d.ligne))
			if err != nil {
				return fmt.Errorf("déclencheur de synchronisation sur %s : %w", t, err)
			}
		}
	}
	return nil
}

// Ligne est l'état d'une ligne de table à recopier. Sans colonnes, la
// ligne a été effacée.
type Ligne struct {
	Table    string   `json:"t"`
	ID       int64    `json:"r"` // rowid
	Colonnes []string `json:"c,omitempty"`
	Valeurs  []Valeur `json:"v,omitempty"`
}

// Valeur est une valeur SQLite : nil, entier, réel, texte ou octets.
type Valeur struct{ V any }

// Les octets sont écrits {"b": "<base64>"} ; les entiers restent exacts.
func (v Valeur) MarshalJSON() ([]byte, error) {
	if b, ok := v.V.([]byte); ok {
		return json.Marshal(map[string]string{"b": base64.StdEncoding.EncodeToString(b)})
	}
	return json.Marshal(v.V)
}

func (v *Valeur) UnmarshalJSON(data []byte) error {
	d := json.NewDecoder(strings.NewReader(string(data)))
	d.UseNumber()
	var x any
	if err := d.Decode(&x); err != nil {
		return err
	}
	switch t := x.(type) {
	case json.Number:
		if n, err := t.Int64(); err == nil {
			v.V = n
		} else if f, err := t.Float64(); err == nil {
			v.V = f
		} else {
			return err
		}
	case map[string]any:
		s, _ := t["b"].(string)
		b, err := base64.StdEncoding.DecodeString(s)
		if err != nil {
			return fmt.Errorf("octets illisibles : %w", err)
		}
		v.V = b
	case string, nil:
		v.V = t
	case bool:
		v.V = t
	default:
		return fmt.Errorf("valeur inattendue : %s", data)
	}
	return nil
}

// Paquet est ce que la clinique envoie au serveur en ligne.
type Paquet struct {
	Clinique string  `json:"clinique"`
	Schema   int     `json:"schema"` // version du schéma de la base
	Lignes   []Ligne `json:"lignes"`
	// EnAttente est le nombre de lignes qui restent à envoyer après ce
	// paquet (pour l'affichage du serveur en ligne).
	EnAttente int `json:"enAttente"`
}

// Reponse est ce que le serveur en ligne répond.
type Reponse struct {
	Recues    int    `json:"recues"`
	Suspendue bool   `json:"suspendue"`
	Motif     string `json:"motif"`
	// Abonnement est l'état de l'abonnement de la clinique (prix, date de
	// fin…), gardé tel quel dans synchro_etat (V2, étape 4).
	Abonnement json.RawMessage `json:"abonnement,omitempty"`
}

// TailleMax est la taille approximative maximale d'un paquet, pour que
// les envois restent courts sur une connexion lente.
const TailleMax = 4 << 20

// LignesMax est le nombre maximal de lignes d'un paquet.
const LignesMax = 500

// Preparation est un paquet prêt à partir, et de quoi effacer du journal
// ce qu'il contient une fois reçu.
type Preparation struct {
	Paquet  Paquet
	dernier int64 // plus grand id du journal couvert par le paquet
}

// Vide dit s'il n'y a rien à envoyer.
func (p *Preparation) Vide() bool { return len(p.Paquet.Lignes) == 0 }

// ToutNoter met dans le journal toutes les lignes de toutes les tables :
// c'est le premier envoi d'une clinique qui avait déjà des données.
func ToutNoter(db *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var tout bool
	if err := tx.QueryRow(`SELECT tout_envoyer FROM synchro_etat WHERE id = 1`).Scan(&tout); err != nil || !tout {
		return err
	}
	l, err := tables(tx)
	if err != nil {
		return err
	}
	for _, t := range l {
		if _, err := tx.Exec(fmt.Sprintf(`INSERT INTO synchro_journal (tableau, ligne) SELECT '%s', rowid FROM %s`,
			strings.ReplaceAll(t, "'", "''"), guillemets(t))); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`UPDATE synchro_etat SET tout_envoyer = 0 WHERE id = 1`); err != nil {
		return err
	}
	return tx.Commit()
}

// EnAttente compte les lignes qui attendent d'être envoyées.
func EnAttente(db *sql.DB) (int, error) {
	var n int
	err := db.QueryRow(`SELECT count(*) FROM (SELECT 1 FROM synchro_journal GROUP BY tableau, ligne)`).Scan(&n)
	return n, err
}

// Preparer un paquet : l'état actuel des lignes les plus anciennement
// modifiées du journal. Une ligne modifiée plusieurs fois ne part qu'une
// fois, dans son dernier état.
func PreparerPaquet(db *sql.DB, code string, schema int) (*Preparation, error) {
	rows, err := db.Query(`SELECT tableau, ligne, max(id) AS m FROM synchro_journal
		GROUP BY tableau, ligne ORDER BY m LIMIT ?`, LignesMax)
	if err != nil {
		return nil, err
	}
	type entree struct {
		table string
		ligne int64
		m     int64 // dernière note de la ligne dans le journal
	}
	var entrees []entree
	for rows.Next() {
		var e entree
		if err := rows.Scan(&e.table, &e.ligne, &e.m); err != nil {
			rows.Close()
			return nil, err
		}
		entrees = append(entrees, e)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// Les entrées sont rangées par dernière note : en effaçant ensuite
	// les notes jusqu'à celle de la dernière ligne envoyée, on efface
	// tout ce qui la précède, y compris les anciennes notes des lignes
	// pas encore envoyées, dont la dernière note reste.
	p := &Preparation{Paquet: Paquet{Clinique: code, Schema: schema, Lignes: []Ligne{}}}
	taille := 0
	for _, e := range entrees {
		l, n, err := lireLigne(db, e.table, e.ligne)
		if err != nil {
			return nil, err
		}
		// On s'arrête avant de dépasser la taille maximale (une ligne
		// énorme part quand même, seule).
		if taille+n > TailleMax && len(p.Paquet.Lignes) > 0 {
			break
		}
		taille += n
		p.Paquet.Lignes = append(p.Paquet.Lignes, l)
		p.dernier = e.m
	}
	return p, nil
}

// lireLigne lit l'état actuel d'une ligne, et sa taille approximative.
func lireLigne(db *sql.DB, table string, id int64) (Ligne, int, error) {
	l := Ligne{Table: table, ID: id}
	rows, err := db.Query(fmt.Sprintf(`SELECT * FROM %s WHERE rowid = ?`, guillemets(table)), id)
	if err != nil {
		// Table disparue : rien à envoyer pour elle.
		if strings.Contains(err.Error(), "no such table") {
			return l, 0, nil
		}
		return l, 0, err
	}
	defer rows.Close()
	if !rows.Next() {
		return l, 32, rows.Err() // ligne effacée
	}
	cols, err := rows.Columns()
	if err != nil {
		return l, 0, err
	}
	brut := make([]any, len(cols))
	ptrs := make([]any, len(cols))
	for i := range brut {
		ptrs[i] = &brut[i]
	}
	if err := rows.Scan(ptrs...); err != nil {
		return l, 0, err
	}
	taille := 32
	l.Colonnes = cols
	l.Valeurs = make([]Valeur, len(cols))
	for i, v := range brut {
		switch t := v.(type) {
		case []byte:
			b := make([]byte, len(t))
			copy(b, t)
			v = b
			taille += len(t) * 4 / 3
		case string:
			taille += len(t)
		default:
			taille += 8
		}
		taille += len(cols[i])
		l.Valeurs[i] = Valeur{v}
	}
	return l, taille, nil
}

// Recue efface du journal ce que le paquet contenait, une fois que le
// serveur en ligne l'a bien reçu. Les changements faits pendant l'envoi
// ont un id plus grand : ils restent et partiront au prochain envoi.
func (p *Preparation) Recue(db *sql.DB) error {
	_, err := db.Exec(`DELETE FROM synchro_journal WHERE id <= ?`, p.dernier)
	return err
}
