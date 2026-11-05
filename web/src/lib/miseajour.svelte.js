// État de la mise à jour partagé par le bandeau (en haut de chaque page)
// et la partie « Mise à jour » des paramètres : une vérification faite à
// la main fait aussitôt apparaître le bandeau.
export const maj = $state({ etat: null, verification: false, erreur: '' });

// lireMiseAJour demande l'état au serveur ; avec verifier, le serveur
// interroge tout de suite le dépôt des versions. Si la session est perdue
// (401, par exemple après 30 minutes sans rien faire), onSessionPerdue
// ramène à la page de connexion au lieu de laisser la page vide.
export async function lireMiseAJour(charger, verifier = false, onSessionPerdue) {
  if (verifier) {
    maj.verification = true;
    maj.erreur = '';
  }
  try {
    maj.etat = await charger(verifier);
  } catch (e) {
    if (e.statut === 401 && onSessionPerdue) {
      maj.etat = null;
      onSessionPerdue(e.message);
      return;
    }
    if (verifier) maj.erreur = e.message;
    else maj.etat = null;
  } finally {
    if (verifier) maj.verification = false;
  }
}
