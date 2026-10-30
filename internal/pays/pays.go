// Package pays liste les pays où kassMedical+ est vendu et leurs monnaies.
package pays

// Pays est un pays cible de kassMedical+.
type Pays struct {
	Code string `json:"code"` // code ISO à deux lettres
	Nom  string `json:"nom"`
	// Monnaie est la monnaie principale : les tarifs sont saisis dans
	// cette monnaie.
	Monnaie string `json:"monnaie"`
	// MonnaieSecondaire est acceptée à la caisse avec un taux du jour
	// (le dollar en RD Congo). Vide s'il n'y en a pas.
	MonnaieSecondaire string `json:"monnaieSecondaire"`
	Indicatif         string `json:"indicatif"` // indicatif téléphonique
	// Code3 est le code ISO à trois lettres, celui que demandent les
	// prestataires de paiement mobile.
	Code3 string `json:"code3"`
}

// Liste contient les pays cibles du PRD, dans l'ordre d'affichage.
var Liste = []Pays{
	{Code: "CD", Nom: "RD Congo", Monnaie: "CDF", MonnaieSecondaire: "USD", Indicatif: "+243", Code3: "COD"},
	{Code: "CG", Nom: "Congo-Brazzaville", Monnaie: "XAF", Indicatif: "+242", Code3: "COG"},
	{Code: "CM", Nom: "Cameroun", Monnaie: "XAF", Indicatif: "+237", Code3: "CMR"},
	{Code: "CI", Nom: "Côte d'Ivoire", Monnaie: "XOF", Indicatif: "+225", Code3: "CIV"},
	{Code: "SN", Nom: "Sénégal", Monnaie: "XOF", Indicatif: "+221", Code3: "SEN"},
	{Code: "TG", Nom: "Togo", Monnaie: "XOF", Indicatif: "+228", Code3: "TGO"},
}

// Trouver renvoie le pays de code donné.
func Trouver(code string) (Pays, bool) {
	for _, p := range Liste {
		if p.Code == code {
			return p, true
		}
	}
	return Pays{}, false
}
