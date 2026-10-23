<script>
  import { onMount } from 'svelte';
  import { api, age, date, dateHeure } from '../lib/api.js';

  // Compte rendu opératoire au format A4, avec l'en-tête de la clinique.
  // La boîte de dialogue d'impression s'ouvre toute seule.
  let { id } = $props();

  let d = $state(null);
  let erreur = $state('');

  onMount(async () => {
    try {
      d = await api.hospitalisation.compteRendu(id);
      setTimeout(() => window.print(), 300);
    } catch (e) {
      erreur = e.message;
    }
  });

  let c = $derived(d?.compteRendu);
  let s = $derived(d?.sejour);
  let k = $derived(d?.clinique);
</script>

<svelte:head><title>Compte rendu opératoire</title></svelte:head>

{#if erreur}
  <p class="alerte" style="margin:2rem">{erreur}</p>
{:else if c}
  <div class="rangee ne-pas-imprimer" style="justify-content:center;padding:1rem">
    <button onclick={() => window.print()}>Imprimer</button>
    <button class="discret" onclick={() => window.close()}>Fermer</button>
  </div>
  <article class="impression">
    <header class="entete-clinique">
      {#if k.logo}<img src="/api/logo/{k.code}" alt="" />{/if}
      <div>
        <strong style="font-size:1.15rem">{k.nom}</strong>
        {#if k.adresse}<div>{k.adresse}</div>{/if}
        {#if k.telephone}<div>Tél. {k.telephone}</div>{/if}
      </div>
    </header>

    <div class="rangee" style="justify-content:space-between;align-items:flex-start">
      <div>
        <h1>Compte rendu opératoire</h1>
        <div>{s.service} · séjour <span class="mono">{s.numero}</span></div>
      </div>
      <div style="text-align:right">
        <div>Opéré{s.patient.sexe === 'F' ? 'e' : ''} le {date(c.dateOperation)}</div>
        {#if c.heureDebut}<div class="petit">de {c.heureDebut}{c.heureFin ? ` à ${c.heureFin}` : ''}</div>{/if}
      </div>
    </div>

    <div>
      <strong>{s.patient.nomComplet}</strong>
      <span class="petit">
        · {s.patient.sexe === 'F' ? 'Femme' : 'Homme'}{s.patient.age >= 0 ? `, ${age(s.patient.age)}` : ''} · dossier {s.patient.numero}
      </span>
    </div>

    <div class="bloc-cr">
      <span class="etiquette">Équipe</span>
      <div>
        Chirurgien : <strong>{c.chirurgien}</strong>{c.aides ? ` · Aide(s) : ${c.aides}` : ''}{c.anesthesiste ? ` · Anesthésiste : ${c.anesthesiste}` : ''}{c.instrumentiste ? ` · Instrumentiste : ${c.instrumentiste}` : ''}
      </div>
    </div>
    <div class="bloc-cr"><span class="etiquette">Indication</span><div class="texte-libre">{c.indication}</div></div>
    <div class="bloc-cr"><span class="etiquette">Acte réalisé</span><div><strong>{c.acte}</strong> · {c.anesthesie}</div></div>
    <div class="bloc-cr"><span class="etiquette">Déroulement</span><div class="texte-libre">{c.deroulement}</div></div>
    {#if c.suites}<div class="bloc-cr"><span class="etiquette">Suites et consignes</span><div class="texte-libre">{c.suites}</div></div>{/if}

    <footer class="rangee" style="justify-content:space-between;margin-top:2rem">
      <span class="petit">Rédigé le {dateHeure(c.modifieLe ?? c.creeLe)}</span>
      <span>Signature : {c.chirurgien}</span>
    </footer>
  </article>
{/if}
