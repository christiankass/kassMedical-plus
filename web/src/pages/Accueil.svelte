<script>
  import { initiales } from '../lib/api.js';
  import Icone from '../lib/Icone.svelte';

  let { moi } = $props();
  const aujourdhui = new Date().toLocaleDateString('fr-FR', { weekday: 'long', day: 'numeric', month: 'long', year: 'numeric' });
</script>

<section class="bienvenue">
  <span class="avatar grand" aria-hidden="true">{initiales(moi.utilisateur.nomComplet)}</span>
  <div class="pile" style="gap:0.2rem">
    <p class="date">{aujourdhui}</p>
    <h1>Bonjour {moi.utilisateur.nomComplet}</h1>
    <p>{moi.libelleRole} · {moi.clinique.nom}</p>
  </div>
</section>

<p class="sous-titre">Voici les parties de kassMedical+ auxquelles votre rôle donne accès.</p>

<div class="grille">
  {#each moi.modules as m (m.id)}
    <a class="carte tuile" href="#/module/{m.id}">
      <span class="pastille"><Icone nom={m.id} taille={26} /></span>
      <h3>{m.titre}</h3>
      <p>{m.description}</p>
    </a>
  {:else}
    <p>Aucun module n'est disponible pour votre rôle.</p>
  {/each}
</div>
