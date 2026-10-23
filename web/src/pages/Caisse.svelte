<script>
  import { onMount } from 'svelte';
  import { api, dateHeure, depuis, montant, monnaieCourte } from '../lib/api.js';
  import ChoixPatient from '../lib/ChoixPatient.svelte';
  import Facturer from './Facturer.svelte';
  import FactureCaisse from './FactureCaisse.svelte';
  import ListeFactures from './ListeFactures.svelte';
  import ClotureCaisse from './ClotureCaisse.svelte';
  import Releves from './Releves.svelte';

  // Module de la caisse : la file des patients qui doivent quelque chose,
  // les factures, les restes à payer, la clôture et les relevés des
  // organismes. Le taux du jour reste en haut de chaque onglet.
  let { sous = '', onSessionPerdue } = $props();

  const onglets = [
    { id: '', titre: 'À encaisser' },
    { id: 'factures', titre: 'Factures' },
    { id: 'dues', titre: 'Restes à payer' },
    { id: 'cloture', titre: 'Clôture de caisse' },
    { id: 'releves', titre: 'Relevés des organismes' },
  ];
  let onglet = $derived(onglets.some((o) => o.id === sous) ? sous : '');

  let t = $state(null); // { attente, compteurs, taux, monnaie, monnaieSecondaire, remiseMax, directeur }
  let erreur = $state('');
  // Page ouverte par-dessus l'onglet : { patient } | { vente } | { proForma } | { facture }
  let ouvert = $state(null);
  let patientCherche = $state(null);
  let maintenant = $state(Date.now());

  let saisieTaux = $state(null);
  let erreurTaux = $state('');

  onMount(() => {
    const minuteur = setInterval(() => {
      maintenant = Date.now();
      if (!ouvert && onglet === '') charger();
    }, 30000);
    return () => clearInterval(minuteur);
  });

  $effect(() => {
    onglet;
    ouvert = null;
    erreur = '';
    charger();
  });

  // Un patient cherché ouvre aussitôt sa facturation.
  $effect(() => {
    if (patientCherche) {
      ouvert = { patient: patientCherche.id };
      patientCherche = null;
    }
  });

  async function charger() {
    try {
      t = await api.caisse.tableau();
    } catch (e) {
      gerer(e);
    }
  }

  function gerer(e) {
    if (e.statut === 401) onSessionPerdue(e.message);
    else erreur = e.message;
    return true;
  }

  async function enregistrerTaux(ev) {
    ev.preventDefault();
    erreurTaux = '';
    try {
      t.taux = await api.caisse.taux(Number(String(saisieTaux).replace(',', '.')));
      saisieTaux = null;
    } catch (e) {
      if (e.statut === 401) onSessionPerdue(e.message);
      else erreurTaux = e.message;
    }
  }

  async function fermer() {
    ouvert = null;
    await charger();
  }

  const quand = (d) =>
    maintenant - new Date(d) < 6e4 ? "à l'instant" : maintenant - new Date(d) < 864e5 ? `il y a ${depuis(d, maintenant)}` : dateHeure(d);
</script>

<nav class="onglets onglets-liens" aria-label="Pages de la caisse">
  {#each onglets as o (o.id)}
    <a href="#/module/caisse{o.id ? '/' + o.id : ''}" class:actif={onglet === o.id} aria-current={onglet === o.id ? 'page' : undefined}>{o.titre}</a>
  {/each}
</nav>

{#if erreur}<p class="alerte" role="alert">{erreur}</p>{/if}

{#if t?.monnaieSecondaire}
  <form class="bandeau-taux" class:manquant={!t.taux} onsubmit={enregistrerTaux}>
    {#if saisieTaux !== null}
      <label class="champ" style="grid-auto-flow:column;align-items:center;gap:0.6rem">
        <span>1 {monnaieCourte(t.monnaieSecondaire)} =</span>
        <input id="c-taux" class="nombre" style="width:9rem" inputmode="decimal" bind:value={saisieTaux} required />
        <span>{monnaieCourte(t.monnaie)}</span>
      </label>
      <div class="rangee">
        <button type="submit" class="petit-bouton">Enregistrer le taux</button>
        <button type="button" class="discret petit-bouton" onclick={() => (saisieTaux = null)}>Annuler</button>
      </div>
    {:else if t.taux}
      <span>Taux du jour : <strong class="mono">1 {monnaieCourte(t.monnaieSecondaire)} = {montant(t.taux.taux, t.monnaie)}</strong>
        <span class="petit">· saisi par {t.taux.saisiPar}</span></span>
      <button type="button" class="discret petit-bouton" onclick={() => (saisieTaux = t.taux.taux)}>Corriger</button>
    {:else}
      <span><strong>Taux du jour à saisir</strong> avant d'encaisser des {t.monnaieSecondaire === 'USD' ? 'dollars' : monnaieCourte(t.monnaieSecondaire)}.</span>
      <button type="button" class="petit-bouton" onclick={() => (saisieTaux = '')}>Saisir le taux</button>
    {/if}
    {#if erreurTaux}<p class="alerte" role="alert" style="margin:0;flex-basis:100%">{erreurTaux}</p>{/if}
  </form>
{/if}

{#if !t}
  {#if !erreur}<p>Chargement…</p>{/if}
{:else if ouvert?.facture}
  {#key ouvert.facture}
    <FactureCaisse id={ouvert.facture} taux={t.taux} onRetour={fermer} onErreur={gerer} />
  {/key}
{:else if ouvert}
  <Facturer
    patientId={ouvert.patient}
    venteId={ouvert.vente}
    proForma={ouvert.proForma}
    monnaie={t.monnaie}
    remiseMax={t.remiseMax}
    directeur={t.directeur}
    onFacture={(f) => (ouvert = { facture: f.id })}
    onRetour={fermer}
    onErreur={gerer}
  />
{:else if onglet === ''}
  <div class="compteurs">
    <div class="compteur">
      <span class="chiffre">{t.compteurs.attente}</span>
      <span class="titre">En attente de facture</span>
    </div>
    <a class="compteur" href="#/module/caisse/dues">
      <span class="chiffre">{t.compteurs.dues}</span>
      <span class="titre">Restes à payer</span>
      <span class="petit">{montant(t.compteurs.montantDues, t.monnaie)} dus</span>
    </a>
    <div class="compteur">
      <span class="chiffre mono">{montant(t.compteurs.monEncaisse, t.monnaie)}</span>
      <span class="titre">Encaissé par moi aujourd'hui</span>
      {#if t.compteurs.encaisseAujourdhui !== t.compteurs.monEncaisse}
        <span class="petit">{montant(t.compteurs.encaisseAujourdhui, t.monnaie)} pour toute la caisse</span>
      {/if}
    </div>
  </div>

  <section class="carte pile">
    <div class="entete">
      <h2>Facturer un patient</h2>
      <button class="secondaire" onclick={() => (ouvert = { proForma: true })}>Nouvelle pro forma</button>
    </div>
    <ChoixPatient id="c-patient" bind:patient={patientCherche} chercher={api.caisse.patients} onErreur={gerer} />
  </section>

  <section class="pile">
    <div class="entete">
      <h2>À encaisser <span class="compte">{t.attente.length}</span></h2>
    </div>
    <div class="tableau">
      <table>
        <thead><tr><th>Patient ou client</th><th>Pour</th><th>Depuis</th><th class="nombre">Montant</th><th></th></tr></thead>
        <tbody>
          {#each t.attente as a (a.patient ? 'p' + a.patient.id : 'v' + a.venteId)}
            <tr>
              <td>
                {#if a.patient}
                  <strong>{a.patient.nomComplet}</strong><br /><span class="mono petit">{a.patient.numero}</span>
                  {#if a.patient.organisme}<span class="puce info" style="margin-left:0.4rem">{a.patient.organisme} · {a.patient.taux} %</span>{/if}
                {:else}
                  <strong>{a.client || 'Client de passage'}</strong><br /><span class="petit">sans dossier</span>
                {/if}
              </td>
              <td>{a.titres.join(', ')}</td>
              <td title={dateHeure(a.depuis)}>{quand(a.depuis)}</td>
              <td class="nombre mono">{montant(a.total, t.monnaie)}</td>
              <td><button class="petit-bouton" onclick={() => (ouvert = a.patient ? { patient: a.patient.id } : { vente: a.venteId })}>Facturer</button></td>
            </tr>
          {:else}
            <tr><td colspan="5" class="vide">Rien à encaisser. Les consultations, examens, médicaments et ventes au comptoir arrivent ici d'eux-mêmes.</td></tr>
          {/each}
        </tbody>
      </table>
    </div>
  </section>
{:else if onglet === 'factures'}
  <ListeFactures monnaie={t.monnaie} onOuvrir={(id) => (ouvert = { facture: id })} onNouvelleProForma={() => (ouvert = { proForma: true })} onErreur={gerer} />
{:else if onglet === 'dues'}
  <ListeFactures dues monnaie={t.monnaie} onOuvrir={(id) => (ouvert = { facture: id })} onErreur={gerer} />
{:else if onglet === 'cloture'}
  <ClotureCaisse monnaie={t.monnaie} monnaieSecondaire={t.monnaieSecondaire} directeur={t.directeur} onErreur={gerer} />
{:else if onglet === 'releves'}
  <Releves monnaie={t.monnaie} onOuvrir={(id) => (ouvert = { facture: id })} onErreur={gerer} />
{/if}
