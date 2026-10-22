<script>
  import { onMount } from 'svelte';
  import { api, age, date, dateHeure } from '../lib/api.js';

  // Impression d'un bon : les étiquettes des tubes, ou la fiche de
  // résultats au format A4 avec l'en-tête de la clinique.
  let { consultationId, type, mode } = $props();

  let d = $state(null);
  let erreur = $state('');

  onMount(async () => {
    try {
      d = await api.laboratoire.bon(consultationId, type);
      setTimeout(() => window.print(), 300);
    } catch (e) {
      erreur = e.message;
    }
  });

  let b = $derived(d?.bon);
  let c = $derived(d?.clinique);
  let valides = $derived(b?.lignes.filter((l) => l.etat === 'valide') ?? []);
  let pris = $derived(b?.lignes.filter((l) => l.analyseId) ?? []);
  let prelevement = $derived(pris.map((l) => l.prisLe).sort()[0]);
  let validation = $derived(valides.map((l) => l.valideLe).sort().at(-1));
  let validePar = $derived([...new Set(valides.map((l) => l.validePar))].join(', '));
  const signes = { haut: '↑', bas: '↓', anormal: '*' };
</script>

<svelte:head><title>{mode === 'etiquettes' ? 'Étiquettes' : 'Résultats'} {b?.numero ?? ''}</title></svelte:head>

{#if erreur}
  <p class="alerte" style="margin:2rem">{erreur}</p>
{:else if b}
  <div class="rangee ne-pas-imprimer" style="justify-content:center;padding:1rem">
    <button onclick={() => window.print()}>Imprimer</button>
    <button class="discret" onclick={() => window.close()}>Fermer</button>
  </div>

  {#if mode === 'etiquettes'}
    <!-- Une étiquette par examen : un tube chacun. -->
    <div class="planche-etiquettes">
      {#each pris as l (l.analyseId)}
        <div class="etiquette-tube">
          <strong class="nom">{b.patient.nomComplet}</strong>
          <span>{b.patient.sexe}{b.patient.age >= 0 ? ` · ${age(b.patient.age)}` : ''} · {b.patient.numero}</span>
          <span class="numero-tube mono">{b.numero}</span>
          <span><strong>{l.code || l.libelle}</strong> · {date(l.prisLe)}</span>
        </div>
      {/each}
    </div>
  {:else}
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
        <h1>{type === 'labo' ? "Résultats d'analyses" : "Compte rendu d'imagerie"}</h1>
        <div style="text-align:right">
          <div class="mono">N° {b.numero}</div>
          <div class="petit">{type === 'labo' ? 'Prélèvement' : 'Examen'} : {dateHeure(prelevement)}</div>
        </div>
      </div>

      <div class="fiche-patient">
        <div><strong>{b.patient.nomComplet}</strong></div>
        <div class="petit">
          {b.patient.sexe === 'F' ? 'Femme' : 'Homme'}{b.patient.age >= 0 ? `, ${age(b.patient.age)}` : ''} · dossier {b.patient.numero} · prescrit par {b.medecin}
        </div>
      </div>

      {#each valides as l (l.analyseId)}
        <section class="examen-imprime">
          <h2>{l.libelle}</h2>
          {#if l.resultats.length}
            <table>
              <thead><tr><th>Paramètre</th><th>Résultat</th><th>Unité</th><th>Valeurs normales</th></tr></thead>
              <tbody>
                {#each l.resultats as r (r.parametre)}
                  <tr class:hors-norme={r.anormal}>
                    <td>{r.parametre}</td>
                    <td class="mono"><strong>{r.valeur}</strong> {signes[r.anormal] ?? ''}</td>
                    <td>{r.unite}</td>
                    <td class="mono">{r.normale}</td>
                  </tr>
                {/each}
              </tbody>
            </table>
          {/if}
          {#if l.commentaire}
            <p style="white-space:pre-wrap;margin:0.5rem 0 0">
              {#if type === 'labo'}<strong>Conclusion :</strong>{' '}{/if}{l.commentaire}
            </p>
          {/if}
        </section>
      {/each}
      {#if valides.length < b.lignes.length}
        <p class="petit">D'autres examens de ce bon ne sont pas encore validés : ils paraîtront sur une prochaine fiche.</p>
      {/if}
      {#if type === 'labo' && valides.some((l) => l.resultats.some((r) => r.anormal))}
        <p class="petit">↑ au-dessus des valeurs normales · ↓ en dessous · * résultat anormal</p>
      {/if}

      <div class="signature">
        <div>Validé par {validePar}{validation ? `, le ${dateHeure(validation)}` : ''}</div>
        <div class="petit">Signature et cachet</div>
      </div>
      <footer class="pied">Fiche établie avec kassMedical+</footer>
    </article>
  {/if}
{:else}
  <p class="centre">Chargement…</p>
{/if}
