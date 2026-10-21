<script>
  // Liaison d'une clinique avec le serveur en ligne de kassMedical+,
  // réglée depuis l'espace administrateur du serveur de la clinique.
  import { onMount } from 'svelte';
  import { api, dateHeure } from './api.js';

  let { clinique, onFermer, onSessionPerdue } = $props();

  let etat = $state(null);
  let adresse = $state('');
  let cle = $state('');
  let erreur = $state('');
  let envoi = $state('');
  let confirmerArret = $state(false);

  onMount(async () => {
    try {
      etat = await api.admin.liaison(clinique.code);
      adresse = etat.adresse;
    } catch (e) {
      gerer(e);
    }
  });

  function gerer(e) {
    if (e.statut === 401) onSessionPerdue?.(e.message);
    else erreur = e.message;
  }

  async function faire(quoi, appel) {
    erreur = '';
    envoi = quoi;
    try {
      etat = await appel();
      cle = '';
      confirmerArret = false;
    } catch (e) {
      gerer(e);
    } finally {
      envoi = '';
    }
  }

  const lier = (ev) => {
    ev.preventDefault();
    faire('lier', () => api.admin.lier(clinique.code, adresse, cle));
  };
</script>

<section class="panneau" aria-label="Serveur en ligne de {clinique.nom}">
  <div class="entete">
    <div class="pile">
      <h2>Serveur en ligne : {clinique.nom}</h2>
      <p class="petit" style="margin:0">
        La clinique garde ses données ici et en envoie une copie au serveur en ligne toutes les 30 secondes, dès qu'internet
        est là.
      </p>
    </div>
    <button class="discret petit-bouton" onclick={onFermer}>Fermer</button>
  </div>

  {#if erreur}<p class="alerte" role="alert">{erreur}</p>{/if}

  {#if etat}
    {#if etat.suspendue}
      <p class="alerte">
        <strong>Clinique suspendue par kassMedical+.</strong> Le personnel ne peut plus se connecter. Motif : {etat.motif}
      </p>
    {/if}

    {#if etat.liee}
      <dl class="grille-champs" style="margin:0">
        <div><dt class="etiquette">Adresse</dt><dd class="mono" style="margin:0">{etat.adresse}</dd></div>
        <div><dt class="etiquette">Dernier envoi complet</dt><dd style="margin:0">{etat.derniereSynchro ? dateHeure(etat.derniereSynchro) : 'Pas encore'}</dd></div>
        <div><dt class="etiquette">En attente d'envoi</dt><dd style="margin:0">{etat.enAttente} {etat.enAttente > 1 ? 'lignes' : 'ligne'}</dd></div>
      </dl>
      {#if etat.derniereErreur}
        <p class="alerte" role="alert" style="margin:0">Dernier essai : {etat.derniereErreur}</p>
      {:else if etat.enAttente === 0}
        <p class="succes" style="margin:0">Tout est envoyé.</p>
      {/if}
      <div class="rangee">
        <button class="petit-bouton" disabled={!!envoi} onclick={() => faire('envoi', () => api.admin.envoyer(clinique.code))}>
          {envoi === 'envoi' ? 'Envoi…' : 'Envoyer maintenant'}
        </button>
        {#if confirmerArret}
          <span class="petit">Plus rien ne partira vers le serveur en ligne.</span>
          <button class="petit-bouton danger" disabled={!!envoi} onclick={() => faire('arret', () => api.admin.delier(clinique.code))}>
            Confirmer l'arrêt
          </button>
          <button class="petit-bouton discret" onclick={() => (confirmerArret = false)}>Annuler</button>
        {:else}
          <button class="petit-bouton discret" onclick={() => (confirmerArret = true)}>Arrêter la liaison</button>
        {/if}
      </div>
      <details>
        <summary class="petit">Changer l'adresse ou la clé</summary>
        {@render formulaire()}
      </details>
    {:else}
      <p class="petit" style="margin:0">
        Pas encore reliée. Créez l'abonnement sur le serveur en ligne : il vous donne une clé de liaison à coller ici.
      </p>
      {@render formulaire()}
    {/if}
  {/if}
</section>

{#snippet formulaire()}
  <form class="pile" onsubmit={lier} style="margin-top:0.75rem">
    <div class="grille-champs">
      <label class="champ">
        Adresse du serveur en ligne
        <input id="l-adresse" class="mono" bind:value={adresse} placeholder="https://en-ligne.kassmedical.com" required />
      </label>
      <label class="champ">
        Clé de liaison
        <input id="l-cle" class="mono" bind:value={cle} placeholder="{clinique.code}.…" autocomplete="off" required />
        <span class="aide">Elle commence par le code de la clinique.</span>
      </label>
    </div>
    <div><button type="submit" disabled={!!envoi}>{envoi === 'lier' ? 'Liaison et premier envoi…' : 'Relier et envoyer'}</button></div>
  </form>
{/snippet}
