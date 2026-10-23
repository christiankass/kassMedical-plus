<script>
  import { api, date, heure, montant } from '../lib/api.js';
  import { libellesStatut, enRetard } from '../lib/caisse.js';

  // Liste des factures (du jour par défaut), ou des restes à payer rangés
  // par date prévue.
  let { dues = false, monnaie, onOuvrir, onNouvelleProForma, onErreur } = $props();

  const aujourdhui = new Date().toLocaleDateString('sv-SE');
  let q = $state('');
  let jour = $state(dues ? '' : aujourdhui);
  let etat = $state(dues ? 'dues' : '');
  let factures = $state(null);
  let minuterie;

  $effect(() => {
    const filtre = { q, jour, etat };
    clearTimeout(minuterie);
    minuterie = setTimeout(async () => {
      try {
        factures = await api.caisse.factures(filtre);
      } catch (e) {
        onErreur(e);
      }
    }, 200);
  });

  let totalReste = $derived(factures?.reduce((s, f) => s + f.reste, 0) ?? 0);
</script>

<section class="pile">
  <div class="entete">
    <div class="recherche">
      <input id="f-q" type="search" placeholder="N° de facture, patient ou client" bind:value={q} style="min-width:16rem" />
      {#if !dues}
        <label class="champ" style="grid-auto-flow:column;align-items:center">Jour <input id="f-jour" type="date" bind:value={jour} /></label>
        <select id="f-etat" aria-label="État" bind:value={etat} style="width:auto">
          <option value="">Toutes les factures</option>
          <option value="dues">Avec un reste à payer</option>
          <option value="payees">Payées</option>
          <option value="annulees">Annulées</option>
          <option value="pro_forma">Pro forma</option>
        </select>
        {#if jour}<button class="discret petit-bouton" onclick={() => (jour = '')}>Toutes les dates</button>{/if}
      {/if}
    </div>
    {#if onNouvelleProForma}<button class="secondaire" onclick={onNouvelleProForma}>Nouvelle pro forma</button>{/if}
  </div>

  {#if dues && factures?.length}
    <p class="petit" style="margin:0">{factures.length} {factures.length > 1 ? 'factures' : 'facture'}, <strong>{montant(totalReste, monnaie)}</strong> restent à payer.</p>
  {/if}

  <div class="tableau">
    <table>
      <thead>
        <tr>
          <th>N°</th><th>Date</th><th>Patient ou client</th><th class="nombre">Part patient</th><th class="nombre">Payé</th>
          <th class="nombre">Reste</th><th>{dues ? 'Prévu le' : 'État'}</th><th></th>
        </tr>
      </thead>
      <tbody>
        {#if factures}
          {#each factures as f (f.id)}
            <tr>
              <td class="mono" style="white-space:nowrap">{f.numero}</td>
              <td>{date(f.creeLe)} <span class="petit">{heure(f.creeLe)}</span></td>
              <td>
                <strong>{f.patient || 'Client de passage'}</strong>
                {#if f.numeroPatient}<br /><span class="mono petit">{f.numeroPatient}</span>{/if}
                {#if f.organisme}<span class="petit"> · {f.organisme}</span>{/if}
              </td>
              <td class="nombre mono">{montant(f.partPatient, monnaie)}</td>
              <td class="nombre mono">{montant(f.paye, monnaie)}</td>
              <td class="nombre mono">{f.reste ? montant(f.reste, monnaie) : '—'}</td>
              <td>
                {#if dues}
                  <span class:en-retard={enRetard(f.echeance)}>{f.echeance ? date(f.echeance) : 'Non précisé'}</span>
                {:else}
                  <span class="puce st-{f.statut}">{libellesStatut[f.statut]}</span>
                {/if}
              </td>
              <td><button class="petit-bouton" class:secondaire={!f.reste} onclick={() => onOuvrir(f.id)}>{f.reste ? 'Encaisser' : 'Voir'}</button></td>
            </tr>
          {:else}
            <tr><td colspan="8" class="vide">{dues ? 'Aucun reste à payer.' : 'Aucune facture.'}</td></tr>
          {/each}
        {:else}
          <tr><td colspan="8" class="vide">Chargement…</td></tr>
        {/if}
      </tbody>
    </table>
  </div>
</section>
