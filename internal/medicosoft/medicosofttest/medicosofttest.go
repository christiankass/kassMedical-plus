// Paquet medicosofttest fabrique des sauvegardes MedicoSoft (.psc) pour
// les tests.
package medicosofttest

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
)

// Table est une table d'une sauvegarde fabriquée pour les tests ;
// une valeur "\x00" vaut NULL.
type Table struct {
	Nom    string
	Cols   []string
	Lignes [][]string
}

const Nul = "\x00"

// Fabriquer écrit une sauvegarde .psc comme Navicat (voir medicosoft.Lire).
func Fabriquer(tables []Table) []byte {
	le := func(b *bytes.Buffer, v int) { binary.Write(b, binary.LittleEndian, uint32(v)) }
	// Données de chaque table, et leur position.
	var fiches bytes.Buffer
	var fichesT [][]byte
	for _, t := range tables {
		var f bytes.Buffer
		nom := make([]byte, 192)
		copy(nom, t.Nom)
		f.Write(nom)
		le(&f, len(t.Lignes))
		le(&f, 0)
		le(&f, 0) // position, remplie plus bas
		le(&f, 0)
		le(&f, len(t.Cols))
		f.Write(make([]byte, 516-f.Len()))
		f.WriteString("CREATE TABLE `" + t.Nom + "` (\n")
		for _, c := range t.Cols {
			f.WriteString("  `" + c + "` varchar(255) DEFAULT NULL,\n")
		}
		f.WriteString("  PRIMARY KEY (`id`)\n) ENGINE=InnoDB\x00")
		fichesT = append(fichesT, f.Bytes())
	}
	blocs := 2 * (4 + 512)
	tailleSchema := 516 + blocs
	for _, f := range fichesT {
		tailleSchema += 4 + len(f)
	}
	debut := 512 + 4 + tailleSchema
	var donnees bytes.Buffer
	for k, t := range tables {
		binary.LittleEndian.PutUint32(fichesT[k][200:], uint32(debut+donnees.Len()))
		for _, l := range t.Lignes {
			for _, v := range l {
				if v == Nul {
					le(&donnees, -1)
					continue
				}
				le(&donnees, len(v))
				donnees.WriteString(v)
			}
		}
	}
	for _, f := range fichesT {
		le(&fiches, len(f))
		fiches.Write(f)
	}
	var d bytes.Buffer
	entete := make([]byte, 512)
	copy(entete[40:], "utf8mb4")
	copy(entete[150:], "medicosoft-test")
	d.Write(entete)
	le(&d, tailleSchema)
	nom := make([]byte, 192)
	copy(nom, "dummy")
	d.Write(nom)
	le(&d, len(tables))
	d.Write(make([]byte, 516-192-4))
	for i := 0; i < 2; i++ {
		le(&d, 512)
		d.Write(bytes.Repeat([]byte(" "), 512))
	}
	d.Write(fiches.Bytes())
	d.Write(donnees.Bytes())
	var z bytes.Buffer
	w := zlib.NewWriter(&z)
	w.Write(d.Bytes())
	w.Close()
	return z.Bytes()
}

// Exemple est une petite sauvegarde : patients (dont un en double), consultations,
// constantes, examens, rendez-vous (passé et à rdvFutur).
func Exemple(rdvFutur string) []Table {
	return []Table{
		{"fosa", []string{"id", "denomination"}, [][]string{{"AA3", "CLINIQUE DE TEST"}}},
		{"user", []string{"id", "username", "login", "user_type_id"}, [][]string{
			{"U1", "Prof Mukendi", "mukendi", "DOCTOR"},
			{"U2", "Infirmière Ilunga", "ilunga", "INFIRMIER"},
		}},
		{"pcode", []string{"id", "parent_id", "label"}, [][]string{{"V1", Nul, "Kinshasa"}, {"C1", "V1", "Lemba"}}},
		{"profession", []string{"id", "label"}, [][]string{{"P1", "Enseignant"}}},
		{"patient", []string{"id", "ipp", "name", "last_name", "first_name", "sex", "date_birth", "phone", "civil_state",
			"pcode_id", "profession_id", "fonctions", "is_deleted", "date_create", "way_of_life_alcohol"}, [][]string{
			{"PA", "CPAP23000001", "MBUYI", "KALONJI", "Jean", "MASCULIN", "1970-05-11", "0810000001", "MARIE(E)", "C1", "P1", Nul, "0", "2023-02-27 13:10:03", "NON"},
			{"PB", "CPAP23000002", "KABEYA", "", "Marie", "FEMININ", "1985-01-02", "téléphone faux", "CELIBATAIRE ", Nul, "AUTRE", "Commerçante", "0", "2023-03-01 09:00:00", Nul},
			// Même personne que PA, enregistrée deux fois dans MedicoSoft.
			{"PC", "CPAP23000003", "MBUYI", "KALONJI", "Jean", "MASCULIN", "1970-05-11", Nul, Nul, Nul, Nul, Nul, "0", "2023-04-01 09:00:00", Nul},
			{"PD", "CPAP23000004", "EFFACE", "", "", "MASCULIN", "1990-01-01", Nul, Nul, Nul, Nul, Nul, "1", "2023-04-01 09:00:00", Nul},
		}},
		{"antecedent", []string{"id", "patient_id", "antecedent_type_id", "comment", "is_deleted", "date_create"}, [][]string{
			{"AN1", "PA", "CHIRURGICAUX", "Appendicectomie", "0", "2023-02-27 13:20:00"},
		}},
		{"vital_signs", []string{"id", "patient_id", "date_sv", "date_create", "weight", "pa", "pad", "temperature", "pouls", "size", "fr", "satoxy", "is_deleted", "user_created_id"}, [][]string{
			{"V1", "PA", "2023-02-27 13:16:33", "2023-02-27 13:17:31", "80 kg", "130", "85", "37,2", "72  ", "1.75", Nul, Nul, "0", "U2"},
			{"V2", "PA", "2023-02-28 10:00:00", "2023-02-28 10:00:00", "", "", "", "     ", "", "", Nul, Nul, "0", "U2"},
		}},
		{"consultation_conclusion", []string{"id", "label"}, [][]string{{"RADAM", "Retour à domicile"}}},
		{"output_mode", []string{"id", "label"}, [][]string{{"PM", "Par ses propres moyens"}}},
		{"consultation", []string{"id", "patient_id", "date_consultation", "is_deleted", "user_create_id", "doctor_consultation_id",
			"number", "reason", "anamnese", "physical_exams", "conclision_id", "conclusion_comment", "output_mode_id", "date_conclusion"}, [][]string{
			{"C1", "PA", "2023-02-27 13:16:33", "0", "U2", "U1", "23FM0000001", "Brûlures mictionnelles\r\n.\r\n.\r\n", "Depuis 3 jours", "TR : prostate souple", "RADAM", Nul, "PM", "2023-02-27 14:00:00"},
			{"C2", "PC", "2023-04-01 09:10:00", "0", "U2", Nul, "23FM0000002", "Contrôle", Nul, Nul, Nul, Nul, Nul, Nul},
		}},
		{"disease", []string{"id", "label"}, [][]string{{"D1", "Infection urinaire"}}},
		{"diagnostic", []string{"id", "consultation_id", "disease_id", "comment", "category", "is_deleted"}, [][]string{
			{"DG1", "C1", "D1", "Cystite", "PRINCIPAL", "0"},
		}},
		{"traitement", []string{"id", "consultation_id", "traitement", "posology", "duration", "exceptions", "is_deleted"}, [][]string{
			{"T1", "C1", "Ciprofloxacine 500 mg", "1 cp matin et soir", "7 jours", Nul, "0"},
		}},
		{"exam_category", []string{"id", "label"}, [][]string{{"F1", "BIOCHIMIE"}}},
		{"unit", []string{"id", "label"}, [][]string{{"UN1", "ng/ml"}}},
		{"act", []string{"id", "label", "number", "normal_values", "unit_id", "exam_category_id"}, [][]string{
			{"A1", "PSA", "PSA01", "0-4", "UN1", "F1"},
			{"A2", "ECHO PROSTATE", "ECH01", Nul, Nul, Nul},
		}},
		{"patient_exam", []string{"id", "consultation_id", "patient_id", "act_id", "status", "protocol", "is_imagery", "is_deleted",
			"date_create", "date_supported", "date_protocol", "date_protocol_validation", "user_create_id", "user_protocol_id", "user_protocol_validation_id", "user_supported_id"}, [][]string{
			{"E1", "C1", "PA", "A1", "PROTOCOLE VALIDE", "11.6", "0", "0", "2023-02-27 13:30:00", "2023-02-27 14:00:00", "2023-02-27 16:00:00", Nul, "U1", "U2", Nul, "U2"},
			{"E2", "C1", "PA", "A2", "PROTOCOLE VALIDE", "Prostate de 40 ml.\r\nConclusion : HBP", "1", "0", "2023-02-27 13:30:00", Nul, "2023-02-28 09:00:00", "2023-02-28 10:00:00", "U1", "U1", "U1", Nul},
			{"E3", "C1", "PA", "A1", "EN DEMANDE", Nul, "0", "0", "2023-02-27 13:30:00", Nul, Nul, Nul, "U1", Nul, Nul, Nul},
		}},
		{"appointment", []string{"id", "patient_id", "doctor_id", "date_appointment", "pattern", "is_deleted", "date_create", "user_create_id"}, [][]string{
			{"R1", "PA", "U1", "2023-03-15 14:00:00", "Contrôle", "0", "2023-02-27 17:52:39", "U1"},
			{"R2", "PB", "U1", rdvFutur, "Résultats", "0", "2023-02-27 17:52:39", "U1"},
			{"R3", "PC", "U1", "2023-04-01 08:00:00", "Contrôle", "0", "2023-03-15 14:30:00", "U1"},
		}},
		{"invoice", []string{"id"}, [][]string{{"F1"}, {"F2"}}},
	}
}
