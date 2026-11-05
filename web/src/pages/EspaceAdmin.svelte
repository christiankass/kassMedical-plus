<script>
  import { onMount } from 'svelte';
  import { api, initiales, lireImage, monnaieCourte } from '../lib/api.js';
  import Marque from '../lib/Marque.svelte';
  import Journal from './Journal.svelte';
  import MiseAJour from '../lib/MiseAJour.svelte';
  import VerificationMiseAJour from '../lib/VerificationMiseAJour.svelte';
  import Liaison from '../lib/Liaison.svelte';
  import ComptesClinique from '../lib/ComptesClinique.svelte';
  import MonMotDePasse from '../lib/MonMotDePasse.svelte';
  import Abonnements from './Abonnements.svelte';
  import Icone from '../lib/Icone.svelte';
  import CodeQR from '../lib/CodeQR.svelte';

  // Sur le serveur en ligne, on gère les abonnements au lieu des cliniques.
  let { enLigne = false } = $props();

  let chargement = $state(true);
  let moi = $state(null);
  let message = $state('');
  let vue = $state('cliniques');

  // Connexion
  let identifiant = $state('');
  let motDePasse = $state('');
  let erreurConnexion = $state('');
  // Double vérification : après le mot de passe, le code de l'appli.
  let etape = $state(null);
  let code = $state('');

  // Cliniques
  let cliniques = $state([]);
  let pays = $state([]);
  let erreur = $state('');
  let formulaire = $state(null);
  let creee = $state(null);
  let envoi = $state(false);
  let codeModifie = false;
  let reglee = $state(null); // clinique dont on règle la liaison
  let comptesDe = $state(null); // clinique dont on gère les comptes
  let aSupprimer = $state(null); // { clinique, confirmation, erreur }
  let messageCliniques = $state('');
  let erreurCliniques = $state('');

  async function changerActivation(c, desactivee) {
    messageCliniques = erreurCliniques = '';
    try {
      await api.admin.activerClinique(c.code, desactivee);
      await charger();
      messageCliniques = desactivee
        ? `${c.nom} est désactivée : plus personne ne peut s'y connecter. Ses données sont gardées.`
        : `${c.nom} est réactivée.`;
    } catch (e) {
      if (!perdue(e)) erreurCliniques = e.message;
    }
  }

  async function supprimer(ev) {
    ev.preventDefault();
    const c = aSupprimer.clinique;
    try {
      await api.admin.supprimerClinique(c.code, aSupprimer.confirmation);
      aSupprimer = null;
      await charger();
      messageCliniques = `${c.nom} est supprimée. Son fichier est rangé dans le dossier « corbeille » du serveur.`;
    } catch (e) {
      if (!perdue(e)) aSupprimer.erreur = e.message;
    }
  }

  onMount(async () => {
    try {
      moi = await api.admin.moi();
      await charger();
    } catch {
      moi = null;
    } finally {
      chargement = false;
    }
  });

  async function charger() {
    if (enLigne) return;
    [cliniques, pays] = await Promise.all([api.admin.cliniques(), api.pays()]);
  }

  function perdue(e) {
    if (e.statut === 401) {
      moi = null;
      message = e.message;
      return true;
    }
    return false;
  }

  async function connecter(ev) {
    ev.preventDefault();
    erreurConnexion = '';
    try {
      ({ etape } = await api.admin.connexion(identifiant, motDePasse));
      code = '';
      message = '';
    } catch (e) {
      erreurConnexion = e.message;
    } finally {
      motDePasse = '';
    }
  }

  async function verifierCode(ev) {
    ev.preventDefault();
    erreurConnexion = '';
    try {
      moi = await api.admin.code(etape.jeton, code);
      etape = null;
      await charger();
    } catch (e) {
      erreurConnexion = e.message;
      code = '';
      // Délai dépassé ou compte bloqué : on repart du mot de passe.
      if (e.statut === 429 || e.message.startsWith('Le délai')) etape = null;
    }
  }

  function recommencer() {
    etape = null;
    erreurConnexion = '';
  }

  async function deconnecter() {
    try {
      await api.admin.deconnexion();
    } catch {}
    moi = null;
    message = 'Vous êtes déconnecté.';
  }

  function nouvelle() {
    creee = null;
    reglee = null;
    comptesDe = null;
    erreur = '';
    codeModifie = false;
    formulaire = { nom: '', code: '', pays: 'CD', logo: '', directeur: { nomComplet: '', identifiant: 'directeur', motDePasse: '' } };
  }

  // Le code est proposé à partir du nom tant que l'administrateur ne l'a
  // pas modifié lui-même : les initiales et 4 chiffres, par exemple
  // « Clinique Bon Berger » donne « BB4827 ». Lettres et chiffres
  // mêlés (choix de christian, 24/10/2026).
  let chiffres = String(Math.floor(1000 + Math.random() * 9000));
  function proposerCode() {
    if (codeModifie) return;
    const mots = formulaire.nom
      .toUpperCase()
      .normalize('NFD')
      .replace(/[\u0300-\u036f]/g, '')
      .replace(/^(CLINIQUE|CENTRE|HOPITAL|POLYCLINIQUE)\s+(DE\s+LA\s+|DU\s+|DE\s+|DES\s+)?/, '')
      .split(/[^A-Z0-9]+/)
      .filter(Boolean);
    const lettres = mots.length > 1 ? mots.map((m) => m[0]).join('').slice(0, 4) : (mots[0] ?? '').replace(/[0-9]/g, '').slice(0, 4);
    formulaire.code = lettres ? lettres + chiffres : '';
  }

  async function choisirLogo(ev) {
    erreur = '';
    const fichier = ev.currentTarget.files[0];
    if (!fichier) return;
    try {
      formulaire.logo = await lireImage(fichier);
    } catch (e) {
      erreur = e.message;
      ev.currentTarget.value = '';
    }
  }

  async function creer(ev) {
    ev.preventDefault();
    erreur = '';
    envoi = true;
    try {
      const c = await api.admin.creerClinique(formulaire);
      creee = { ...c, identifiant: formulaire.directeur.identifiant };
      formulaire = null;
      await charger();
    } catch (e) {
      if (!perdue(e)) erreur = e.message;
    } finally {
      envoi = false;
    }
  }
</script>

{#if chargement}
  <p class="centre">Chargement…</p>
{:else if !moi && etape}
  <div class="page-seule">
    <form class="carte boite" onsubmit={verifierCode}>
      <Marque href="#/admin" />
      <h1>Double vérification</h1>
      {#if etape.configurer}
        <p class="sous-titre">Première fois : reliez votre téléphone à votre compte.</p>
        <ol class="etapes-2fa">
          <li>Installez sur votre téléphone <strong>Google Authenticator</strong> ou <strong>Microsoft Authenticator</strong>.</li>
          <li>Dans l'appli, touchez <strong>+</strong> puis <strong>Scanner un code QR</strong>, et photographiez ce code :</li>
        </ol>
        <div class="qr-2fa"><CodeQR texte={etape.lien} taille={180} titre="Code QR à photographier avec l'appli" /></div>
        <p class="petit">Pas d'appareil photo ? Choisissez « Saisir une clé » et tapez : <code class="mono cle-2fa">{etape.secret.match(/.{1,4}/g).join(' ')}</code></p>
        <ol class="etapes-2fa" start="3"><li>Tapez ci-dessous le code à 6 chiffres que l'appli affiche maintenant.</li></ol>
      {:else}
        <p class="sous-titre">Tapez le code à 6 chiffres affiché dans l'appli de votre téléphone.</p>
      {/if}
      {#if erreurConnexion}<p class="alerte" role="alert">{erreurConnexion}</p>{/if}
      <label class="champ">
        Code à 6 chiffres
        <!-- svelte-ignore a11y_autofocus -->
        <input id="admin-code" class="code-2fa mono" bind:value={code} inputmode="numeric" autocomplete="one-time-code" maxlength="7" required autofocus />
      </label>
      <button type="submit">Vérifier</button>
      <p class="lien-bas"><button type="button" class="lien-bouton" onclick={recommencer}>Revenir au mot de passe</button></p>
    </form>
  </div>
{:else if !moi}
  <div class="page-seule">
    <form class="carte boite" onsubmit={connecter}>
      <Marque href="#/admin" />
      <h1>Espace administrateur</h1>
      <p class="sous-titre">Réservé à l'équipe kassMedical+.</p>
      {#if message}<p class="info">{message}</p>{/if}
      {#if erreurConnexion}<p class="alerte" role="alert">{erreurConnexion}</p>{/if}
      <label class="champ">
        Identifiant
        <!-- svelte-ignore a11y_autofocus -->
        <input id="admin-identifiant" bind:value={identifiant} autocomplete="username" required autofocus />
      </label>
      <label class="champ">
        Mot de passe
        <input id="admin-mdp" type="password" bind:value={motDePasse} autocomplete="current-password" required />
      </label>
      <button type="submit">Se connecter</button>
      {#if !enLigne}
        <!-- Le serveur en ligne n'a pas d'écran de connexion des cliniques. -->
        <p class="lien-bas"><a href="#/">Retour à la connexion des cliniques</a></p>
      {/if}
    </form>
  </div>
{:else}
  <div class="cadre">
    <nav class="menu" aria-label="Menu administrateur">
      <Marque href="#/admin" />
      <p class="clinique">{enLigne ? 'Serveur en ligne' : 'Administration'}</p>
      <a class="lien" href="#/admin" class:actif={vue === 'cliniques'} onclick={() => (vue = 'cliniques')}><Icone nom={enLigne ? 'en-ligne' : 'cliniques'} />{enLigne ? 'Cliniques abonnées' : 'Cliniques clientes'}</a>
      <a class="lien" href="#/admin" class:actif={vue === 'journal'} onclick={() => (vue = 'journal')}><Icone nom="journal" />Journal</a>
      <a class="lien" href="#/admin" class:actif={vue === 'maj'} onclick={() => (vue = 'maj')}><Icone nom="mise-a-jour" />Mise à jour</a>
    </nav>
    <div class="principal">
      <header class="barre">
        <div class="qui">
          <span class="avatar" aria-hidden="true">{initiales(moi.utilisateur.nomComplet)}</span>
          <div><strong>{moi.utilisateur.nomComplet}</strong><span class="role">Administrateur kassMedical+</span></div>
        </div>
        <div class="rangee" style="gap:0.25rem">
          <button class="discret" onclick={() => (vue = 'mdp')}>Mon mot de passe</button>
          <button class="discret" onclick={deconnecter}>Se déconnecter</button>
        </div>
      </header>
      <main>
        <MiseAJour charger={api.admin.miseAJour} installer={api.admin.installerMiseAJour} onSessionPerdue={(m) => perdue({ statut: 401, message: m })} />
        {#if vue === 'mdp'}
          <MonMotDePasse changer={api.admin.monMotDePasse} onSessionPerdue={(m) => perdue({ statut: 401, message: m })} />
        {:else if vue === 'maj'}
          <div class="pile">
            <h1>Mise à jour</h1>
            <p class="sous-titre">kassMedical+ cherche les nouvelles versions tout seul ; vous pouvez aussi vérifier maintenant.</p>
          </div>
          <VerificationMiseAJour charger={api.admin.miseAJour} onSessionPerdue={(m) => perdue({ statut: 401, message: m })} />
        {:else if vue === 'journal'}
          <div class="pile">
            <h1>Journal de la plateforme</h1>
            <p class="sous-titre">Connexions des administrateurs, cliniques, abonnements et suspensions.</p>
          </div>
          <Journal charger={api.admin.journal} onSessionPerdue={(m) => perdue({ statut: 401, message: m })} />
        {:else if enLigne}
          <Abonnements onSessionPerdue={(m) => perdue({ statut: 401, message: m })} />
        {:else}
          <div class="entete">
            <div class="pile">
              <h1>Cliniques clientes</h1>
              <p class="sous-titre">Vous voyez les informations générales des cliniques, jamais les dossiers des patients.</p>
            </div>
            {#if !formulaire}<button onclick={nouvelle}>Nouvelle clinique</button>{/if}
          </div>

          {#if creee}
            <div class="succes" role="status">
              <strong>{creee.nom} est créée.</strong> Donnez au directeur ces informations pour sa première connexion :
              code de la clinique <code>{creee.code}</code>, identifiant <code>{creee.identifiant}</code>, et le mot de
              passe que vous avez choisi. Il pourra ensuite paramétrer sa clinique.
            </div>
          {/if}

          {#if formulaire}
            <form class="panneau" onsubmit={creer}>
              <h2>Nouvelle clinique</h2>
              {#if erreur}<p class="alerte" role="alert">{erreur}</p>{/if}
              <div class="grille-champs">
                <label class="champ">
                  Nom de la clinique
                  <input id="c-nom" bind:value={formulaire.nom} oninput={proposerCode} required />
                </label>
                <label class="champ">
                  Code de la clinique
                  <input id="c-code" class="mono" bind:value={formulaire.code} oninput={() => (codeModifie = true)} maxlength="12" required />
                  <span class="aide">Le personnel le tape pour se connecter. De 4 à 12 lettres et chiffres mêlés, par exemple BB2026.</span>
                </label>
                <label class="champ">
                  Pays
                  <select id="c-pays" bind:value={formulaire.pays}>
                    {#each pays as p (p.code)}
                      <option value={p.code}>
                        {p.nom} ({monnaieCourte(p.monnaie)}{p.monnaieSecondaire ? ` et ${monnaieCourte(p.monnaieSecondaire)}` : ''})
                      </option>
                    {/each}
                  </select>
                </label>
                <label class="champ">
                  Logo (facultatif)
                  <input id="c-logo" type="file" accept="image/png,image/jpeg,image/webp" onchange={choisirLogo} />
                  <span class="aide">PNG, JPEG ou WebP, 300 Ko au maximum.</span>
                </label>
              </div>
              <span class="etiquette">Premier compte : le directeur</span>
              <div class="grille-champs">
                <label class="champ">Nom complet <input id="d-nom" bind:value={formulaire.directeur.nomComplet} required /></label>
                <label class="champ">Identifiant <input id="d-identifiant" bind:value={formulaire.directeur.identifiant} required /></label>
                <label class="champ">
                  Mot de passe provisoire
                  <input id="d-mdp" type="text" bind:value={formulaire.directeur.motDePasse} autocomplete="off" required />
                  <span class="aide">8 caractères au moins, dont un chiffre.</span>
                </label>
              </div>
              <div class="rangee">
                <button type="submit" disabled={envoi}>{envoi ? 'Création…' : 'Créer la clinique'}</button>
                <button type="button" class="discret" onclick={() => (formulaire = null)}>Annuler</button>
              </div>
            </form>
          {/if}

          {#if comptesDe}
            {#key comptesDe.code}
              <ComptesClinique clinique={comptesDe} onFermer={() => (comptesDe = null)} onSessionPerdue={(m) => perdue({ statut: 401, message: m })} />
            {/key}
          {/if}

          {#if messageCliniques}<p class="succes" role="status">{messageCliniques}</p>{/if}
          {#if erreurCliniques}<p class="alerte" role="alert">{erreurCliniques}</p>{/if}

          {#if aSupprimer}
            <form class="panneau" onsubmit={supprimer}>
              <h2>Supprimer {aSupprimer.clinique.nom}</h2>
              <p class="petit" style="margin:0">
                La clinique disparaît de la liste et son code ne marche plus. Son fichier de données n'est pas effacé : il
                est rangé dans le dossier « corbeille » du serveur, pour rattraper une erreur. La copie gardée sur le
                serveur en ligne n'est pas touchée.
              </p>
              {#if aSupprimer.erreur}<p class="alerte" role="alert">{aSupprimer.erreur}</p>{/if}
              <label class="champ">
                Pour confirmer, tapez le code de la clinique : <strong class="mono">{aSupprimer.clinique.code}</strong>
                <input id="s-confirmation" class="mono" bind:value={aSupprimer.confirmation} autocomplete="off" required />
              </label>
              <div class="rangee">
                <button type="submit" class="danger">Supprimer la clinique</button>
                <button type="button" class="discret" onclick={() => (aSupprimer = null)}>Annuler</button>
              </div>
            </form>
          {/if}

          {#if reglee}
            {#key reglee.code}
              <Liaison clinique={reglee} onFermer={() => (reglee = null)} onSessionPerdue={(m) => perdue({ statut: 401, message: m })} />
            {/key}
          {/if}

          <div class="tableau">
            <table>
              <thead>
                <tr><th>Clinique</th><th>Code</th><th>Pays</th><th>Monnaie</th><th class="nombre">Comptes actifs</th><th></th></tr>
              </thead>
              <tbody>
                {#each cliniques as c (c.code)}
                  <tr>
                    <td><strong>{c.nom}</strong>{#if c.desactivee} <span class="puce">Désactivée</span>{/if}</td>
                    <td class="mono">{c.code}</td>
                    <td>{c.nomPays || '—'}</td>
                    <td>{monnaieCourte(c.monnaie)}{c.monnaieSecondaire ? ` + ${monnaieCourte(c.monnaieSecondaire)}` : ''}</td>
                    <td class="nombre">{c.comptes}</td>
                    <td class="actions">
                      <button class="petit-bouton discret" aria-expanded={comptesDe?.code === c.code} onclick={() => { formulaire = null; reglee = null; comptesDe = c; }}>
                        Comptes
                      </button>
                      <button class="petit-bouton discret" aria-expanded={reglee?.code === c.code} onclick={() => { formulaire = null; comptesDe = null; reglee = c; }}>
                        Serveur en ligne
                      </button>
                      {#if c.desactivee}
                        <button class="petit-bouton" onclick={() => changerActivation(c, false)}>Réactiver</button>
                        <button class="petit-bouton danger" onclick={() => { formulaire = comptesDe = reglee = null; aSupprimer = { clinique: c, confirmation: '', erreur: '' }; }}>
                          Supprimer
                        </button>
                      {:else}
                        <button class="petit-bouton discret" onclick={() => changerActivation(c, true)}>Désactiver</button>
                      {/if}
                    </td>
                  </tr>
                {:else}
                  <tr><td colspan="6" class="vide">Aucune clinique pour l'instant. Cliquez sur « Nouvelle clinique » pour créer la première.</td></tr>
                {/each}
              </tbody>
            </table>
          </div>
        {/if}
      </main>
    </div>
  </div>
{/if}
