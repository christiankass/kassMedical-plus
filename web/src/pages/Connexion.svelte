<script>
  import { onMount } from 'svelte';
  import { api } from '../lib/api.js';

  let { message = '', onConnecte } = $props();

  let config = $state(null);
  let clinique = $state('');
  let identifiant = $state('');
  let motDePasse = $state('');
  let erreur = $state('');
  let envoi = $state(false);

  onMount(async () => {
    try {
      config = await api.config();
      if (config.clinique) clinique = config.clinique.code;
    } catch (e) {
      erreur = e.message;
    }
  });

  async function envoyer(ev) {
    ev.preventDefault();
    erreur = '';
    envoi = true;
    try {
      onConnecte(await api.connexion(clinique, identifiant, motDePasse));
    } catch (e) {
      erreur = e.message;
      motDePasse = '';
    } finally {
      envoi = false;
    }
  }
</script>

<div class="page-connexion">
  <form class="carte connexion" onsubmit={envoyer}>
    <h1 class="logo">kassMedical<span>+</span></h1>
    {#if config?.clinique}
      <p class="clinique">{config.clinique.nom}</p>
    {/if}

    {#if message}<p class="info">{message}</p>{/if}
    {#if erreur}<p class="alerte">{erreur}</p>{/if}

    {#if config && !config.clinique}
      <label>
        Code de la clinique
        <input bind:value={clinique} autocomplete="organization" required />
      </label>
    {/if}
    <label>
      Identifiant
      <!-- svelte-ignore a11y_autofocus -->
      <input bind:value={identifiant} autocomplete="username" required autofocus />
    </label>
    <label>
      Mot de passe
      <input type="password" bind:value={motDePasse} autocomplete="current-password" required />
    </label>
    <button type="submit" disabled={envoi}>{envoi ? 'Connexion…' : 'Se connecter'}</button>

    {#if config?.demo}
      <div class="demo">
        <strong>Mode démonstration</strong>
        <p>Identifiants : directeur, medecin, infirmier, accueil, laborantin, pharmacien, caissier.<br />
          Mot de passe : <code>demo2026</code></p>
      </div>
    {/if}
  </form>
</div>
