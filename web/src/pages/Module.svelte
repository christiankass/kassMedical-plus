<script>
  import { onMount } from 'svelte';
  import { api } from '../lib/api.js';
  import Journal from './Journal.svelte';

  let { id, onSessionPerdue } = $props();

  let module = $state(null);
  let erreur = $state(null);

  onMount(async () => {
    try {
      module = await api.module(id);
    } catch (e) {
      if (e.statut === 401) onSessionPerdue(e.message);
      else erreur = e;
    }
  });
</script>

{#if erreur}
  <div class="carte refus">
    <h1>{erreur.statut === 403 ? 'Accès refusé' : 'Page introuvable'}</h1>
    <p>{erreur.message}</p>
    {#if erreur.statut === 403}
      <p class="petit">Cette tentative a été inscrite au journal d'audit.</p>
    {/if}
    <a href="#/">Retour à l'accueil</a>
  </div>
{:else if module}
  <h1>{module.titre}</h1>
  <p class="sous-titre">{module.description}</p>
  {#if module.id === 'journal'}
    <Journal {onSessionPerdue} />
  {:else}
    <div class="carte bientot">
      Ce module sera construit à l'<strong>étape {module.etape}</strong> du plan de développement.
    </div>
  {/if}
{/if}
