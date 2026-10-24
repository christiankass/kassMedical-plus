<script>
  import { onMount } from 'svelte';
  import { api, initiales, montant } from '../lib/api.js';
  import Icone from '../lib/Icone.svelte';

  let { moi } = $props();

  // Le directeur voit les chiffres du jour en haut du tableau de bord.
  let chiffres = $state(null);
  onMount(() => {
    if (moi.modules.some((m) => m.id === 'statistiques')) api.statistiques().then((t) => (chiffres = t)).catch(() => {});
  });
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

{#if chiffres}
  <section class="chiffres-jour" aria-labelledby="titre-chiffres">
    <div class="entete-chiffres">
      <h2 id="titre-chiffres">Aujourd'hui dans la clinique</h2>
      <a href="#/module/statistiques">Voir toutes les statistiques</a>
    </div>
    <div class="compteurs">
      <a class="compteur vif vif-consultations" href="#/module/statistiques"><span class="titre">Consultations</span><span class="chiffre">{chiffres.aujourdhui.consultations}</span></a>
      <a class="compteur vif vif-patients" href="#/module/statistiques"><span class="titre">Patients reçus</span><span class="chiffre">{chiffres.aujourdhui.patients}</span></a>
      <a class="compteur vif vif-encaisse" href="#/module/statistiques"><span class="titre">Encaissé</span><span class="chiffre montant-stat">{montant(chiffres.aujourdhui.encaisse, chiffres.monnaie)}</span></a>
      <a class="compteur vif vif-lits" href="#/module/statistiques"><span class="titre">Lits occupés</span><span class="chiffre">{chiffres.lits.occupes} <small>/ {chiffres.lits.actifs}</small></span></a>
      <a class="compteur vif vif-stock" href="#/module/statistiques">
        <span class="titre">Médicaments à commander</span>
        <span class="chiffre">{chiffres.stock.ruptures.length}</span>
      </a>
    </div>
  </section>
{/if}

<p class="sous-titre">Voici les parties de kassMedical+ auxquelles votre rôle donne accès.</p>

<div class="grille">
  {#each moi.modules as m (m.id)}
    <a class="carte tuile vif vif-{m.id}" href="#/module/{m.id}">
      <span class="pastille"><Icone nom={m.id} taille={32} /></span>
      <h3>{m.titre}</h3>
      <p>{m.description}</p>
    </a>
  {:else}
    <p>Aucun module n'est disponible pour votre rôle.</p>
  {/each}
</div>
