<script>
  import { onMount } from 'svelte';
  import { dateHeure } from './api.js';
  import { maj, lireMiseAJour } from './miseajour.svelte.js';

  // Partie « Mise à jour » des paramètres : la version installée et un
  // bouton pour chercher tout de suite une nouvelle version, sans attendre
  // la vérification automatique. L'installation se fait depuis le bandeau.
  let { charger, onSessionPerdue } = $props();

  let verifiee = $state(false);

  onMount(() => {
    if (!maj.etat) lireMiseAJour(charger, false, onSessionPerdue);
  });

  async function verifier() {
    await lireMiseAJour(charger, true, onSessionPerdue);
    verifiee = true;
  }
</script>

<section class="carte pile" style="gap:1rem">
  <h2>Mise à jour de kassMedical+</h2>
  <dl class="infos-maj">
    <dt>Version installée</dt>
    <dd class="mono">{maj.etat?.actuelle ? `n° ${maj.etat.actuelle}` : '—'}</dd>
    <dt>Dernière vérification</dt>
    <dd>{dateHeure(maj.etat?.verifieLe)}</dd>
  </dl>

  {#if maj.erreur}
    <p class="alerte" role="alert" style="margin:0">{maj.erreur}</p>
  {:else if maj.etat?.erreur}
    <p class="alerte" role="alert" style="margin:0">La vérification n'a pas abouti : {maj.etat.erreur}</p>
  {:else if maj.etat?.disponible}
    <p class="info" role="status" style="margin:0">
      <strong>La version n° {maj.etat.disponible.numero} est disponible.</strong>
      Pour l'installer, cliquez sur « Installer maintenant » dans le bandeau en haut de la page.
    </p>
  {:else if verifiee}
    <p class="succes" role="status" style="margin:0">kassMedical+ est à jour.</p>
  {/if}

  <div>
    <button class="secondaire" onclick={verifier} disabled={maj.verification || maj.etat?.enCours}>
      {maj.verification ? 'Vérification…' : 'Rechercher une mise à jour'}
    </button>
  </div>
  {#if maj.etat && !maj.etat.actuelle}
    <p class="petit">Cette version a été construite à la main : elle ne se met pas à jour toute seule.</p>
  {/if}
</section>
