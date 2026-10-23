<script>
  import { api, date, montant } from '../lib/api.js';

  // Relevé mensuel des organismes conventionnés : la part qu'ils doivent
  // pour chaque facture de leurs membres.
  let { monnaie, onOuvrir, onErreur } = $props();

  const ceMois = new Date().toLocaleDateString('sv-SE').slice(0, 7);
  let mois = $state(ceMois);
  let organismes = $state(null);
  let choisi = $state(null);
  let releve = $state(null);

  $effect(() => {
    const m = mois;
    if (!/^\d{4}-\d{2}$/.test(m)) return;
    releve = null;
    api.caisse
      .organismes(m)
      .then((l) => (organismes = l))
      .catch(onErreur);
  });

  $effect(() => {
    const m = mois;
    const o = choisi;
    if (!o || !/^\d{4}-\d{2}$/.test(m)) return;
    api.caisse
      .releve(o, m)
      .then((d) => (releve = d.releve))
      .catch(onErreur);
  });

  const libelleMois = (m) => new Date(m + '-15T12:00:00').toLocaleDateString('fr-FR', { month: 'long', year: 'numeric' });
</script>

<div class="pile">
  <div class="recherche">
    <label class="champ" style="grid-auto-flow:column;align-items:center">Mois <input id="r-mois" type="month" bind:value={mois} max={ceMois} /></label>
  </div>

  {#if organismes}
    <div class="tableau">
      <table>
        <thead><tr><th>Organisme</th><th class="nombre">Factures</th><th class="nombre">Part due</th><th></th></tr></thead>
        <tbody>
          {#each organismes as o (o.id)}
            <tr>
              <td><strong>{o.nom}</strong>{#if o.telephone}<br /><span class="petit">{o.telephone}</span>{/if}</td>
              <td class="nombre mono">{o.nombre}</td>
              <td class="nombre mono">{montant(o.total, monnaie)}</td>
              <td><button class="petit-bouton" class:secondaire={choisi !== o.id} onclick={() => (choisi = o.id)} disabled={!o.nombre}>Voir le relevé</button></td>
            </tr>
          {:else}
            <tr><td colspan="4" class="vide">Aucun organisme conventionné. Le directeur les ajoute dans Paramètres.</td></tr>
          {/each}
        </tbody>
      </table>
    </div>
  {/if}

  {#if releve}
    <section class="carte pile">
      <div class="entete">
        <div>
          <h2>Relevé de {releve.organisme.nom}</h2>
          <p class="petit" style="margin:0">{libelleMois(releve.mois)} · {releve.lignes.length} {releve.lignes.length > 1 ? 'factures' : 'facture'}</p>
        </div>
        <a class="bouton secondaire petit-bouton" href="#/imprimer/releve/{releve.organisme.id}/{releve.mois}" target="_blank" rel="noopener">Imprimer le relevé</a>
      </div>
      <div class="tableau">
        <table>
          <thead><tr><th>Date</th><th>Facture</th><th>Patient</th><th>Matricule</th><th class="nombre">Montant</th><th class="nombre">Part due</th></tr></thead>
          <tbody>
            {#each releve.lignes as l (l.factureId)}
              <tr>
                <td>{date(l.date)}</td>
                <td><button class="discret petit-bouton mono" onclick={() => onOuvrir(l.factureId)}>{l.numero}</button></td>
                <td>{l.patient} <span class="mono petit">{l.numeroPatient}</span></td>
                <td class="mono">{l.matricule || '—'}</td>
                <td class="nombre mono">{montant(l.montant, monnaie)}</td>
                <td class="nombre mono">{montant(l.partOrganisme, monnaie)} <span class="petit">({l.taux} %)</span></td>
              </tr>
            {/each}
          </tbody>
          <tfoot><tr><th colspan="5">Total dû par {releve.organisme.nom}</th><th class="nombre mono">{montant(releve.organisme.total, monnaie)}</th></tr></tfoot>
        </table>
      </div>
    </section>
  {/if}
</div>
