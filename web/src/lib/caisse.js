// Libellés communs aux écrans de la caisse.

export const libellesStatut = {
  a_payer: 'À payer',
  partielle: 'Acompte versé',
  payee: 'Payée',
  annulee: 'Annulée',
  pro_forma: 'Pro forma',
};

export const libellesMode = { especes: 'Espèces', carte: 'Carte', mobile: 'Mobile Money' };

export const libellesMobile = { en_attente: 'En attente du patient', paye: 'Payé', echoue: 'Échoué', a_verifier: 'À vérifier' };

// 243812345678 → +243 812 345 678
export function telephoneLisible(n) {
  const m = /^(\d{3})(\d{3})(\d{3})(\d+)$/.exec(n || '');
  return m ? `+${m[1]} ${m[2]} ${m[3]} ${m[4]}` : n;
}

// enRetard indique si la date prévue pour le reste est passée.
export const enRetard = (echeance) => echeance && echeance < new Date().toLocaleDateString('sv-SE');
