<script>
  import { onMount } from 'svelte';
  import { api } from '../lib/api.js';
  import Marque from '../lib/Marque.svelte';
  import CodeQR from '../lib/CodeQR.svelte';

  let { message = '', onConnecte } = $props();

  let config = $state(null);
  let clinique = $state('');
  let identifiant = $state('');
  let motDePasse = $state('');
  let erreur = $state('');
  let envoi = $state(false);
  let champMotDePasse = $state();
  // Sur le serveur en ligne, le directeur tape ensuite le code de son téléphone.
  let etape = $state(null);
  let code = $state('');

  // Le code de la clinique et l'identifiant sont retenus sur cette machine :
  // seul le mot de passe est redemandé.
  const CLE = 'km-derniere-connexion';
  function lireSouvenir() {
    try {
      return JSON.parse(localStorage.getItem(CLE)) ?? {};
    } catch {
      return {};
    }
  }
  function retenir() {
    try {
      localStorage.setItem(CLE, JSON.stringify({ clinique, identifiant }));
    } catch {}
  }

  onMount(async () => {
    const souvenir = lireSouvenir();
    clinique = souvenir.clinique ?? '';
    identifiant = souvenir.identifiant ?? '';
    try {
      config = await api.config();
      if (config.clinique) clinique = config.clinique.code;
    } catch (e) {
      erreur = e.message;
    }
    if (identifiant) champMotDePasse?.focus();
  });

  async function envoyer(ev) {
    ev.preventDefault();
    erreur = '';
    envoi = true;
    try {
      const rep = await api.connexion(clinique, identifiant, motDePasse);
      retenir();
      motDePasse = '';
      if (rep.etape) {
        etape = rep.etape;
        code = '';
      } else {
        onConnecte(rep);
      }
    } catch (e) {
      erreur = e.message;
      motDePasse = '';
    } finally {
      envoi = false;
    }
  }

  async function verifierCode(ev) {
    ev.preventDefault();
    erreur = '';
    envoi = true;
    try {
      const moi = await api.codeDistance(etape.jeton, code.replace(/\s/g, ''));
      etape = null;
      onConnecte(moi);
    } catch (e) {
      erreur = e.message;
      code = '';
      // Délai dépassé ou compte bloqué : on repart du mot de passe.
      if (e.statut === 429 || e.message.startsWith('Le délai')) etape = null;
    } finally {
      envoi = false;
    }
  }
</script>

<div class="page-seule">
  {#if etape}
  <form class="carte boite" onsubmit={verifierCode}>
    <Marque />
    <h1>Double vérification</h1>
    {#if etape.configurer}
      <p class="sous-titre">Première connexion depuis internet : reliez votre téléphone à votre compte.</p>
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
    {#if erreur}<p class="alerte" role="alert">{erreur}</p>{/if}
    <label class="champ">
      Code à 6 chiffres
      <!-- svelte-ignore a11y_autofocus -->
      <input id="code-distance" class="code-2fa mono" bind:value={code} inputmode="numeric" autocomplete="one-time-code" maxlength="7" required autofocus />
    </label>
    <button type="submit" disabled={envoi}>{envoi ? 'Vérification…' : 'Vérifier'}</button>
    <p class="lien-bas"><button type="button" class="lien-bouton" onclick={() => { etape = null; erreur = ''; }}>Revenir au mot de passe</button></p>
  </form>
  {:else}
  <form class="carte boite" onsubmit={envoyer}>
    <Marque />
    {#if config?.clinique}
      {#if config.clinique.logo}
        <img class="logo-clinique" src="/api/logo/{config.clinique.code}" alt="Logo de {config.clinique.nom}" />
      {/if}
      <p class="sous-titre">{config.clinique.nom}</p>
    {/if}

    {#if config?.enLigne}
      <p class="sous-titre">Accès depuis internet : le directeur (en lecture seule) et les médecins, pour leurs téléconsultations.</p>
    {/if}
    {#if message}<p class="info">{message}</p>{/if}
    {#if erreur}<p class="alerte" role="alert">{erreur}</p>{/if}

    {#if config && !config.clinique}
      <label class="champ">
        Code de la clinique
        <input id="clinique" bind:value={clinique} autocomplete="organization" required />
        <span class="aide">Donné par kassMedical+ à l'ouverture de votre clinique.</span>
      </label>
    {/if}
    <label class="champ">
      Identifiant
      <!-- svelte-ignore a11y_autofocus -->
      <input id="identifiant" bind:value={identifiant} autocomplete="username" required autofocus />
    </label>
    <label class="champ">
      Mot de passe
      <input id="mot-de-passe" bind:this={champMotDePasse} type="password" bind:value={motDePasse} autocomplete="current-password" required />
    </label>
    <button type="submit" disabled={envoi}>{envoi ? 'Connexion…' : 'Se connecter'}</button>

    {#if config?.demo}
      <div class="demo">
        <strong>Mode démonstration</strong>
        <p>Identifiants : directeur, medecin, infirmier, accueil, laborantin, pharmacien, caissier.<br />
          Mot de passe : <code>demo2026</code></p>
      </div>
    {/if}
    <p class="lien-bas"><a href="#/patient">Vous êtes patient ? Votre espace patient</a></p>
  </form>
  {/if}
</div>
