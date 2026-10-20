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
    throw new ErreurAPI(0, "Le serveur kassMedical+ ne répond pas. Vérifiez qu'il est bien démarré.");
  }
  if (rep.status === 204) return null;
  const donnees = await rep.json().catch(() => ({}));
  if (!rep.ok) throw new ErreurAPI(rep.status, donnees.erreur || 'Erreur inattendue.');
  return donnees;
}

export const api = {
  config: () => appel('GET', '/api/config'),
  pays: () => appel('GET', '/api/pays'),
  connexion: (clinique, identifiant, motDePasse) =>
    appel('POST', '/api/connexion', { clinique, identifiant, motDePasse }),
  deconnexion: () => appel('POST', '/api/deconnexion', {}),
  moi: () => appel('GET', '/api/moi'),
  module: (id) => appel('GET', `/api/modules/${encodeURIComponent(id)}`),
  journal: () => appel('GET', '/api/journal'),

  // Paramètres de la clinique (directeur)
  parametres: () => appel('GET', '/api/parametres'),
  coordonnees: (c) => appel('PUT', '/api/parametres/clinique', c),
  logo: (image) => appel('PUT', '/api/parametres/logo', { image }),
  enregistrer: (liste, element) =>
    element.id
      ? appel('PUT', `/api/parametres/${liste}/${element.id}`, element)
      : appel('POST', `/api/parametres/${liste}`, element),
  creerCompte: (c) => appel('POST', '/api/parametres/personnel', c),
  modifierCompte: (id, c) => appel('PUT', `/api/parametres/personnel/${id}`, c),
  motDePasse: (id, motDePasse) => appel('POST', `/api/parametres/personnel/${id}/mot-de-passe`, { motDePasse }),

  // Espace administrateur kassMedical+
  installation: (d) => appel('POST', '/api/installation', d),
  admin: {
    connexion: (identifiant, motDePasse) => appel('POST', '/api/admin/connexion', { identifiant, motDePasse }),
    deconnexion: () => appel('POST', '/api/admin/deconnexion', {}),
    moi: () => appel('GET', '/api/admin/moi'),
    cliniques: () => appel('GET', '/api/admin/cliniques'),
    creerClinique: (d) => appel('POST', '/api/admin/cliniques', d),
    journal: () => appel('GET', '/api/admin/journal'),
  },
};

// lireImage lit un fichier choisi par l'utilisateur et renvoie son contenu
// en base64 (sans l'en-tête « data: »).
export function lireImage(fichier, tailleMax = 300 * 1024) {
  return new Promise((resoudre, rejeter) => {
    if (fichier.size > tailleMax) {
      rejeter(new Error('Le logo est trop lourd : 300 Ko au maximum.'));
      return;
    }
    const lecteur = new FileReader();
    lecteur.onload = () => resoudre(String(lecteur.result).split(',')[1] ?? '');
    lecteur.onerror = () => rejeter(new Error("L'image n'a pas pu être lue."));
    lecteur.readAsDataURL(fichier);
  });
}

// Montants : séparateur de milliers à la française, sans décimales.
const nombre = new Intl.NumberFormat('fr-FR', { maximumFractionDigits: 0 });
export const montant = (n, monnaie) => `${nombre.format(n)} ${monnaieCourte(monnaie)}`;
export const monnaieCourte = (m) => ({ CDF: 'FC', XAF: 'FCFA', XOF: 'FCFA', USD: '$' })[m] ?? m ?? '';

export const initiales = (nom) =>
  nom.split(/\s+/).filter(Boolean).slice(0, 2).map((m) => m[0].toUpperCase()).join('');
