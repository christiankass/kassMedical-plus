package consultations

import (
	"sort"
	"strings"

	"github.com/christiankass/kassmedical-plus/internal/parametres"
)

// Code est une entrée de la CIM-10 (Classification internationale des
// maladies, 10e révision, OMS).
type Code struct {
	Code    string `json:"code"`
	Libelle string `json:"libelle"`
}

// cim10 est une sélection des codes les plus utilisés en consultation
// dans les cliniques d'Afrique centrale et de l'Ouest. Un diagnostic
// absent de la liste peut toujours être saisi en texte libre.
var cim10 = []Code{
	// Maladies infectieuses et parasitaires
	{"A00", "Choléra"},
	{"A01.0", "Fièvre typhoïde"},
	{"A01.4", "Paratyphoïde, sans précision"},
	{"A03", "Shigellose (dysenterie bacillaire)"},
	{"A06.0", "Dysenterie amibienne aiguë"},
	{"A07.1", "Giardiase (lambliase)"},
	{"A09", "Diarrhée et gastro-entérite d'origine présumée infectieuse"},
	{"A15", "Tuberculose respiratoire, confirmée bactériologiquement"},
	{"A16", "Tuberculose respiratoire, non confirmée"},
	{"A18", "Tuberculose d'autres organes"},
	{"A30", "Lèpre"},
	{"A33", "Tétanos néonatal"},
	{"A35", "Tétanos, autre"},
	{"A37", "Coqueluche"},
	{"A38", "Scarlatine"},
	{"A39", "Infection à méningocoques"},
	{"A41.9", "Septicémie, sans précision"},
	{"A46", "Érysipèle"},
	{"A50", "Syphilis congénitale"},
	{"A53.9", "Syphilis, sans précision"},
	{"A54", "Gonococcie"},
	{"A56", "Infection à chlamydia transmise sexuellement"},
	{"A59", "Trichomonase"},
	{"A60", "Herpès génital"},
	{"A64", "Infection sexuellement transmissible, sans précision"},
	{"A82", "Rage"},
	{"A90", "Dengue"},
	{"A95", "Fièvre jaune"},
	{"A98.4", "Maladie à virus Ebola"},
	{"B01", "Varicelle"},
	{"B02", "Zona"},
	{"B05", "Rougeole"},
	{"B06", "Rubéole"},
	{"B08.4", "Maladie mains-pieds-bouche"},
	{"B15", "Hépatite aiguë A"},
	{"B16", "Hépatite aiguë B"},
	{"B17.1", "Hépatite aiguë C"},
	{"B18.1", "Hépatite virale chronique B"},
	{"B18.2", "Hépatite virale chronique C"},
	{"B20", "Infection par le VIH, avec maladie infectieuse ou parasitaire"},
	{"B24", "Infection par le VIH, sans précision"},
	{"B26", "Oreillons"},
	{"B34.9", "Infection virale, sans précision"},
	{"B35", "Dermatophytose (teigne)"},
	{"B37.0", "Candidose buccale (muguet)"},
	{"B37.3", "Candidose vulvo-vaginale"},
	{"B50", "Paludisme à Plasmodium falciparum"},
	{"B50.0", "Paludisme à P. falciparum avec complications cérébrales"},
	{"B50.9", "Paludisme à P. falciparum, sans précision"},
	{"B51", "Paludisme à Plasmodium vivax"},
	{"B53", "Paludisme à Plasmodium ovale ou autre"},
	{"B54", "Paludisme, sans précision"},
	{"B55", "Leishmaniose"},
	{"B56", "Trypanosomiase africaine (maladie du sommeil)"},
	{"B65", "Schistosomiase (bilharziose)"},
	{"B68", "Taeniase"},
	{"B73", "Onchocercose"},
	{"B74", "Filariose"},
	{"B76", "Ankylostomiase"},
	{"B77", "Ascaridiase"},
	{"B79", "Trichocéphalose"},
	{"B80", "Oxyurose"},
	{"B82.9", "Parasitose intestinale, sans précision"},
	{"B86", "Gale"},

	// Tumeurs
	{"C16", "Tumeur maligne de l'estomac"},
	{"C22", "Tumeur maligne du foie"},
	{"C50", "Tumeur maligne du sein"},
	{"C53", "Tumeur maligne du col de l'utérus"},
	{"C61", "Tumeur maligne de la prostate"},
	{"D25", "Léiomyome de l'utérus (fibrome)"},
	{"D27", "Tumeur bénigne de l'ovaire"},
	{"D29.1", "Tumeur bénigne de la prostate"},

	// Sang
	{"D50", "Anémie par carence en fer"},
	{"D53.9", "Anémie nutritionnelle, sans précision"},
	{"D57.0", "Drépanocytose avec crise"},
	{"D57.1", "Drépanocytose sans crise"},
	{"D57.3", "Trait drépanocytaire (AS)"},
	{"D64.9", "Anémie, sans précision"},
	{"D69.6", "Thrombopénie, sans précision"},

	// Endocrinologie, nutrition
	{"E03.9", "Hypothyroïdie, sans précision"},
	{"E04", "Goitre"},
	{"E05", "Hyperthyroïdie"},
	{"E10", "Diabète de type 1"},
	{"E11", "Diabète de type 2"},
	{"E14", "Diabète, sans précision"},
	{"E16.2", "Hypoglycémie, sans précision"},
	{"E40", "Kwashiorkor"},
	{"E41", "Marasme nutritionnel"},
	{"E44", "Malnutrition protéino-énergétique modérée ou légère"},
	{"E46", "Malnutrition protéino-énergétique, sans précision"},
	{"E55", "Carence en vitamine D (rachitisme)"},
	{"E66", "Obésité"},
	{"E78.5", "Hyperlipidémie, sans précision"},
	{"E86", "Déshydratation"},
	{"E87.6", "Hypokaliémie"},

	// Santé mentale, système nerveux
	{"F10", "Troubles liés à l'alcool"},
	{"F20", "Schizophrénie"},
	{"F32", "Épisode dépressif"},
	{"F41.1", "Anxiété généralisée"},
	{"F41.9", "Trouble anxieux, sans précision"},
	{"F51.0", "Insomnie non organique"},
	{"G03.9", "Méningite, sans précision"},
	{"G40", "Épilepsie"},
	{"G43", "Migraine"},
	{"G44.2", "Céphalée de tension"},
	{"G51.0", "Paralysie faciale périphérique (de Bell)"},
	{"G62.9", "Polynévrite, sans précision"},
	{"G80", "Paralysie cérébrale"},

	// Œil, oreille
	{"H10", "Conjonctivite"},
	{"H10.9", "Conjonctivite, sans précision"},
	{"H25", "Cataracte sénile"},
	{"H40", "Glaucome"},
	{"H52", "Trouble de la réfraction"},
	{"H60", "Otite externe"},
	{"H65", "Otite moyenne non suppurée"},
	{"H66", "Otite moyenne suppurée"},
	{"H66.9", "Otite moyenne, sans précision"},

	// Appareil circulatoire
	{"I10", "Hypertension artérielle essentielle"},
	{"I11", "Cardiopathie hypertensive"},
	{"I20", "Angine de poitrine"},
	{"I21", "Infarctus aigu du myocarde"},
	{"I42", "Cardiomyopathie"},
	{"I48", "Fibrillation auriculaire"},
	{"I50", "Insuffisance cardiaque"},
	{"I63", "Infarctus cérébral (AVC ischémique)"},
	{"I64", "Accident vasculaire cérébral (AVC), non précisé"},
	{"I83", "Varices des membres inférieurs"},
	{"I84", "Hémorroïdes"},

	// Appareil respiratoire
	{"J00", "Rhinopharyngite aiguë (rhume)"},
	{"J01", "Sinusite aiguë"},
	{"J02", "Pharyngite aiguë"},
	{"J03", "Amygdalite aiguë (angine)"},
	{"J04", "Laryngite et trachéite aiguës"},
	{"J06.9", "Infection aiguë des voies respiratoires supérieures"},
	{"J11", "Grippe, virus non identifié"},
	{"J18", "Pneumopathie, micro-organisme non précisé"},
	{"J18.9", "Pneumonie, sans précision"},
	{"J20", "Bronchite aiguë"},
	{"J21", "Bronchiolite aiguë"},
	{"J30", "Rhinite allergique"},
	{"J32", "Sinusite chronique"},
	{"J40", "Bronchite, non précisée"},
	{"J44", "Bronchopneumopathie chronique obstructive"},
	{"J45", "Asthme"},
	{"J46", "État de mal asthmatique"},
	{"J90", "Épanchement pleural"},

	// Appareil digestif
	{"K02", "Carie dentaire"},
	{"K04.7", "Abcès dentaire"},
	{"K05", "Gingivite et maladies périodontales"},
	{"K12", "Stomatite"},
	{"K21", "Reflux gastro-œsophagien"},
	{"K25", "Ulcère de l'estomac"},
	{"K26", "Ulcère du duodénum"},
	{"K29", "Gastrite et duodénite"},
	{"K29.7", "Gastrite, sans précision"},
	{"K30", "Dyspepsie"},
	{"K35", "Appendicite aiguë"},
	{"K40", "Hernie inguinale"},
	{"K42", "Hernie ombilicale"},
	{"K56", "Occlusion intestinale"},
	{"K58", "Syndrome de l'intestin irritable"},
	{"K59.0", "Constipation"},
	{"K70", "Maladie alcoolique du foie"},
	{"K74", "Fibrose et cirrhose du foie"},
	{"K80", "Lithiase biliaire"},
	{"K81", "Cholécystite"},
	{"K85", "Pancréatite aiguë"},
	{"K92.2", "Hémorragie digestive, sans précision"},

	// Peau
	{"L01", "Impétigo"},
	{"L02", "Abcès cutané, furoncle"},
	{"L03", "Cellulite (phlegmon)"},
	{"L08.9", "Infection cutanée, sans précision"},
	{"L20", "Dermatite atopique (eczéma)"},
	{"L23", "Dermatite allergique de contact"},
	{"L30.9", "Dermatite, sans précision"},
	{"L50", "Urticaire"},
	{"L70", "Acné"},
	{"L89", "Escarre"},

	// Appareil locomoteur
	{"M10", "Goutte"},
	{"M13.9", "Arthrite, sans précision"},
	{"M16", "Coxarthrose"},
	{"M17", "Gonarthrose"},
	{"M19.9", "Arthrose, sans précision"},
	{"M25.5", "Douleur articulaire"},
	{"M54.2", "Cervicalgie"},
	{"M54.4", "Lumbago avec sciatique"},
	{"M54.5", "Lombalgie basse"},
	{"M62.6", "Élongation musculaire"},
	{"M79.1", "Myalgie"},
	{"M86", "Ostéomyélite"},

	// Appareil génito-urinaire
	{"N10", "Pyélonéphrite aiguë"},
	{"N17", "Insuffisance rénale aiguë"},
	{"N18", "Maladie rénale chronique"},
	{"N20", "Lithiase rénale"},
	{"N30", "Cystite"},
	{"N34", "Urétrite"},
	{"N39.0", "Infection des voies urinaires"},
	{"N40", "Hyperplasie de la prostate"},
	{"N41", "Prostatite"},
	{"N45", "Orchite et épididymite"},
	{"N46", "Infertilité masculine"},
	{"N61", "Mastite (inflammation du sein)"},
	{"N70", "Salpingite et ovarite"},
	{"N73", "Infection génitale haute (pelvienne)"},
	{"N76", "Vaginite et vulvite"},
	{"N83.2", "Kyste de l'ovaire"},
	{"N92", "Règles abondantes ou irrégulières"},
	{"N94.6", "Dysménorrhée"},
	{"N95", "Troubles de la ménopause"},
	{"N97", "Infertilité féminine"},

	// Grossesse, accouchement
	{"O00", "Grossesse extra-utérine"},
	{"O03", "Avortement spontané"},
	{"O06", "Avortement, sans précision"},
	{"O13", "Hypertension gestationnelle"},
	{"O14", "Prééclampsie"},
	{"O15", "Éclampsie"},
	{"O20", "Hémorragie du début de la grossesse (menace d'avortement)"},
	{"O21", "Vomissements incoercibles de la grossesse"},
	{"O23", "Infection urinaire pendant la grossesse"},
	{"O24.4", "Diabète gestationnel"},
	{"O36.4", "Mort fœtale in utero"},
	{"O42", "Rupture prématurée des membranes"},
	{"O44", "Placenta praevia"},
	{"O45", "Hématome rétroplacentaire"},
	{"O60", "Menace d'accouchement prématuré"},
	{"O72", "Hémorragie du post-partum"},
	{"O80", "Accouchement unique et spontané"},
	{"O82", "Accouchement par césarienne"},
	{"O85", "Infection puerpérale"},
	{"O98.6", "Paludisme pendant la grossesse"},
	{"O99.0", "Anémie pendant la grossesse"},
	{"Z32.1", "Grossesse confirmée"},
	{"Z34", "Surveillance d'une grossesse normale (CPN)"},
	{"Z39.2", "Suivi post-partum de routine"},

	// Nouveau-né
	{"P07", "Prématurité et faible poids de naissance"},
	{"P21", "Asphyxie à la naissance"},
	{"P36", "Infection néonatale bactérienne"},
	{"P59.9", "Ictère néonatal, sans précision"},

	// Symptômes (quand le diagnostic n'est pas encore posé)
	{"R05", "Toux"},
	{"R06.0", "Dyspnée"},
	{"R10.4", "Douleur abdominale"},
	{"R11", "Nausées et vomissements"},
	{"R17", "Ictère, sans précision"},
	{"R19.7", "Diarrhée, sans précision"},
	{"R21", "Éruption cutanée"},
	{"R31", "Hématurie"},
	{"R42", "Vertiges"},
	{"R50.9", "Fièvre, sans précision"},
	{"R51", "Céphalée"},
	{"R53", "Malaise et fatigue"},
	{"R55", "Syncope"},
	{"R56.0", "Convulsions fébriles"},
	{"R63.4", "Perte de poids anormale"},
	{"R73.9", "Hyperglycémie, sans précision"},

	// Traumatismes, intoxications
	{"S00", "Plaie superficielle de la tête"},
	{"S01", "Plaie ouverte de la tête"},
	{"S06.0", "Commotion cérébrale"},
	{"S42", "Fracture de l'épaule et du bras"},
	{"S52", "Fracture de l'avant-bras"},
	{"S61", "Plaie ouverte du poignet et de la main"},
	{"S72", "Fracture du fémur"},
	{"S82", "Fracture de la jambe, y compris la cheville"},
	{"S93.4", "Entorse de la cheville"},
	{"T14.1", "Plaie ouverte, siège non précisé"},
	{"T30", "Brûlure, siège non précisé"},
	{"T63.0", "Morsure de serpent venimeux"},
	{"T78.3", "Œdème de Quincke"},
	{"T78.4", "Allergie, sans précision"},
	{"T88.7", "Effet indésirable d'un médicament"},
	{"W54", "Morsure de chien"},

	// Motifs de recours
	{"Z00.0", "Examen médical général (bilan de santé)"},
	{"Z00.1", "Examen de routine de l'enfant"},
	{"Z01.4", "Examen gynécologique de routine"},
	{"Z09", "Examen de contrôle après traitement"},
	{"Z23", "Vaccination"},
	{"Z30", "Contraception"},
	{"Z71.1", "Consultation sans anomalie constatée"},
}

// abreviations sont les sigles courants des médecins, remplacés par les
// mots du libellé avant la recherche.
var abreviations = map[string]string{
	"hta":  "hypertension",
	"ist":  "sexuellement transmissible",
	"ivu":  "infection voies urinaires",
	"itu":  "infection voies urinaires",
	"iu":   "infection voies urinaires",
	"ira":  "infection aigue voies respiratoires",
	"gea":  "gastro-enterite",
	"rgo":  "reflux",
	"bpco": "bronchopneumopathie",
	"dt2":  "diabete type 2",
	"dt1":  "diabete type 1",
	"sda":  "drepanocytose",
	"cpn":  "grossesse normale",
	"geu":  "extra-uterine",
	"map":  "accouchement premature",
	"rpm":  "rupture prematuree",
	"hrp":  "hematome retroplacentaire",
	"ic":   "insuffisance cardiaque",
	"irc":  "maladie renale chronique",
	"tb":   "tuberculose",
}

// ChercherCIM10 renvoie au plus max codes dont le code commence par q, ou
// dont le libellé contient tous les mots de q (sans tenir compte des
// accents). Les codes qui commencent par q viennent d'abord.
func ChercherCIM10(q string, max int) []Code {
	q = strings.TrimSpace(q)
	if q == "" {
		return []Code{}
	}
	codeQ := strings.ToUpper(strings.ReplaceAll(q, " ", ""))
	cle := parametres.Cle(q)
	if a, ok := abreviations[cle]; ok {
		cle = a
	}
	mots := strings.Fields(cle)
	type trouve struct {
		c     Code
		rang  int
		ordre int
	}
	var res []trouve
	for i, c := range cim10 {
		switch {
		case strings.HasPrefix(c.Code, codeQ):
			res = append(res, trouve{c, 0, i})
		case contientTout(parametres.Cle(c.Libelle), mots):
			res = append(res, trouve{c, 1, i})
		}
	}
	sort.SliceStable(res, func(a, b int) bool {
		if res[a].rang != res[b].rang {
			return res[a].rang < res[b].rang
		}
		return res[a].ordre < res[b].ordre
	})
	out := []Code{}
	for _, t := range res {
		if len(out) == max {
			break
		}
		out = append(out, t.c)
	}
	return out
}

// codeCIM10 renvoie le libellé officiel d'un code de la liste.
func codeCIM10(code string) (string, bool) {
	for _, c := range cim10 {
		if c.Code == code {
			return c.Libelle, true
		}
	}
	return "", false
}

func contientTout(texte string, mots []string) bool {
	for _, m := range mots {
		if !strings.Contains(texte, m) {
			return false
		}
	}
	return len(mots) > 0
}
