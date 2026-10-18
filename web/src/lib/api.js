// Appels à l'API du serveur kassMedical+.

export class ErreurAPI extends Error {
  constructor(statut, message) {
    super(message);
    this.statut = statut;
  }
}

async function appel(methode, chemin, corps) {
  const options = { method: methode, headers: {} };
  if (corps !== undefined) {
    options.headers['Content-Type'] = 'application/json';
    options.body = JSON.stringify(corps);
  }
  let rep;
  try {
    rep = await fetch(chemin, options);
  } catch {
    throw new ErreurAPI(0, 'Le serveur kassMedical+ ne répond pas. Vérifiez qu\'il est bien démarré.');
  }
  if (rep.status === 204) return null;
  const donnees = await rep.json().catch(() => ({}));
  if (!rep.ok) throw new ErreurAPI(rep.status, donnees.erreur || 'Erreur inattendue.');
  return donnees;
}

export const api = {
  config: () => appel('GET', '/api/config'),
  connexion: (clinique, identifiant, motDePasse) =>
    appel('POST', '/api/connexion', { clinique, identifiant, motDePasse }),
  deconnexion: () => appel('POST', '/api/deconnexion', {}),
  moi: () => appel('GET', '/api/moi'),
  module: (id) => appel('GET', `/api/modules/${encodeURIComponent(id)}`),
  journal: () => appel('GET', '/api/journal'),
};
