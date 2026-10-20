<script>
  import { onMount } from 'svelte';
  import { api } from '../lib/api.js';
  import FileAttente from './FileAttente.svelte';
  import Agenda from './Agenda.svelte';

  // Module « Rendez-vous et file d'attente » : deux pages, la file du jour
  // (#/module/rendez-vous) et l'agenda (#/module/rendez-vous/agenda).
  let { sous = '', onSessionPerdue } = $props();

  let refs = $state(null);
  let erreur = $state('');

  onMount(async () => {
    try {
      refs = await api.accueil.references();
    } catch (e) {
      if (!gerer(e)) erreur = e.message;
    }
  });

  function gerer(e) {
    if (e.statut === 401) {
      onSessionPerdue(e.message);
      return true;
    }
    return false;
  }
</script>

<div class="entete">
  <h1>{sous === 'agenda' ? 'Agenda' : "File d'attente"}</h1>
  <nav class="onglets onglets-liens" aria-label="Pages du module">
    <a href="#/module/rendez-vous" class:actif={sous !== 'agenda'}>File du jour</a>
    <a href="#/module/rendez-vous/agenda" class:actif={sous === 'agenda'}>Agenda</a>
  </nav>
</div>

{#if erreur}
  <p class="alerte" role="alert">{erreur}</p>
{:else if refs}
  {#if sous === 'agenda'}
    <Agenda {refs} {gerer} />
  {:else}
    <FileAttente {refs} {gerer} />
  {/if}
{/if}
