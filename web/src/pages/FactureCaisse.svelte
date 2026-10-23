<script>
  import { onMount } from 'svelte';
  import { api, date, dateHeure, heure, montant, montantDevise, monnaieCourte } from '../lib/api.js';
  import { libellesStatut, libellesMode, enRetard } from '../lib/caisse.js';

  // Une facture : ses lignes, ce qui a été payé, l'encaissement (acompte,
  // monnaie rendue, dollars au taux du jour), l'annulation et les
  // impressions (A4 et ticket).
  let { id, taux, onRetour, onErreur } = $props();

  let f = $state(null);
  let c = $state(null); // clinique
  let erreur = $state('');
  let message = $state(null); // { recu, rendu }
  let envoi = $state(false);

  let mode = $state('especes');
  let monnaie = $state('');
  let recu = $state('');
  let echeance = $state('');

  let annulation = $state(null); // motif en cours de saisie

  onMount(charger);

  async function charger() {
    try {
      const d = await api.caisse.facture(id);
      f = d.facture;
      c = d.clinique;
      monnaie = monnaie || c.monnaie;
    } catch (e) {
      onErreur(e);
    }
  }

  let enDevise = $derived(c && monnaie !== c.monnaie);
  let valeurRecu = $derived.by(() => {
    const v = Number(String(recu).replace(',', '.')) || 0;
    return enDevise ? Math.round(Math.round(v * 100) * (taux?.taux ?? 0) / 100) : Math.round(v);
  });
  let rendu = $derived(f ? Math.max(0, valeurRecu - f.reste) : 0);
  let resteApres = $derived(f ? Math.max(0, f.reste - valeurRecu) : 0);
  // Le reste en dollars, arrondi au centime supérieur.
  let resteEnDevise = $derived(taux && f ? Math.ceil((f.reste / taux.taux) * 100) / 100 : 0);

  function exact() {
    recu = enDevise ? String(resteEnDevise) : String(f.reste);
  }

  async function encaisser(ev) {
    ev.preventDefault();
    erreur = '';
    message = null;
    envoi = true;
    try {
      const r = await api.caisse.encaisser(id, {
        mode,
        monnaie,
        recu: Number(String(recu).replace(',', '.')) || 0,
        echeance: resteApres > 0 ? echeance : '',
      });
      f = r.facture;
      message = r.paiement;
      recu = '';
      echeance = '';
    } catch (e) {
      if (e.statut === 401) onErreur(e);
      else erreur = e.message;
    } finally {
      envoi = false;
    }
  }

  async function annuler(ev) {
    ev.preventDefault();
    erreur = '';
    envoi = true;
    try {
      f = await api.caisse.annuler(id, annulation);
      annulation = null;
      message = null;
    } catch (e) {
      if (e.statut === 401) onErreur(e);
      else erreur = e.message;
    } finally {
      envoi = false;
    }
  }

  const libelleSource = { consultation: 'Consultation', examen: 'Examen', ordonnance: 'Médicament', vente: 'Pharmacie', sejour: 'Hospitalisation', acte: 'Acte' };
</script>

<div class="pile">
  <button class="discret retour" onclick={onRetour}>← Retour à la caisse</button>

  {#if f}
    <div class="bandeau-patient carte">
      <div class="pile" style="gap:0.3rem">
        <div class="rangee">
          <h2 class="mono">{f.numero}</h2>
          <span class="puce st-{f.statut}">{libellesStatut[f.statut]}</span>
        </div>
        {#if f.patient}
          <div><strong>{f.patient.nomComplet}</strong> <span class="mono petit">{f.patient.numero}</span></div>
        {:else}
          <div><strong>{f.client || 'Client de passage'}</strong> <span class="petit">· sans dossier</span></div>
        {/if}
        <div class="infos-patient petit">
          <span>Le {dateHeure(f.creeLe)} par {f.creePar}</span>
          {#if f.organisme}<span>{f.organisme} ({f.taux} %){f.matricule ? `, matricule ${f.matricule}` : ''}</span>{/if}
        </div>
      </div>
      <div class="rangee">
        <a class="bouton secondaire petit-bouton" href="#/imprimer/facture/{f.id}/a4" target="_blank" rel="noopener">Imprimer (A4)</a>
        <a class="bouton secondaire petit-bouton" href="#/imprimer/facture/{f.id}/ticket" target="_blank" rel="noopener">Ticket de caisse</a>
      </div>
    </div>

    {#if f.statut === 'annulee'}
      <p class="alerte">Annulée le {dateHeure(f.annuleeLe)} par {f.annuleePar} : {f.motifAnnulation}</p>
    {/if}
    {#if message}
      <div class="succes rangee" role="status" style="justify-content:space-between">
        <span>
          Reçu <strong class="mono">{message.numero}</strong> : {montant(message.montant, c.monnaie)} encaissés{message.monnaie !== c.monnaie ? ` (${montantDevise(message.recu, message.monnaie)})` : ''}.
          {#if message.rendu > 0}<strong>Rendez {montant(message.rendu, c.monnaie)}.</strong>{/if}
          {#if f.reste > 0}Il reste {montant(f.reste, c.monnaie)}.{/if}
        </span>
        <a class="bouton petit-bouton" href="#/imprimer/facture/{f.id}/ticket/{message.id}" target="_blank" rel="noopener">Imprimer le reçu</a>
      </div>
    {/if}

    <div class="tableau">
      <table>
        <thead><tr><th>Ligne</th><th class="nombre">Prix</th><th class="nombre">Quantité</th><th class="nombre">Montant</th></tr></thead>
        <tbody>
          {#each f.lignes as l, i (i)}
            <tr>
              <td>{l.libelle} {#if l.code && !l.libelle.includes(l.code)}<span class="mono petit">{l.code}</span>{/if}<br /><span class="petit">{libelleSource[l.source]}</span></td>
              <td class="nombre mono">{montant(l.prixUnitaire, c.monnaie)}</td>
              <td class="nombre mono">{l.quantite}</td>
              <td class="nombre mono">{montant(l.montant, c.monnaie)}</td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>

    <div class="totaux-facture">
      <div class="pile">
        {#if f.paiements.length}
          <section class="pile" style="gap:0.5rem">
            <h3>Encaissements</h3>
            <ul class="liste-simple">
              {#each f.paiements as p (p.id)}
                <li class="rangee" style="justify-content:space-between">
                  <span>
                    <span class="mono">{p.numero}</span> · {date(p.le)} {heure(p.le)} · {libellesMode[p.mode]}
                    {#if p.monnaie !== c.monnaie}· {montantDevise(p.recu, p.monnaie)} au taux {p.taux}{/if}
                    {#if p.motif}<br /><span class="petit">{p.motif}</span>{/if}
                    <span class="petit">· {p.par}</span>
                  </span>
                  <span class="rangee">
                    <strong class="mono">{montant(p.montant, c.monnaie)}</strong>
                    {#if p.montant > 0}<a class="petit" href="#/imprimer/facture/{f.id}/ticket/{p.id}" target="_blank" rel="noopener">Reçu</a>{/if}
                  </span>
                </li>
              {/each}
            </ul>
          </section>
        {/if}
        {#if f.remise}<p class="petit" style="margin:0">Remise accordée : {f.motifRemise}</p>{/if}
      </div>
      <dl class="recap carte">
        <dt>Total</dt><dd class="mono">{montant(f.total, c.monnaie)}</dd>
        {#if f.remise}<dt>Remise</dt><dd class="mono">− {montant(f.remise, c.monnaie)}</dd>{/if}
        {#if f.partOrganisme}<dt>Part {f.organisme}</dt><dd class="mono">− {montant(f.partOrganisme, c.monnaie)}</dd>{/if}
        <dt class="fort">Part du patient</dt><dd class="mono fort">{montant(f.partPatient, c.monnaie)}</dd>
        {#if !f.proForma}
          <dt>Déjà payé</dt><dd class="mono">{montant(f.paye, c.monnaie)}</dd>
          {#if f.reste > 0}
            <dt class="fort">Reste à payer</dt><dd class="mono total">{montant(f.reste, c.monnaie)}</dd>
            {#if f.echeance}<dt>Prévu le</dt><dd class:en-retard={enRetard(f.echeance)}>{date(f.echeance)}</dd>{/if}
          {/if}
        {/if}
      </dl>
    </div>

    {#if erreur}<p class="alerte" role="alert">{erreur}</p>{/if}

    {#if f.reste > 0}
      <form class="panneau encaissement" onsubmit={encaisser}>
        <h3>Encaisser</h3>
        <div class="grille-champs">
          <div class="champ">
            Mode de paiement
            <div class="modes" role="group" aria-label="Mode de paiement">
              <button type="button" class="secondaire" aria-pressed={mode === 'especes'} onclick={() => (mode = 'especes')}>Espèces</button>
              <button type="button" class="secondaire" aria-pressed={mode === 'carte'} onclick={() => { mode = 'carte'; monnaie = c.monnaie; }}>Carte</button>
            </div>
          </div>
          {#if c.monnaieSecondaire && mode === 'especes'}
            <label class="champ">
              Monnaie
              <select id="e-monnaie" bind:value={monnaie}>
                <option value={c.monnaie}>{monnaieCourte(c.monnaie)} ({c.monnaie})</option>
                <option value={c.monnaieSecondaire} disabled={!taux}>{monnaieCourte(c.monnaieSecondaire)} ({c.monnaieSecondaire}){taux ? '' : ' : taux du jour à saisir'}</option>
              </select>
              {#if enDevise && taux}<span class="aide">1 {monnaieCourte(c.monnaieSecondaire)} = {montant(taux.taux, c.monnaie)} · reste {montantDevise(resteEnDevise, c.monnaieSecondaire)}</span>{/if}
            </label>
          {/if}
          <label class="champ">
            {mode === 'carte' ? 'Montant payé par carte' : 'Montant reçu'}
            <span class="avec-unite">
              <input id="e-recu" class="nombre" inputmode="decimal" bind:value={recu} required />
              <span class="unite">{monnaieCourte(monnaie)}</span>
            </span>
            <button type="button" class="discret petit-bouton" style="justify-self:start" onclick={exact}>Montant exact du reste</button>
          </label>
          {#if valeurRecu > 0 && resteApres > 0}
            <label class="champ">
              Date prévue pour le reste
              <input id="e-echeance" type="date" bind:value={echeance} />
              <span class="aide">C'est un acompte : il restera {montant(resteApres, c.monnaie)}.</span>
            </label>
          {/if}
        </div>
        {#if rendu > 0 && mode === 'especes'}
          <p class="info" style="margin:0">Monnaie à rendre : <span class="rendu">{montant(rendu, c.monnaie)}</span></p>
        {/if}
        {#if mode === 'carte' && valeurRecu > f.reste}
          <p class="alerte" style="margin:0">Par carte, le montant ne peut pas dépasser le reste à payer.</p>
        {/if}
        <div class="actions-formulaire">
          <button type="submit" disabled={envoi || !(valeurRecu > 0) || (mode === 'carte' && valeurRecu > f.reste)}>
            {envoi ? 'Enregistrement…' : resteApres > 0 ? "Encaisser l'acompte" : 'Encaisser'}
          </button>
        </div>
      </form>
    {/if}

    {#if f.statut !== 'annulee'}
      {#if annulation === null}
        <div><button class="discret petit-bouton" onclick={() => (annulation = '')}>Annuler {f.proForma ? 'la pro forma' : 'la facture'}…</button></div>
      {:else}
        <form class="panneau" style="border-color:var(--critique)" onsubmit={annuler}>
          <h3>Annuler {f.numero}</h3>
          <p class="petit" style="margin:0">
            La facture reste visible dans la liste des factures annulées et l'annulation est inscrite au journal.
            {#if f.paye > 0}<strong>{montant(f.paye, c.monnaie)} seront rendus au patient en espèces</strong> (inscrits dans votre caisse).{/if}
            {#if !f.proForma}Ses lignes redeviennent à facturer.{/if}
          </p>
          <label class="champ">Motif de l'annulation <input id="a-motif" bind:value={annulation} required minlength="3" /></label>
          <div class="actions-formulaire">
            <button type="submit" class="danger" disabled={envoi || annulation.trim().length < 3}>Confirmer l'annulation</button>
            <button type="button" class="discret" onclick={() => (annulation = null)}>Garder la facture</button>
          </div>
        </form>
      {/if}
    {/if}
  {:else}
    <p>Chargement…</p>
  {/if}
</div>
