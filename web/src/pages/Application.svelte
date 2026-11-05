<script>
  import { api } from '../lib/api.js';
  import Abonnement from './Abonnement.svelte';
  import VerificationMiseAJour from '../lib/VerificationMiseAJour.svelte';

  // Ce qui concerne le logiciel lui-même, à part des réglages de la
  // clinique : l'abonnement à kassMedical+ et la mise à jour.
  let { onSessionPerdue } = $props();

  const onglets = [
    { id: 'abonnement', titre: 'Abonnement' },
    { id: 'maj', titre: 'Mise à jour' },
  ];
  let onglet = $state('abonnement');

  function gerer(e) {
    if (e.statut === 401) {
      onSessionPerdue(e.message);
      return true;
    }
    return false;
  }
</script>

<div class="onglets" role="tablist">
  {#each onglets as o (o.id)}
    <button role="tab" aria-selected={onglet === o.id} class:actif={onglet === o.id} onclick={() => (onglet = o.id)}>
      {o.titre}
    </button>
  {/each}
</div>

{#if onglet === 'abonnement'}
  <Abonnement onErreur={gerer} />
{:else}
  <VerificationMiseAJour charger={api.miseAJour} {onSessionPerdue} />
{/if}
