// Appels à l'API du serveur kassMedical+.

export class ErreurAPI extends Error {
  constructor(statut, message, donnees = {}) {
    super(message);
    this.statut = statut;
    this.donnees = donnees; // tout le corps de la réponse (par ex. les doublons)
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
  if (!rep.ok) throw new ErreurAPI(rep.status, donnees.erreur || 'Erreur inattendue.', donnees);
  return donnees;
}

// envoyerFichier envoie un fichier tel quel, avec son type : jamais comme
// un formulaire.
async function envoyerFichier(chemin, fichier) {
  let rep;
  try {
    rep = await fetch(chemin, {
      method: 'POST',
      headers: { 'Content-Type': fichier.type || 'application/octet-stream' },
      body: fichier,
    });
  } catch {
    throw new ErreurAPI(0, "Le serveur kassMedical+ ne répond pas. Vérifiez qu'il est bien démarré.");
  }
  const donnees = await rep.json().catch(() => ({}));
  if (!rep.ok) throw new ErreurAPI(rep.status, donnees.erreur || 'Erreur inattendue.');
  return donnees;
}

export const api = {
  config: () => appel('GET', '/api/config'),
  pays: () => appel('GET', '/api/pays'),
  connexion: (clinique, identifiant, motDePasse) =>
    appel('POST', '/api/connexion', { clinique, identifiant, motDePasse }),
  codeDistance: (jeton, code) => appel('POST', '/api/connexion/code', { jeton, code }),
  deconnexion: () => appel('POST', '/api/deconnexion', {}),
  moi: () => appel('GET', '/api/moi'),
  module: (id) => appel('GET', `/api/modules/${encodeURIComponent(id)}`),
  journal: () => appel('GET', '/api/journal'),
  statistiques: (mois = '') => appel('GET', `/api/statistiques${mois ? '?mois=' + mois : ''}`),
  statistiquesGroupe: (mois = '') => appel('GET', `/api/statistiques/groupe${mois ? '?mois=' + mois : ''}`),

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
  personnelGroupe: () => appel('GET', '/api/parametres/personnel/groupe'),
  donnerAcces: (c) => appel('POST', '/api/parametres/personnel/groupe', c),

  // Dossier patient
  patients: {
    chercher: (q, inactifs = false) =>
      appel('GET', `/api/patients?q=${encodeURIComponent(q)}${inactifs ? '&inactifs=1' : ''}`),
    creer: (identite, forcer = false) => appel('POST', '/api/patients', { ...identite, forcer }),
    lire: (id) => appel('GET', `/api/patients/${id}`),
    // Patients des autres sites du groupe (multi-sites).
    groupe: (q) => appel('GET', `/api/patients/groupe?q=${encodeURIComponent(q)}`),
    reprendre: (site, ligne) => appel('POST', '/api/patients/groupe/reprendre', { site, ligne }),
    modifier: (id, identite) => appel('PUT', `/api/patients/${id}`, identite),
    activer: (id, actif) => appel('PUT', `/api/patients/${id}/actif`, { actif }),
    priseEnCharge: (id, organismeId, matricule) =>
      appel('POST', `/api/patients/${id}/prise-en-charge`, { organismeId, matricule }),
    medical: (id, infos) => appel('PUT', `/api/patients/${id}/medical`, infos),
    ajouterAllergie: (id, a) => appel('POST', `/api/patients/${id}/allergies`, a),
    activerAllergie: (id, aid, actif) => appel('PUT', `/api/patients/${id}/allergies/${aid}`, { actif }),
    constantes: (id, c) => appel('POST', `/api/patients/${id}/constantes`, c),
    activerDocument: (id, did, actif) => appel('PUT', `/api/patients/${id}/documents/${did}`, { actif }),
    ajouterDocument: (id, fichier, description) =>
      envoyerFichier(`/api/patients/${id}/documents?${new URLSearchParams({ nom: fichier.name, description })}`, fichier),
    examens: (id) => appel('GET', `/api/patients/${id}/examens`),
    // Accès du patient à son espace
    acces: (id) => appel('GET', `/api/patients/${id}/acces`),
    donnerCode: (id) => appel('POST', `/api/patients/${id}/acces`, {}),
    retirerAcces: (id) => appel('DELETE', `/api/patients/${id}/acces`),
  },

  // Espace patient (le patient connecté)
  espacePatient: {
    connexion: (clinique, numero, code) => appel('POST', '/api/patient/connexion', { clinique, numero, code }),
    deconnexion: () => appel('POST', '/api/patient/deconnexion', {}),
    moi: () => appel('GET', '/api/patient/moi'),
    dossier: () => appel('GET', '/api/patient/dossier'),
    facture: (id) => appel('GET', `/api/patient/factures/${id}`),
    payer: (id, d) => appel('POST', `/api/patient/factures/${id}/mobile`, d),
    suivrePaiement: (ref) => appel('GET', `/api/patient/mobile/${encodeURIComponent(ref)}`),
    appel: (rdvId) => appel('POST', `/api/patient/rendez-vous/${rdvId}/appel`, {}),
  },

  // Rendez-vous et file d'attente
  accueil: {
    references: () => appel('GET', '/api/accueil/references'),
    file: (jour = '') => appel('GET', `/api/accueil/file${jour ? `?jour=${jour}` : ''}`),
    arrivee: (a) => appel('POST', '/api/accueil/file', a),
    statutPassage: (id, statut) => appel('PUT', `/api/accueil/file/${id}/statut`, { statut }),
    reorienter: (id, o) => appel('PUT', `/api/accueil/file/${id}/orientation`, o),
    agenda: (jour, filtre = {}) => {
      const q = new URLSearchParams({ jour });
      for (const [k, v] of Object.entries(filtre)) if (v) q.set(k, v);
      return appel('GET', `/api/accueil/agenda?${q}`);
    },
    prendreRendezVous: (r) => appel('POST', '/api/accueil/rendez-vous', r),
    statutRendezVous: (id, statut) => appel('PUT', `/api/accueil/rendez-vous/${id}/statut`, { statut }),
  },

  // Consultations (médecins)
  consultations: {
    tableau: () => appel('GET', '/api/consultations'),
    references: () => appel('GET', '/api/consultations/references'),
    cim10: (q) => appel('GET', `/api/consultations/cim10?q=${encodeURIComponent(q)}`),
    commencer: (patientId, passageId = null) => appel('POST', '/api/consultations', { patientId, passageId }),
    commencerTeleconsultation: (rdvId) => appel('POST', `/api/teleconsultations/${rdvId}/debut`, {}),
    lire: (id) => appel('GET', `/api/consultations/${id}`),
    appel: (id) => appel('POST', `/api/consultations/${id}/appel`, {}),
    enregistrer: (id, sections) => appel('PUT', `/api/consultations/${id}`, sections),
    diagnostics: (id, liste) => appel('PUT', `/api/consultations/${id}/diagnostics`, liste),
    demanderExamen: (id, d) => appel('POST', `/api/consultations/${id}/examens`, d),
    annulerExamen: (id, eid) => appel('POST', `/api/consultations/${id}/examens/${eid}/annulation`, {}),
    demanderAvis: (id, medecinId, question) => appel('POST', `/api/consultations/${id}/avis`, { medecinId, question }),
    repondreAvis: (avisId, reponse) => appel('POST', `/api/avis/${avisId}/reponse`, { reponse }),
    cloturer: (id, sortir) => appel('POST', `/api/consultations/${id}/cloture`, { sortir }),
    produits: (q) => appel('GET', `/api/consultations/produits?q=${encodeURIComponent(q)}`),
    ordonnance: (id, lignes) => appel('PUT', `/api/consultations/${id}/ordonnance`, lignes),
  },

  // Ordonnance imprimable (médecin et pharmacien)
  ordonnance: (id) => appel('GET', `/api/ordonnances/${id}`),

  // Pharmacie (étape 7)
  pharmacie: {
    tableau: () => appel('GET', '/api/pharmacie'),
    produits: (q = '', inactifs = false) =>
      appel('GET', `/api/pharmacie/produits?q=${encodeURIComponent(q)}${inactifs ? '&inactifs=1' : ''}`),
    produit: (id) => appel('GET', `/api/pharmacie/produits/${id}`),
    enregistrerProduit: (p) => (p.id ? appel('PUT', `/api/pharmacie/produits/${p.id}`, p) : appel('POST', '/api/pharmacie/produits', p)),
    catalogueDeDepart: () => appel('POST', '/api/pharmacie/catalogue-de-depart', {}),
    ajusterLot: (id, quantite, motif) => appel('PUT', `/api/pharmacie/lots/${id}`, { quantite, motif }),
    livraisons: () => appel('GET', '/api/pharmacie/livraisons'),
    livrer: (l) => appel('POST', '/api/pharmacie/livraisons', l),
    delivrer: (id, lignes) => appel('POST', `/api/pharmacie/ordonnances/${id}/delivrance`, lignes),
    vendre: (v) => appel('POST', '/api/pharmacie/ventes', v),
  },

  // Laboratoire et imagerie (étape 8)
  laboratoire: {
    tableau: (type) => appel('GET', `/api/laboratoire?type=${type}`),
    bon: (consultation, type) => appel('GET', `/api/laboratoire/bons/${consultation}/${type}`),
    prendre: (consultation, type) => appel('POST', `/api/laboratoire/bons/${consultation}/${type}/prise-en-charge`, {}),
    resultats: (consultation, type, saisies, valider) =>
      appel('PUT', `/api/laboratoire/bons/${consultation}/${type}/resultats`, { saisies, valider }),
    ajouterImage: (analyse, fichier) =>
      envoyerFichier(`/api/laboratoire/analyses/${analyse}/images?${new URLSearchParams({ nom: fichier.name })}`, fichier),
    retirerImage: (analyse, image) => appel('DELETE', `/api/laboratoire/analyses/${analyse}/images/${image}`),
    catalogue: () => appel('GET', '/api/laboratoire/catalogue'),
    enregistrerExamen: (e) => (e.id ? appel('PUT', `/api/laboratoire/catalogue/${e.id}`, e) : appel('POST', '/api/laboratoire/catalogue', e)),
  },

  // Hospitalisation (étape 12)
  hospitalisation: {
    carte: () => appel('GET', '/api/hospitalisation'),
    sejour: (id) => appel('GET', `/api/hospitalisation/sejours/${id}`),
    admettre: (a) => appel('POST', '/api/hospitalisation/sejours', a),
    transferer: (id, litId, motif) => appel('POST', `/api/hospitalisation/sejours/${id}/transfert`, { litId, motif }),
    sortie: (id, mode, note) => appel('POST', `/api/hospitalisation/sejours/${id}/sortie`, { mode, note }),
    etatLit: (id, statut, note) => appel('PUT', `/api/hospitalisation/lits/${id}/statut`, { statut, note }),
    dossier: (id, jour = '') => appel('GET', `/api/hospitalisation/sejours/${id}/dossier${jour ? '?jour=' + jour : ''}`),
    prescrire: (id, p) => appel('POST', `/api/hospitalisation/sejours/${id}/traitement`, p),
    arreter: (id) => appel('POST', `/api/hospitalisation/traitement/${id}/arret`, {}),
    noterPrise: (id, prise) => appel('POST', `/api/hospitalisation/traitement/${id}/prises`, prise),
    observer: (id, o) => appel('POST', `/api/hospitalisation/sejours/${id}/observations`, o),
    compteRendu: (id) => appel('GET', `/api/hospitalisation/comptes-rendus/${id}`),
    enregistrerCompteRendu: (sejourId, c) =>
      c.id ? appel('PUT', `/api/hospitalisation/comptes-rendus/${c.id}`, c) : appel('POST', `/api/hospitalisation/sejours/${sejourId}/comptes-rendus`, c),
    enregistrerModele: (m) => appel('POST', '/api/hospitalisation/modeles-operatoires', m),
  },

  // Facturation et caisse (étape 9)
  caisse: {
    tableau: () => appel('GET', '/api/caisse'),
    taux: (taux) => appel('PUT', '/api/caisse/taux', { taux }),
    patients: (q) => appel('GET', `/api/caisse/patients?q=${encodeURIComponent(q)}`),
    patient: (id) => appel('GET', `/api/caisse/patients/${id}`),
    vente: (id) => appel('GET', `/api/caisse/ventes/${id}`),
    tarifs: (q) => appel('GET', `/api/caisse/tarifs?q=${encodeURIComponent(q)}`),
    factures: (filtre = {}) => appel('GET', `/api/caisse/factures?${new URLSearchParams(filtre)}`),
    facturer: (f) => appel('POST', '/api/caisse/factures', f),
    facture: (id) => appel('GET', `/api/caisse/factures/${id}`),
    encaisser: (id, p) => appel('POST', `/api/caisse/factures/${id}/paiements`, p),
    annuler: (id, motif) => appel('POST', `/api/caisse/factures/${id}/annulation`, { motif }),
    mobile: (id, d) => appel('POST', `/api/caisse/factures/${id}/mobile`, d),
    suivreMobile: (id) => appel('GET', `/api/caisse/mobile/${id}`),
    cloture: () => appel('GET', '/api/caisse/cloture'),
    cloturer: (c) => appel('POST', '/api/caisse/cloture', c),
    organismes: (mois) => appel('GET', `/api/caisse/releves?mois=${mois}`),
    releve: (id, mois) => appel('GET', `/api/caisse/releves/${id}?mois=${mois}`),
  },
  remiseMax: (remiseMax) => appel('PUT', '/api/parametres/caisse', { remiseMax }),
  accesDistance: (autorise) => appel('PUT', '/api/parametres/acces-distance', { autorise }),
  medecinsDistance: (autorise) => appel('PUT', '/api/parametres/medecins-distance', { autorise }),
  marqueSite: (marque) => appel('PUT', '/api/parametres/marque-site', { marque }),

  // Paiement mobile : compte pawaPay de la clinique (directeur)
  paiement: {
    lire: () => appel('GET', '/api/parametres/paiement'),
    enregistrer: (c) => appel('PUT', '/api/parametres/paiement', c),
    retirer: () => appel('DELETE', '/api/parametres/paiement'),
    essayer: (p) => appel('POST', '/api/parametres/paiement/essai', p),
    suivre: (id) => appel('GET', `/api/parametres/paiement/essai/${id}`),
    espacePatient: (actif) => appel('PUT', '/api/parametres/paiement/espace-patient', { actif }),
  },

  // Abonnement à kassMedical+, payé par Mobile Money (directeur)
  abonnement: {
    lire: () => appel('GET', '/api/abonnement'),
    payer: (mois, telephone) => appel('POST', '/api/abonnement/paiement', { mois, telephone }),
    suivre: (ref) => appel('GET', `/api/abonnement/paiement/${encodeURIComponent(ref)}`),
  },

  // Import des données existantes (directeur)
  champsImport: () => appel('GET', '/api/parametres/import'),
  // Sauvegarde MedicoSoft (.psc) : envoyée telle quelle, sans type de tableur.
  // contenu = le fichier déjà lu en mémoire (Blob).
  importerMedicoSoft: (nom, contenu, essai) =>
    envoyerFichier(`/api/parametres/import/medicosoft?${new URLSearchParams({ nom, essai: essai ? '1' : '0' })}`,
      new Blob([contenu], { type: 'application/octet-stream' })),
  importer: (quoi, fichier, essai) =>
    envoyerFichier(`/api/parametres/import/${quoi}?${new URLSearchParams({ nom: fichier.name, essai: essai ? '1' : '0' })}`, fichier),

  // Mise à jour du programme (directeur)
  miseAJour: (verifier) => appel('GET', '/api/mise-a-jour' + (verifier ? '?verifier=1' : '')),
  installerMiseAJour: () => appel('POST', '/api/mise-a-jour/installation', {}),
  synchro: () => appel('GET', '/api/synchro'),

  // Espace administrateur kassMedical+
  installation: (d) => appel('POST', '/api/installation', d),
  admin: {
    connexion: (identifiant, motDePasse) => appel('POST', '/api/admin/connexion', { identifiant, motDePasse }),
    code: (jeton, code) => appel('POST', '/api/admin/connexion/code', { jeton, code }),
    deconnexion: () => appel('POST', '/api/admin/deconnexion', {}),
    moi: () => appel('GET', '/api/admin/moi'),
    cliniques: () => appel('GET', '/api/admin/cliniques'),
    creerClinique: (d) => appel('POST', '/api/admin/cliniques', d),
    activerClinique: (code, desactivee) =>
      appel('PUT', `/api/admin/cliniques/${encodeURIComponent(code)}/activation`, { desactivee }),
    supprimerClinique: (code, confirmation) =>
      appel('DELETE', `/api/admin/cliniques/${encodeURIComponent(code)}`, { confirmation }),
    journal: () => appel('GET', '/api/admin/journal'),
    monMotDePasse: (actuel, nouveau) => appel('PUT', '/api/admin/mot-de-passe', { actuel, nouveau }),
    // Comptes d'une clinique : nouveau mot de passe en cas d'oubli
    comptes: (code) => appel('GET', `/api/admin/cliniques/${encodeURIComponent(code)}/comptes`),
    reinitialiser: (code, id, motDePasse) =>
      appel('POST', `/api/admin/cliniques/${encodeURIComponent(code)}/comptes/${id}/mot-de-passe`, { motDePasse }),
    miseAJour: (verifier) => appel('GET', '/api/admin/mise-a-jour' + (verifier ? '?verifier=1' : '')),
    installerMiseAJour: () => appel('POST', '/api/admin/mise-a-jour/installation', {}),
    // Liaison d'une clinique avec le serveur en ligne (serveur de la clinique)
    liaison: (code) => appel('GET', `/api/admin/cliniques/${encodeURIComponent(code)}/liaison`),
    lier: (code, adresse, cle) => appel('PUT', `/api/admin/cliniques/${encodeURIComponent(code)}/liaison`, { adresse, cle }),
    delier: (code) => appel('DELETE', `/api/admin/cliniques/${encodeURIComponent(code)}/liaison`),
    envoyer: (code) => appel('POST', `/api/admin/cliniques/${encodeURIComponent(code)}/liaison/envoi`, {}),
    // Abonnements (serveur en ligne)
    abonnements: () => appel('GET', '/api/admin/abonnements'),
    creerAbonnement: (code, nom) => appel('POST', '/api/admin/abonnements', { code, nom }),
    nouvelleCle: (code) => appel('POST', `/api/admin/abonnements/${encodeURIComponent(code)}/cle`, {}),
    suspendre: (code, suspendue, motif = '') =>
      appel('POST', `/api/admin/abonnements/${encodeURIComponent(code)}/suspension`, { suspendue, motif }),
    tarif: (code, t) => appel('PUT', `/api/admin/abonnements/${encodeURIComponent(code)}/tarif`, t),
    paiement: () => appel('GET', '/api/admin/paiement'),
    enregistrerPaiement: (c) => appel('PUT', '/api/admin/paiement', c),
    retirerPaiement: () => appel('DELETE', '/api/admin/paiement'),
    rangerSite: (code, groupe) => appel('PUT', `/api/admin/abonnements/${encodeURIComponent(code)}/groupe`, { groupe }),
    groupes: () => appel('GET', '/api/admin/groupes'),
    creerGroupe: (g) => appel('POST', '/api/admin/groupes', g),
    modifierGroupe: (id, g) => appel('PUT', `/api/admin/groupes/${id}`, g),
    supprimerGroupe: (id) => appel('DELETE', `/api/admin/groupes/${id}`),
    suspendreGroupe: (id, suspendue, motif = '') => appel('POST', `/api/admin/groupes/${id}/suspension`, { suspendue, motif }),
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
// Montant en monnaie secondaire (le dollar) : deux décimales au plus.
const nombreDevise = new Intl.NumberFormat('fr-FR', { maximumFractionDigits: 2 });
export const montantDevise = (n, monnaie) => `${nombreDevise.format(n)} ${monnaieCourte(monnaie)}`;
export const monnaieCourte = (m) => ({ CDF: 'FC', XAF: 'FCFA', XOF: 'FCFA', USD: '$' })[m] ?? m ?? '';

export const initiales = (nom) =>
  nom.split(/\s+/).filter(Boolean).slice(0, 2).map((m) => m[0].toUpperCase()).join('');

// Dates : « 12/04/1988 » et « 20/10/2026 14:05 », à l'heure de l'ordinateur.
const formatDate = new Intl.DateTimeFormat('fr-FR', { dateStyle: 'short' });
const formatDateHeure = new Intl.DateTimeFormat('fr-FR', { dateStyle: 'short', timeStyle: 'short' });
export const date = (d) => (d ? formatDate.format(new Date(d.length === 10 ? d + 'T00:00:00' : d)) : '—');
export const dateHeure = (d) => (d ? formatDateHeure.format(new Date(d)) : '—');

export const age = (a) => (a < 0 ? 'âge inconnu' : a === 0 ? 'moins d’un an' : a === 1 ? '1 an' : `${a} ans`);

export const taille = (octets) =>
  octets < 1024 * 1024 ? `${Math.max(1, Math.round(octets / 1024))} Ko` : `${(octets / 1024 / 1024).toFixed(1).replace('.', ',')} Mo`;

// Heure « 10:30 » d'une date-heure locale AAAA-MM-JJTHH:MM ou RFC 3339.
export const heure = (d) =>
  d.length === 16 ? d.slice(11) : new Date(d).toLocaleTimeString('fr-FR', { hour: '2-digit', minute: '2-digit' });

// Durée écoulée depuis une date RFC 3339 : « 25 min », « 1 h 05 ».
export function depuis(d, maintenant = Date.now()) {
  const min = Math.max(0, Math.floor((maintenant - new Date(d)) / 60000));
  return min < 60 ? `${min} min` : `${Math.floor(min / 60)} h ${String(min % 60).padStart(2, '0')}`;
}

// Jour local AAAA-MM-JJ décalé de n jours.
export function decalerJour(jour, n) {
  const d = new Date(jour + 'T12:00:00');
  d.setDate(d.getDate() + n);
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
}

const formatJourLong = new Intl.DateTimeFormat('fr-FR', { weekday: 'long', day: 'numeric', month: 'long' });
export const jourLong = (jour) => formatJourLong.format(new Date(jour + 'T12:00:00'));
export const majuscule = (t) => t.charAt(0).toUpperCase() + t.slice(1);
