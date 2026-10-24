<script>
  import { onMount } from 'svelte';
  import { api } from '../lib/api.js';
  import Marque from '../lib/Marque.svelte';

  let { message = '', onConnecte } = $props();

  let config = $state(null);
  let clinique = $state('');
  let identifiant = $state('');
  let motDePasse = $state('');
  let erreur = $state('');
  let envoi = $state(false);
  let champMotDePasse = $state();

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
      const moi = await api.connexion(clinique, identifiant, motDePasse);
      retenir();
      onConnecte(moi);
    } catch (e) {
      erreur = e.message;
      motDePasse = '';
    } finally {
      envoi = false;
    }
  }
</script>

<div class="page-seule">
  <form class="carte boite" onsubmit={envoyer}>
    <Marque />
    {#if config?.clinique}
      {#if config.clinique.logo}
        <img class="logo-clinique" src="/api/logo/{config.clinique.code}" alt="Logo de {config.clinique.nom}" />
      {/if}
      <p class="sous-titre">{config.clinique.nom}</p>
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
    <p class="lien-bas"><a href="#/patient">Vous êtes patient ? Votre espace patient</a> · <a href="#/admin">Espace administrateur kassMedical+</a></p>
  </form>
</div>
