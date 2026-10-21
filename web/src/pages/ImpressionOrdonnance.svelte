<script>
  import { onMount } from 'svelte';
  import { api, age, date } from '../lib/api.js';

  // Ordonnance au format A4, avec l'en-tête de la clinique. La boîte de
  // dialogue d'impression s'ouvre toute seule.
  let { id } = $props();

  let d = $state(null);
  let erreur = $state('');

  onMount(async () => {
    try {
      d = await api.ordonnance(id);
      setTimeout(() => window.print(), 300);
    } catch (e) {
      erreur = e.message;
    }
  });

  let o = $derived(d?.ordonnance);
  let c = $derived(d?.clinique);
</script>

<svelte:head><title>Ordonnance</title></svelte:head>

{#if erreur}
  <p class="alerte" style="margin:2rem">{erreur}</p>
{:else if o}
  <div class="rangee ne-pas-imprimer" style="justify-content:center;padding:1rem">
    <button onclick={() => window.print()}>Imprimer</button>
    <button class="discret" onclick={() => window.close()}>Fermer</button>
  </div>
  <article class="impression">
    <header class="entete-clinique">
      {#if c.logo}<img src="/api/logo/{c.code}" alt="" />{/if}
      <div>
        <strong style="font-size:1.15rem">{c.nom}</strong>
        {#if c.adresse}<div>{c.adresse}</div>{/if}
        {#if c.telephone}<div>Tél. {c.telephone}</div>{/if}
      </div>
    </header>

    <div class="rangee" style="justify-content:space-between;align-items:flex-start">
      <div>
        <h1>Ordonnance</h1>
        <div>{o.medecin}</div>
      </div>
      <div style="text-align:right">
        <div>Le {date(o.emiseLe ?? o.creeLe)}</div>
        <div class="mono petit">N° {o.id}</div>
      </div>
    </div>

    <div>
      <strong>{o.patient.nomComplet}</strong>
      <span class="petit">
        · {o.patient.sexe === 'F' ? 'Femme' : 'Homme'}{o.patient.age >= 0 ? `, ${age(o.patient.age)}` : ''} · dossier {o.patient.numero}
      </span>
    </div>

    <ol class="medicaments">
      {#each o.lignes as l (l.id)}
        <li>
          <strong>{l.libelle}</strong>{#if l.produitId && l.quantite}<span> : {l.quantite} {l.unite}</span>{/if}
          <div>{[l.posologie, l.voie && `voie ${l.voie}`, l.duree && `pendant ${l.duree}`].filter(Boolean).join(', ')}</div>
        </li>
      {/each}
    </ol>

    {#if o.remarques}
      <div><strong>Conseils :</strong> <span style="white-space:pre-wrap">{o.remarques}</span></div>
    {/if}

    <div class="signature">
      <div>{o.medecin}</div>
      <div class="petit">Signature et cachet</div>
    </div>
    <footer class="pied">Ordonnance établie avec kassMedical+</footer>
  </article>
{:else}
  <p class="centre">Chargement…</p>
{/if}
