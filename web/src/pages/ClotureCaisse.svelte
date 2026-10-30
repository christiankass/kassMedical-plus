<script>
  import { onMount } from 'svelte';
  import { api, dateHeure, heure, montant, montantDevise, monnaieCourte } from '../lib/api.js';
  import { libellesMode } from '../lib/caisse.js';

  // Clôture de caisse : ce qui doit être dans le tiroir depuis la
  // dernière clôture, ce que le caissier a compté, et l'écart.
  let { monnaie, monnaieSecondaire, directeur, onErreur } = $props();

  let d = $state(null); // { caisse: { totaux, paiements }, clotures }
  let especes = $state('');
  let devise = $state('');
  let note = $state('');
  let erreur = $state('');
  let message = $state('');
  let envoi = $state(false);
  let voirDetail = $state(false);

  onMount(charger);

  async function charger() {
    try {
      d = await api.caisse.cloture();
    } catch (e) {
      onErreur(e);
    }
  }

  let t = $derived(d?.caisse.totaux);
  const nombre = (v) => Number(String(v).replace(',', '.')) || 0;
  let ecartEspeces = $derived(t && especes !== '' ? nombre(especes) - t.especes : null);
  let ecartDevise = $derived(t && devise !== '' ? Math.round(nombre(devise) * 100) - t.devise : null);

  async function cloturer(ev) {
    ev.preventDefault();
    erreur = message = '';
    envoi = true;
    try {
      const c = await api.caisse.cloturer({ especesComptees: Math.round(nombre(especes)), deviseComptee: nombre(devise), note });
      message =
        c.ecartEspeces === 0 && c.ecartDevise === 0
          ? 'Caisse clôturée : le tiroir est juste.'
          : `Caisse clôturée avec un écart de ${montant(c.ecartEspeces, monnaie)}${c.ecartDevise ? ` et ${montantDevise(c.ecartDevise / 100, monnaieSecondaire)}` : ''}.`;
      especes = devise = note = '';
      await charger();
    } catch (e) {
      if (e.statut === 401) onErreur(e);
      else erreur = e.message;
    } finally {
      envoi = false;
    }
  }

  const ecart = (n, f) => (n === 0 ? 'Juste' : `${n > 0 ? '+' : '−'} ${f(Math.abs(n))}`);
</script>

{#if message}<p class="succes" role="status">{message}</p>{/if}

{#if d}
  <div class="deux-colonnes">
    <section class="carte pile">
      <h2>Ma caisse en cours</h2>
      {#if t.nombre}
        <p class="petit" style="margin:0">{t.nombre} {t.nombre > 1 ? 'encaissements' : 'encaissement'} depuis le {dateHeure(t.depuis)}.</p>
        <dl class="recap">
          <dt>Espèces attendues ({monnaieCourte(monnaie)})</dt><dd class="mono total">{montant(t.especes, monnaie)}</dd>
          {#if monnaieSecondaire}<dt>Espèces attendues ({monnaieCourte(monnaieSecondaire)})</dt><dd class="mono total">{montantDevise(t.devise / 100, monnaieSecondaire)}</dd>{/if}
          <dt>Payé par carte</dt><dd class="mono">{montant(t.carte, monnaie)}</dd>
          {#if t.mobile}<dt>Payé par Mobile Money</dt><dd class="mono">{montant(t.mobile, monnaie)}</dd>{/if}
          {#if t.remboursements}<dt>Remboursements (déjà déduits)</dt><dd class="mono">{montant(t.remboursements, monnaie)}</dd>{/if}
          <dt class="fort">Total encaissé</dt><dd class="mono fort">{montant(t.total, monnaie)}</dd>
        </dl>
        <p class="petit" style="margin:0">La monnaie rendue est déjà déduite des espèces attendues.</p>
        <button class="discret petit-bouton" style="justify-self:start" onclick={() => (voirDetail = !voirDetail)}>{voirDetail ? 'Masquer' : 'Voir'} le détail</button>
        {#if voirDetail}
          <ul class="liste-simple">
            {#each d.caisse.paiements as p (p.id)}
              <li class="rangee" style="justify-content:space-between">
                <span><span class="mono">{heure(p.le)}</span> · <span class="mono">{p.numero}</span> · {libellesMode[p.mode]}{p.monnaie !== monnaie ? ` · ${montantDevise(p.recu, p.monnaie)}` : ''}{p.rendu ? ` · rendu ${montant(p.rendu, monnaie)}` : ''}</span>
                <strong class="mono">{montant(p.montant, monnaie)}</strong>
              </li>
            {/each}
          </ul>
        {/if}
      {:else}
        <p class="petit">Aucun encaissement depuis votre dernière clôture.</p>
      {/if}
    </section>

    {#if t.nombre}
      <form class="panneau" onsubmit={cloturer}>
        <h2>Clôturer ma caisse</h2>
        <p class="petit" style="margin:0">Comptez le tiroir et écrivez ce que vous avez trouvé.</p>
        {#if erreur}<p class="alerte" role="alert">{erreur}</p>{/if}
        <label class="champ">
          Espèces comptées ({monnaieCourte(monnaie)})
          <input id="k-especes" class="nombre" inputmode="numeric" bind:value={especes} required />
          {#if ecartEspeces !== null}<span class={ecartEspeces === 0 ? 'ecart-ok' : 'ecart-ko'}>{ecart(ecartEspeces, (n) => montant(n, monnaie))}</span>{/if}
        </label>
        {#if monnaieSecondaire}
          <label class="champ">
            Espèces comptées ({monnaieCourte(monnaieSecondaire)})
            <input id="k-devise" class="nombre" inputmode="decimal" bind:value={devise} placeholder="0" />
            {#if ecartDevise !== null}<span class={ecartDevise === 0 ? 'ecart-ok' : 'ecart-ko'}>{ecart(ecartDevise, (n) => montantDevise(n / 100, monnaieSecondaire))}</span>{/if}
          </label>
        {/if}
        <label class="champ">Note (facultatif) <textarea id="k-note" rows="2" bind:value={note} placeholder="Explication d'un écart…"></textarea></label>
        <div class="actions-formulaire"><button type="submit" disabled={envoi || especes === ''}>Clôturer</button></div>
      </form>
    {/if}
  </div>

  <section class="pile">
    <h2>{directeur ? 'Dernières clôtures' : 'Mes dernières clôtures'}</h2>
    <div class="tableau">
      <table>
        <thead>
          <tr>
            <th>Clôturée le</th>{#if directeur}<th>Caissier</th>{/if}<th class="nombre">Encaissements</th><th class="nombre">Espèces attendues</th>
            <th class="nombre">Comptées</th><th class="nombre">Carte</th><th class="nombre">Mobile Money</th><th>Écart</th>
          </tr>
        </thead>
        <tbody>
          {#each d.clotures as c (c.id)}
            <tr>
              <td>{dateHeure(c.le)}</td>
              {#if directeur}<td>{c.caissier}</td>{/if}
              <td class="nombre mono">{c.totaux.nombre}</td>
              <td class="nombre mono">{montant(c.totaux.especes, monnaie)}{#if c.totaux.devise}<br />{montantDevise(c.totaux.devise / 100, monnaieSecondaire)}{/if}</td>
              <td class="nombre mono">{montant(c.especesComptees, monnaie)}{#if c.deviseComptee || c.totaux.devise}<br />{montantDevise(c.deviseComptee / 100, monnaieSecondaire)}{/if}</td>
              <td class="nombre mono">{montant(c.totaux.carte, monnaie)}</td>
              <td class="nombre mono">{montant(c.totaux.mobile, monnaie)}</td>
              <td>
                <span class={c.ecartEspeces === 0 && c.ecartDevise === 0 ? 'ecart-ok' : 'ecart-ko'}>
                  {c.ecartEspeces === 0 && c.ecartDevise === 0 ? 'Juste' : [c.ecartEspeces ? ecart(c.ecartEspeces, (n) => montant(n, monnaie)) : '', c.ecartDevise ? ecart(c.ecartDevise, (n) => montantDevise(n / 100, monnaieSecondaire)) : ''].filter(Boolean).join(', ')}
                </span>
                {#if c.note}<br /><span class="petit">{c.note}</span>{/if}
              </td>
            </tr>
          {:else}
            <tr><td colspan={directeur ? 8 : 7} class="vide">Aucune clôture pour l'instant.</td></tr>
          {/each}
        </tbody>
      </table>
    </div>
  </section>
{:else}
  <p>Chargement…</p>
{/if}
