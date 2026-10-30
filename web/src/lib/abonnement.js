// Jours qui restent jusqu'à la date de fin de l'abonnement (AAAA-MM-JJ),
// le jour de fin compris : 0 = dernier jour, négatif = terminé.
export function joursRestants(fin, maintenant = new Date()) {
  if (!fin) return null;
  const [a, m, j] = fin.split('-').map(Number);
  const aujourdhui = Date.UTC(maintenant.getFullYear(), maintenant.getMonth(), maintenant.getDate());
  return Math.round((Date.UTC(a, m - 1, j) - aujourdhui) / 86400000);
}

// Phrase à montrer au directeur, ou '' si rien ne presse.
export function alerteAbonnement(etat, joursAvantFin = 7) {
  const n = joursRestants(etat?.payeJusqua);
  if (n === null || n > joursAvantFin) return '';
  if (n < 0) return "L'abonnement à kassMedical+ est terminé. Payez-le pour éviter une suspension.";
  if (n === 0) return "L'abonnement à kassMedical+ se termine aujourd'hui.";
  return `L'abonnement à kassMedical+ se termine dans ${n} jour${n > 1 ? 's' : ''}.`;
}
