package consultations

// Examen est un examen que le médecin peut demander.
type Examen struct {
	Code    string `json:"code"`
	Libelle string `json:"libelle"`
	Famille string `json:"famille"`
}

// Catalogue regroupe les examens proposés, par type.
type Catalogue struct {
	Labo     []Examen `json:"labo"`
	Imagerie []Examen `json:"imagerie"`
}

// catalogue liste les examens courants. Le médecin peut aussi écrire un
// examen qui n'y figure pas. À l'étape 8, le laboratoire pourra gérer sa
// propre liste ; celle-ci sert de base.
var catalogue = Catalogue{
	Labo: []Examen{
		{"NFS", "Numération formule sanguine (NFS)", "Hématologie"},
		{"HB", "Hémoglobine / hématocrite", "Hématologie"},
		{"VS", "Vitesse de sédimentation (VS)", "Hématologie"},
		{"GSRH", "Groupe sanguin et rhésus", "Hématologie"},
		{"EMMEL", "Test d'Emmel (drépanocytose)", "Hématologie"},
		{"ELECTRO", "Électrophorèse de l'hémoglobine", "Hématologie"},
		{"TP", "Taux de prothrombine (TP / INR)", "Hématologie"},

		{"GE", "Goutte épaisse (GE)", "Parasitologie"},
		{"TDR", "Test de diagnostic rapide du paludisme (TDR)", "Parasitologie"},
		{"SELLES", "Examen parasitologique des selles (KAOP)", "Parasitologie"},

		{"GLY", "Glycémie à jeun", "Biochimie"},
		{"GLYC", "Glycémie capillaire", "Biochimie"},
		{"HBA1C", "Hémoglobine glyquée (HbA1c)", "Biochimie"},
		{"UREE", "Urée sanguine", "Biochimie"},
		{"CREAT", "Créatinine sanguine", "Biochimie"},
		{"IONO", "Ionogramme sanguin (Na, K, Cl)", "Biochimie"},
		{"TRANS", "Transaminases (ASAT, ALAT)", "Biochimie"},
		{"BILI", "Bilirubine totale et conjuguée", "Biochimie"},
		{"CHOL", "Cholestérol total, HDL, LDL", "Biochimie"},
		{"TG", "Triglycérides", "Biochimie"},
		{"ACURIQ", "Acide urique", "Biochimie"},
		{"CRP", "Protéine C réactive (CRP)", "Biochimie"},
		{"PROT", "Protéinurie / albumine", "Biochimie"},

		{"WIDAL", "Sérodiagnostic de Widal et Félix", "Sérologie"},
		{"VIH", "Test VIH (dépistage)", "Sérologie"},
		{"AGHBS", "Antigène HBs (hépatite B)", "Sérologie"},
		{"VHC", "Anticorps anti-VHC (hépatite C)", "Sérologie"},
		{"TPHA", "Syphilis (TPHA / VDRL)", "Sérologie"},
		{"ASLO", "ASLO (anticorps antistreptolysine O)", "Sérologie"},
		{"BHCG", "Test de grossesse (bêta-HCG)", "Sérologie"},
		{"TOXO", "Toxoplasmose (sérologie)", "Sérologie"},
		{"RUBEOLE", "Rubéole (sérologie)", "Sérologie"},
		{"CHLAM", "Chlamydia (sérologie)", "Sérologie"},

		{"ECBU", "Examen cytobactériologique des urines (ECBU)", "Bactériologie"},
		{"URINES", "Bandelette urinaire / sédiment urinaire", "Bactériologie"},
		{"HEMOC", "Hémoculture", "Bactériologie"},
		{"COPRO", "Coproculture", "Bactériologie"},
		{"CRACHAT", "Recherche de BK dans les crachats", "Bactériologie"},
		{"PV", "Prélèvement vaginal (culture)", "Bactériologie"},
		{"LCR", "Examen du liquide céphalo-rachidien", "Bactériologie"},
		{"SPERMO", "Spermogramme", "Bactériologie"},
	},
	Imagerie: []Examen{
		{"ECHO-ABDO", "Échographie abdominale", "Échographie"},
		{"ECHO-PELV", "Échographie pelvienne", "Échographie"},
		{"ECHO-OBST", "Échographie obstétricale", "Échographie"},
		{"ECHO-REN", "Échographie rénale et vésicale", "Échographie"},
		{"ECHO-PROST", "Échographie prostatique", "Échographie"},
		{"ECHO-THYR", "Échographie thyroïdienne", "Échographie"},
		{"ECHO-SEIN", "Échographie mammaire", "Échographie"},
		{"ECHO-COEUR", "Échographie cardiaque", "Échographie"},
		{"DOPPLER", "Doppler des membres", "Échographie"},

		{"RX-THORAX", "Radiographie du thorax", "Radiographie"},
		{"RX-ABDO", "Radiographie de l'abdomen sans préparation (ASP)", "Radiographie"},
		{"RX-RACHIS", "Radiographie du rachis", "Radiographie"},
		{"RX-BASSIN", "Radiographie du bassin", "Radiographie"},
		{"RX-MEMBRE", "Radiographie d'un membre", "Radiographie"},
		{"RX-CRANE", "Radiographie du crâne / des sinus", "Radiographie"},
		{"HSG", "Hystérosalpingographie", "Radiographie"},
		{"MAMMO", "Mammographie", "Radiographie"},

		{"SCAN", "Scanner (tomodensitométrie)", "Scanner et IRM"},
		{"IRM", "IRM", "Scanner et IRM"},

		{"ECG", "Électrocardiogramme (ECG)", "Autres"},
		{"EEG", "Électroencéphalogramme (EEG)", "Autres"},
		{"FOGD", "Fibroscopie œso-gastro-duodénale", "Autres"},
	},
}

// CatalogueExamens renvoie les examens proposés.
func CatalogueExamens() Catalogue { return catalogue }

// trouverExamen renvoie l'examen du catalogue de type t ayant ce code.
func trouverExamen(t, code string) (Examen, bool) {
	l := catalogue.Labo
	if t == "imagerie" {
		l = catalogue.Imagerie
	}
	for _, e := range l {
		if e.Code == code {
			return e, true
		}
	}
	return Examen{}, false
}
