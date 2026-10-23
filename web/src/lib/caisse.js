// Libellés communs aux écrans de la caisse.

export const libellesStatut = {
  a_payer: 'À payer',
  partielle: 'Acompte versé',
  payee: 'Payée',
  annulee: 'Annulée',
  pro_forma: 'Pro forma',
};

export const libellesMode = { especes: 'Espèces', carte: 'Carte' };

// enRetard indique si la date prévue pour le reste est passée.
export const enRetard = (echeance) => echeance && echeance < new Date().toLocaleDateString('sv-SE');
