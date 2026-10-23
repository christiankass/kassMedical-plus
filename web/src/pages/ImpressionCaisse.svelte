<script>
  import { onMount } from 'svelte';
  import { api, date, dateHeure, montant, montantDevise } from '../lib/api.js';
  import { libellesStatut, libellesMode } from '../lib/caisse.js';

  // Impressions de la caisse avec l'en-tête de la clinique : facture ou
  // pro forma au format A4, ticket de caisse (80 mm) avec un reçu, et
  // relevé mensuel d'un organisme.
  let { quoi, id, format = 'a4', paiementId = '', mois = '' } = $props();

  let f = $state(null);
  let r = $state(null);
  let c = $state(null);
  let erreur = $state('');

  onMount(async () => {
    try {
      if (quoi === 'releve') {
        const d = await api.caisse.releve(id, mois);
        r = d.releve;
        c = d.clinique;
      } else {
        const d = await api.caisse.facture(id);
        f = d.facture;
        c = d.clinique;
      }
      setTimeout(() => window.print(), 300);
    } catch (e) {
      erreur = e.message;
    }
  });

  let paiement = $derived(f?.paiements.find((p) => String(p.id) === String(paiementId)));
  let titre = $derived(f ? (f.proForma ? 'Facture pro forma' : paiement ? 'Reçu' : 'Facture') : 'Relevé');
  let nom = $derived(f ? (f.patient ? f.patient.nomComplet : f.client || 'Client de passage') : '');
  const m = (n) => montant(n, c.monnaie);
  const libelleMois = (x) => new Date(x + '-15T12:00:00').toLocaleDateString('fr-FR', { month: 'long', year: 'numeric' });
</script>

<svelte:head><title>{titre} {f?.numero ?? ''}</title></svelte:head>

{#if erreur}
  <p class="alerte" style="margin:2rem">{erreur}</p>
{:else if c}
  <div class="rangee ne-pas-imprimer" style="justify-content:center;padding:1rem">
    <button onclick={() => window.print()}>Imprimer</button>
    <button class="discret" onclick={() => window.close()}>Fermer</button>
  </div>

  {#if f && format === 'ticket'}
    <div class="ticket-caisse">
      <div class="centre-t">
        {#if c.logo}<img src="/api/logo/{c.code}" alt="" style="max-height:14mm;max-width:40mm" /><br />{/if}
        <strong style="font-size:11pt">{c.nom}</strong>
        {#if c.adresse}<br />{c.adresse}{/if}
        {#if c.telephone}<br />Tél. {c.telephone}{/if}
      </div>
      <hr />
      <div>
        <strong>{titre}</strong> {paiement ? paiement.numero : f.numero}<br />
        {paiement ? `Facture ${f.numero} · ` : ''}{dateHeure(paiement?.le ?? f.creeLe)}<br />
        {nom}{f.patient ? ` · ${f.patient.numero}` : ''}
        {#if f.organisme}<br />{f.organisme} ({f.taux} %){f.matricule ? ` · ${f.matricule}` : ''}{/if}
      </div>
      <hr />
      <table>
        <tbody>
          {#each f.lignes as l, i (i)}
            <tr><td>{l.libelle}{l.quantite > 1 ? ` × ${l.quantite}` : ''}</td><td>{m(l.montant)}</td></tr>
          {/each}
        </tbody>
      </table>
      <hr />
      <table>
        <tbody>
          <tr><td>Total</td><td>{m(f.total)}</td></tr>
          {#if f.remise}<tr><td>Remise</td><td>− {m(f.remise)}</td></tr>{/if}
          {#if f.partOrganisme}<tr><td>Part {f.organisme}</td><td>− {m(f.partOrganisme)}</td></tr>{/if}
          <tr><td><strong>À payer</strong></td><td><strong>{m(f.partPatient)}</strong></td></tr>
          {#if paiement}
            <tr><td>Reçu ({libellesMode[paiement.mode].toLowerCase()})</td><td>{paiement.monnaie !== c.monnaie ? montantDevise(paiement.recu, paiement.monnaie) : m(paiement.recu)}</td></tr>
            {#if paiement.monnaie !== c.monnaie}<tr><td>Taux 1 $ = {paiement.taux}</td><td>{m(paiement.montant + paiement.rendu)}</td></tr>{/if}
            {#if paiement.rendu}<tr><td>Rendu</td><td>{m(paiement.rendu)}</td></tr>{/if}
          {/if}
          {#if !f.proForma}
            <tr><td>Total payé</td><td>{m(f.paye)}</td></tr>
            <tr><td><strong>Reste à payer</strong></td><td><strong>{m(f.reste)}</strong></td></tr>
            {#if f.reste && f.echeance}<tr><td>Prévu le</td><td>{date(f.echeance)}</td></tr>{/if}
          {/if}
        </tbody>
      </table>
      <hr />
      <div class="centre-t">
        {#if f.statut === 'annulee'}<strong>FACTURE ANNULÉE</strong><br />{/if}
        Caissier : {paiement?.par ?? f.creePar}<br />Merci et prompt rétablissement.
      </div>
    </div>
  {:else if f}
    <article class="impression facture-a4">
      <header class="entete-clinique">
        {#if c.logo}<img src="/api/logo/{c.code}" alt="" />{/if}
        <div>
          <strong style="font-size:1.15rem">{c.nom}</strong>
          {#if c.adresse}<div>{c.adresse}</div>{/if}
          {#if c.telephone}<div>Tél. {c.telephone}</div>{/if}
        </div>
      </header>
      <div class="rangee" style="justify-content:space-between;align-items:flex-start">
        <h1>{titre}</h1>
        <div style="text-align:right">
          <div class="mono">N° {f.numero}</div>
          <div class="petit">Le {dateHeure(f.creeLe)}</div>
          {#if f.statut === 'annulee'}<div><strong>ANNULÉE</strong></div>{/if}
        </div>
      </div>
      <div class="fiche-patient">
        <div><strong>{nom}</strong>{f.patient ? ` · dossier ${f.patient.numero}` : ''}</div>
        {#if f.organisme}<div class="petit">Pris en charge par {f.organisme} à {f.taux} %{f.matricule ? `, matricule ${f.matricule}` : ''}</div>{/if}
      </div>
      <table>
        <thead><tr><th>Désignation</th><th class="nombre">Prix unitaire</th><th class="nombre">Qté</th><th class="nombre">Montant</th></tr></thead>
        <tbody>
          {#each f.lignes as l, i (i)}
            <tr><td>{l.libelle}{l.code && !l.libelle.includes(l.code) ? ` (${l.code})` : ''}</td><td class="nombre">{m(l.prixUnitaire)}</td><td class="nombre">{l.quantite}</td><td class="nombre">{m(l.montant)}</td></tr>
          {/each}
        </tbody>
        <tfoot>
          <tr><th colspan="3">Total</th><th class="nombre">{m(f.total)}</th></tr>
          {#if f.remise}<tr><td colspan="3">Remise ({f.motifRemise})</td><td class="nombre">− {m(f.remise)}</td></tr>{/if}
          {#if f.partOrganisme}<tr><td colspan="3">Part de {f.organisme} ({f.taux} %)</td><td class="nombre">− {m(f.partOrganisme)}</td></tr>{/if}
          <tr><th colspan="3">{f.proForma ? 'Montant du devis' : 'Part du patient'}</th><th class="nombre">{m(f.partPatient)}</th></tr>
          {#if !f.proForma}
            <tr><td colspan="3">Déjà payé</td><td class="nombre">{m(f.paye)}</td></tr>
            <tr><th colspan="3">Reste à payer{f.reste && f.echeance ? `, prévu le ${date(f.echeance)}` : ''}</th><th class="nombre">{m(f.reste)}</th></tr>
          {/if}
        </tfoot>
      </table>
      {#if f.paiements.length}
        <div class="petit">
          Encaissements :
          {f.paiements.map((p) => `${p.numero} du ${date(p.le)}, ${libellesMode[p.mode].toLowerCase()}, ${m(p.montant)}`).join(' ; ')}
        </div>
      {/if}
      {#if f.proForma}<p class="petit">Devis valable 30 jours. Les prix peuvent changer après cette date.</p>{/if}
      <div class="signature">
        <div>Établie par {f.creePar} · {libellesStatut[f.statut]}</div>
        <div class="petit">Signature et cachet</div>
      </div>
      <footer class="pied">Facture établie avec kassMedical+</footer>
    </article>
  {:else if r}
    <article class="impression facture-a4">
      <header class="entete-clinique">
        {#if c.logo}<img src="/api/logo/{c.code}" alt="" />{/if}
        <div>
          <strong style="font-size:1.15rem">{c.nom}</strong>
          {#if c.adresse}<div>{c.adresse}</div>{/if}
          {#if c.telephone}<div>Tél. {c.telephone}</div>{/if}
        </div>
      </header>
      <h1>Relevé de {libelleMois(r.mois)}</h1>
      <div class="fiche-patient">
        <div><strong>{r.organisme.nom}</strong></div>
        {#if r.organisme.adresse || r.organisme.telephone}<div class="petit">{[r.organisme.adresse, r.organisme.telephone].filter(Boolean).join(' · ')}</div>{/if}
      </div>
      <table>
        <thead><tr><th>Date</th><th>Facture</th><th>Patient</th><th>Matricule</th><th class="nombre">Montant</th><th class="nombre">Part due</th></tr></thead>
        <tbody>
          {#each r.lignes as l (l.factureId)}
            <tr><td>{date(l.date)}</td><td>{l.numero}</td><td>{l.patient}</td><td>{l.matricule}</td><td class="nombre">{m(l.montant)}</td><td class="nombre">{m(l.partOrganisme)}</td></tr>
          {/each}
        </tbody>
        <tfoot><tr><th colspan="5">Total dû</th><th class="nombre">{m(r.organisme.total)}</th></tr></tfoot>
      </table>
      <div class="signature">
        <div>Arrêté le {date(new Date().toISOString())}</div>
        <div class="petit">Signature et cachet</div>
      </div>
      <footer class="pied">Relevé établi avec kassMedical+</footer>
    </article>
  {/if}
{:else}
  <p class="centre">Chargement…</p>
{/if}
