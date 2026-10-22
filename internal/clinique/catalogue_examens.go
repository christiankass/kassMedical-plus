package clinique

import (
	"fmt"
	"strconv"
	"strings"
)

// Catalogue des examens de départ, inscrit dans chaque base par la
// migration 8. Le laboratoire peut ensuite changer les prix, les
// valeurs normales, ajouter ou retirer des examens.
//
// Les valeurs normales sont celles d'un adulte, telles qu'on les trouve
// sur les fiches des laboratoires d'Afrique francophone (glycémie en g/L,
// créatinine en mg/L). Chaque laboratoire les ajuste à ses automates.

type parametreDeDepart struct {
	nom, unite string
	min, max   string // vide : pas de borne
	choix      string // réponses séparées par « | »
	normal     string
}

type examenDeDepart struct {
	code, libelle, famille string
	parametres             []parametreDeDepart
}

// mesure est un paramètre chiffré.
func mesure(nom, unite, min, max string) parametreDeDepart {
	return parametreDeDepart{nom: nom, unite: unite, min: min, max: max}
}

// choix est un paramètre à réponses fixes.
func choix(nom, reponses, normal string) parametreDeDepart {
	return parametreDeDepart{nom: nom, choix: reponses, normal: normal}
}

// texte est un paramètre écrit librement.
func texte(nom string) parametreDeDepart { return parametreDeDepart{nom: nom} }

var negatifPositif = "Négatif|Positif"

var examensLaboDeDepart = []examenDeDepart{
	{"NFS", "Numération formule sanguine (NFS)", "Hématologie", []parametreDeDepart{
		mesure("Globules blancs", "10³/µL", "4", "10"),
		mesure("Globules rouges", "10⁶/µL", "4", "5,5"),
		mesure("Hémoglobine", "g/dL", "12", "16"),
		mesure("Hématocrite", "%", "36", "48"),
		mesure("VGM", "fL", "80", "100"),
		mesure("TCMH", "pg", "27", "32"),
		mesure("CCMH", "g/dL", "32", "36"),
		mesure("Plaquettes", "10³/µL", "150", "400"),
		mesure("Neutrophiles", "%", "40", "70"),
		mesure("Lymphocytes", "%", "20", "40"),
		mesure("Monocytes", "%", "2", "10"),
		mesure("Éosinophiles", "%", "1", "5"),
		mesure("Basophiles", "%", "0", "1"),
	}},
	{"HB", "Hémoglobine / hématocrite", "Hématologie", []parametreDeDepart{
		mesure("Hémoglobine", "g/dL", "12", "16"),
		mesure("Hématocrite", "%", "36", "48"),
	}},
	{"VS", "Vitesse de sédimentation (VS)", "Hématologie", []parametreDeDepart{
		mesure("VS 1re heure", "mm", "", "20"),
	}},
	{"GSRH", "Groupe sanguin et rhésus", "Hématologie", []parametreDeDepart{
		choix("Groupe ABO", "A|B|AB|O", ""),
		choix("Rhésus", "Positif|Négatif", ""),
	}},
	{"EMMEL", "Test d'Emmel (drépanocytose)", "Hématologie", []parametreDeDepart{
		choix("Test d'Emmel", negatifPositif, "Négatif"),
	}},
	{"ELECTRO", "Électrophorèse de l'hémoglobine", "Hématologie", []parametreDeDepart{
		choix("Profil", "AA|AS|AC|SS|SC|CC|Autre", "AA"),
	}},
	{"TP", "Taux de prothrombine (TP / INR)", "Hématologie", []parametreDeDepart{
		mesure("TP", "%", "70", "100"),
		mesure("INR", "", "0,8", "1,2"),
	}},

	{"GE", "Goutte épaisse (GE)", "Parasitologie", []parametreDeDepart{
		choix("Goutte épaisse", "Négative|Positive", "Négative"),
		mesure("Densité parasitaire", "parasites/µL", "", ""),
		choix("Espèce", "P. falciparum|P. malariae|P. ovale|P. vivax", ""),
	}},
	{"TDR", "Test de diagnostic rapide du paludisme (TDR)", "Parasitologie", []parametreDeDepart{
		choix("TDR paludisme", negatifPositif, "Négatif"),
	}},
	{"SELLES", "Examen parasitologique des selles (KAOP)", "Parasitologie", nil},

	{"GLY", "Glycémie à jeun", "Biochimie", []parametreDeDepart{
		mesure("Glycémie à jeun", "g/L", "0,70", "1,10"),
	}},
	{"GLYC", "Glycémie capillaire", "Biochimie", []parametreDeDepart{
		mesure("Glycémie capillaire", "g/L", "0,70", "1,40"),
	}},
	{"HBA1C", "Hémoglobine glyquée (HbA1c)", "Biochimie", []parametreDeDepart{
		mesure("HbA1c", "%", "4", "6"),
	}},
	{"UREE", "Urée sanguine", "Biochimie", []parametreDeDepart{
		mesure("Urée", "g/L", "0,15", "0,45"),
	}},
	{"CREAT", "Créatinine sanguine", "Biochimie", []parametreDeDepart{
		mesure("Créatinine", "mg/L", "6", "12"),
	}},
	{"IONO", "Ionogramme sanguin (Na, K, Cl)", "Biochimie", []parametreDeDepart{
		mesure("Sodium (Na)", "mmol/L", "135", "145"),
		mesure("Potassium (K)", "mmol/L", "3,5", "5"),
		mesure("Chlore (Cl)", "mmol/L", "98", "107"),
	}},
	{"TRANS", "Transaminases (ASAT, ALAT)", "Biochimie", []parametreDeDepart{
		mesure("ASAT (TGO)", "UI/L", "", "40"),
		mesure("ALAT (TGP)", "UI/L", "", "40"),
	}},
	{"BILI", "Bilirubine totale et conjuguée", "Biochimie", []parametreDeDepart{
		mesure("Bilirubine totale", "mg/L", "", "10"),
		mesure("Bilirubine conjuguée", "mg/L", "", "3"),
	}},
	{"CHOL", "Cholestérol total, HDL, LDL", "Biochimie", []parametreDeDepart{
		mesure("Cholestérol total", "g/L", "", "2"),
		mesure("HDL", "g/L", "0,40", ""),
		mesure("LDL", "g/L", "", "1,60"),
	}},
	{"TG", "Triglycérides", "Biochimie", []parametreDeDepart{
		mesure("Triglycérides", "g/L", "", "1,50"),
	}},
	{"ACURIQ", "Acide urique", "Biochimie", []parametreDeDepart{
		mesure("Acide urique", "mg/L", "25", "70"),
	}},
	{"CRP", "Protéine C réactive (CRP)", "Biochimie", []parametreDeDepart{
		mesure("CRP", "mg/L", "", "6"),
	}},
	{"PROT", "Protéinurie / albumine", "Biochimie", []parametreDeDepart{
		mesure("Protéinurie", "g/24 h", "", "0,15"),
	}},

	{"WIDAL", "Sérodiagnostic de Widal et Félix", "Sérologie", []parametreDeDepart{
		texte("S. typhi O (TO)"),
		texte("S. typhi H (TH)"),
		texte("S. paratyphi A (AO / AH)"),
		texte("S. paratyphi B (BO / BH)"),
	}},
	{"VIH", "Test VIH (dépistage)", "Sérologie", []parametreDeDepart{choix("VIH 1 et 2", negatifPositif, "Négatif")}},
	{"AGHBS", "Antigène HBs (hépatite B)", "Sérologie", []parametreDeDepart{choix("Antigène HBs", negatifPositif, "Négatif")}},
	{"VHC", "Anticorps anti-VHC (hépatite C)", "Sérologie", []parametreDeDepart{choix("Anticorps anti-VHC", negatifPositif, "Négatif")}},
	{"TPHA", "Syphilis (TPHA / VDRL)", "Sérologie", []parametreDeDepart{
		choix("TPHA", negatifPositif, "Négatif"),
		choix("VDRL", negatifPositif, "Négatif"),
	}},
	{"ASLO", "ASLO (anticorps antistreptolysine O)", "Sérologie", []parametreDeDepart{mesure("ASLO", "UI/mL", "", "200")}},
	{"BHCG", "Test de grossesse (bêta-HCG)", "Sérologie", []parametreDeDepart{choix("Bêta-HCG", negatifPositif, "")}},
	{"TOXO", "Toxoplasmose (sérologie)", "Sérologie", []parametreDeDepart{
		choix("IgG", negatifPositif, ""),
		choix("IgM", negatifPositif, "Négatif"),
	}},
	{"RUBEOLE", "Rubéole (sérologie)", "Sérologie", []parametreDeDepart{
		choix("IgG", negatifPositif, ""),
		choix("IgM", negatifPositif, "Négatif"),
	}},
	{"CHLAM", "Chlamydia (sérologie)", "Sérologie", []parametreDeDepart{choix("Chlamydia", negatifPositif, "Négatif")}},

	{"ECBU", "Examen cytobactériologique des urines (ECBU)", "Bactériologie", []parametreDeDepart{
		mesure("Leucocytes", "/mm³", "", "10"),
		mesure("Hématies", "/mm³", "", "10"),
		texte("Culture"),
		texte("Antibiogramme"),
	}},
	{"URINES", "Bandelette urinaire / sédiment urinaire", "Bactériologie", []parametreDeDepart{
		choix("Protéines", "Négatif|Traces|+|++|+++", "Négatif"),
		choix("Glucose", "Négatif|Traces|+|++|+++", "Négatif"),
		choix("Sang", "Négatif|Traces|+|++|+++", "Négatif"),
		choix("Leucocytes", "Négatif|Traces|+|++|+++", "Négatif"),
		choix("Nitrites", negatifPositif, "Négatif"),
	}},
	{"HEMOC", "Hémoculture", "Bactériologie", []parametreDeDepart{texte("Culture"), texte("Antibiogramme")}},
	{"COPRO", "Coproculture", "Bactériologie", []parametreDeDepart{texte("Culture"), texte("Antibiogramme")}},
	{"CRACHAT", "Recherche de BK dans les crachats", "Bactériologie", []parametreDeDepart{
		choix("BAAR", "Négatif|Rares|1+|2+|3+", "Négatif"),
	}},
	{"PV", "Prélèvement vaginal (culture)", "Bactériologie", []parametreDeDepart{texte("Examen direct"), texte("Culture")}},
	{"LCR", "Examen du liquide céphalo-rachidien", "Bactériologie", []parametreDeDepart{
		texte("Aspect"),
		mesure("Leucocytes", "/mm³", "", "5"),
		mesure("Protéines", "g/L", "0,15", "0,45"),
		mesure("Glucose", "g/L", "0,45", "0,75"),
		texte("Culture"),
	}},
	{"SPERMO", "Spermogramme", "Bactériologie", []parametreDeDepart{
		mesure("Volume", "mL", "1,5", ""),
		mesure("Numération", "millions/mL", "15", ""),
		mesure("Mobilité progressive", "%", "32", ""),
		mesure("Formes normales", "%", "4", ""),
	}},
}

// Les examens d'imagerie se rendent par un compte rendu écrit et des
// images : ils n'ont pas de paramètres.
var examensImagerieDeDepart = []examenDeDepart{
	{"ECHO-ABDO", "Échographie abdominale", "Échographie", nil},
	{"ECHO-PELV", "Échographie pelvienne", "Échographie", nil},
	{"ECHO-OBST", "Échographie obstétricale", "Échographie", nil},
	{"ECHO-REN", "Échographie rénale et vésicale", "Échographie", nil},
	{"ECHO-PROST", "Échographie prostatique", "Échographie", nil},
	{"ECHO-THYR", "Échographie thyroïdienne", "Échographie", nil},
	{"ECHO-SEIN", "Échographie mammaire", "Échographie", nil},
	{"ECHO-COEUR", "Échographie cardiaque", "Échographie", nil},
	{"DOPPLER", "Doppler des membres", "Échographie", nil},

	{"RX-THORAX", "Radiographie du thorax", "Radiographie", nil},
	{"RX-ABDO", "Radiographie de l'abdomen sans préparation (ASP)", "Radiographie", nil},
	{"RX-RACHIS", "Radiographie du rachis", "Radiographie", nil},
	{"RX-BASSIN", "Radiographie du bassin", "Radiographie", nil},
	{"RX-MEMBRE", "Radiographie d'un membre", "Radiographie", nil},
	{"RX-CRANE", "Radiographie du crâne / des sinus", "Radiographie", nil},
	{"HSG", "Hystérosalpingographie", "Radiographie", nil},
	{"MAMMO", "Mammographie", "Radiographie", nil},

	{"SCAN", "Scanner (tomodensitométrie)", "Scanner et IRM", nil},
	{"IRM", "IRM", "Scanner et IRM", nil},

	{"ECG", "Électrocardiogramme (ECG)", "Autres", nil},
	{"EEG", "Électroencéphalogramme (EEG)", "Autres", nil},
	{"FOGD", "Fibroscopie œso-gastro-duodénale", "Autres", nil},
}

// catalogueExamensDeDepart écrit les INSERT du catalogue de départ, avec
// des numéros fixes : la copie du serveur en ligne, qui passe par la
// même migration, a ainsi exactement les mêmes lignes.
func catalogueExamensDeDepart() string {
	var b strings.Builder
	examenID, parametreID := 0, 0
	for _, groupe := range []struct {
		t string
		l []examenDeDepart
	}{{"labo", examensLaboDeDepart}, {"imagerie", examensImagerieDeDepart}} {
		for _, e := range groupe.l {
			examenID++
			fmt.Fprintf(&b, "INSERT INTO examens (id, type, code, libelle, famille) VALUES (%d, %s, %s, %s, %s);\n",
				examenID, sqlTexte(groupe.t), sqlTexte(e.code), sqlTexte(e.libelle), sqlTexte(e.famille))
			for i, p := range e.parametres {
				parametreID++
				fmt.Fprintf(&b, "INSERT INTO parametres_examen (id, examen_id, nom, unite, min, max, choix, normal, ordre) VALUES (%d, %d, %s, %s, %s, %s, %s, %s, %d);\n",
					parametreID, examenID, sqlTexte(p.nom), sqlTexte(p.unite), sqlNombre(p.min), sqlNombre(p.max),
					sqlTexte(p.choix), sqlTexte(p.normal), i+1)
			}
		}
	}
	return b.String()
}

func sqlTexte(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

func sqlNombre(s string) string {
	if s == "" {
		return "NULL"
	}
	f, err := strconv.ParseFloat(strings.ReplaceAll(s, ",", "."), 64)
	if err != nil {
		panic("valeur normale invalide dans le catalogue de départ : " + s)
	}
	return strconv.FormatFloat(f, 'f', -1, 64)
}
