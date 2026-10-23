<script>
  import { api } from '../lib/api.js';
  import Marque from '../lib/Marque.svelte';

  let { config, onInstalle } = $props();

  // En service Windows, le code n'est demandé qu'aux autres ordinateurs,
  // qui ne peuvent pas le voir : ils doivent passer par le serveur.
  let surUnAutrePoste = $derived(config?.service && config?.codeRequis);

  let code = $state('');
  let nomComplet = $state('');
  let identifiant = $state('');
  let motDePasse = $state('');
  let confirmation = $state('');
  let erreur = $state('');
  let envoi = $state(false);

  async function envoyer(ev) {
    ev.preventDefault();
    erreur = '';
    if (motDePasse !== confirmation) {
      erreur = 'Les deux mots de passe ne sont pas identiques.';
      return;
    }
    envoi = true;
    try {
      await api.installation({ code, identifiant, nomComplet, motDePasse });
      onInstalle();
    } catch (e) {
      erreur = e.message;
    } finally {
      envoi = false;
    }
  }
</script>

<div class="page-seule">
  {#if surUnAutrePoste}
    <div class="carte boite large pile">
      <Marque />
      <h1>Bienvenue dans kassMedical+</h1>
      {#if config?.enLigne}
        <p>
          Le compte administrateur kassMedical+ se crée sur le serveur lui-même. Connectez-vous au serveur
          (Bureau à distance), puis ouvrez <code>https://127.0.0.1{location.port ? ':' + location.port : ''}</code> dans son navigateur.
        </p>
      {:else}
        <p>
          Le compte administrateur kassMedical+ se crée sur l'ordinateur où kassMedical+ est installé. Ouvrez
          l'icône <strong>kassMedical+</strong> du bureau de cet ordinateur.
        </p>
      {/if}
    </div>
  {:else}
  <form class="carte boite large" onsubmit={envoyer}>
    <Marque />
    <h1>Bienvenue dans kassMedical+</h1>
    <p class="sous-titre">
      Créez le compte administrateur kassMedical+. C'est avec lui que vous créerez les cliniques clientes.
    </p>
    {#if erreur}<p class="alerte" role="alert">{erreur}</p>{/if}

    {#if config?.codeRequis !== false}
    <label class="champ">
      Code d'installation
      <!-- svelte-ignore a11y_autofocus -->
      <input id="code" class="mono" bind:value={code} placeholder="123-456" required autofocus />
      <span class="aide">Il est affiché dans la fenêtre noire de kassMedical+, sur l'ordinateur où il tourne.</span>
    </label>
    {/if}
    <div class="grille-champs">
      <label class="champ">Nom complet <input id="nom" bind:value={nomComplet} autocomplete="name" required /></label>
      <label class="champ">
        Identifiant
        <input id="identifiant" bind:value={identifiant} autocomplete="username" required />
      </label>
      <label class="champ">
        Mot de passe
        <input id="mdp" type="password" bind:value={motDePasse} autocomplete="new-password" required />
        <span class="aide">8 caractères au moins, dont un chiffre.</span>
      </label>
      <label class="champ">
        Confirmer le mot de passe
        <input id="mdp2" type="password" bind:value={confirmation} autocomplete="new-password" required />
      </label>
    </div>
    <button type="submit" disabled={envoi}>{envoi ? 'Création…' : 'Créer mon compte administrateur'}</button>
  </form>
  {/if}
</div>
