<script>
  import { onMount } from 'svelte';
  import { api } from '../lib/api.js';
  import Journal from './Journal.svelte';
  import Parametres from './Parametres.svelte';
  import Patients from './Patients.svelte';
  import Dossier from './Dossier.svelte';
  import RendezVous from './RendezVous.svelte';
  import Consultations from './Consultations.svelte';
  import Consultation from './Consultation.svelte';
  import Pharmacie from './Pharmacie.svelte';
  import Laboratoire from './Laboratoire.svelte';
  import Caisse from './Caisse.svelte';
  import Hospitalisation from './Hospitalisation.svelte';
  import Sejour from './Sejour.svelte';
  import Statistiques from './Statistiques.svelte';
  import Application from './Application.svelte';

  let { id, sous = '', moi, onSessionPerdue } = $props();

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
{:else if module?.id === 'patients' && sous}
  {#key sous}
    <Dossier id={sous} {onSessionPerdue} />
  {/key}
{:else if module?.id === 'hospitalisation' && /^\d+$/.test(sous)}
  {#key sous}
    <Sejour id={sous} {onSessionPerdue} />
  {/key}
{:else if module?.id === 'consultations' && sous}
  {#key sous}
    <Consultation id={sous} {onSessionPerdue} distance={!!moi?.distance?.medecin} />
  {/key}
{:else if module}
  {#if !['patients', 'rendez-vous', 'consultations'].includes(module.id)}
    <div class="titre-page">
      <h1>{module.titre}</h1>
      <p class="sous-titre">{module.description}</p>
    </div>
  {/if}
  {#if module.id === 'journal'}
    <Journal charger={api.journal} {onSessionPerdue} />
  {:else if module.id === 'rendez-vous'}
    <RendezVous {sous} {onSessionPerdue} />
  {:else if module.id === 'consultations'}
    <Consultations {onSessionPerdue} distance={!!moi?.distance?.medecin} />
  {:else if module.id === 'patients'}
    <Patients {onSessionPerdue} />
  {:else if module.id === 'pharmacie'}
    <Pharmacie {sous} {onSessionPerdue} />
  {:else if module.id === 'laboratoire'}
    <Laboratoire {sous} {onSessionPerdue} />
  {:else if module.id === 'caisse'}
    <Caisse {sous} {onSessionPerdue} />
  {:else if module.id === 'hospitalisation'}
    <Hospitalisation {sous} {onSessionPerdue} />
  {:else if module.id === 'statistiques'}
    <Statistiques {onSessionPerdue} />
  {:else if module.id === 'application'}
    <Application {onSessionPerdue} />
  {:else if module.id === 'parametres'}
    <Parametres {moi} {onSessionPerdue} />
  {:else}
    <div class="carte bientot">
      Ce module sera construit à l'<strong>étape {module.etape}</strong> du plan de développement.
    </div>
  {/if}
{/if}
