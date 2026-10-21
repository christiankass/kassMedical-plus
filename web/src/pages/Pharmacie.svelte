<script>
  import { onMount } from 'svelte';
  import { api, age, dateHeure, heure, montant } from '../lib/api.js';
  import VenteComptoir from './VenteComptoir.svelte';
  import StockPharmacie from './StockPharmacie.svelte';
  import Livraisons from './Livraisons.svelte';

  // Module du pharmacien : ordonnances à délivrer, vente au comptoir,
  // stock et livraisons. Les alertes restent en haut de chaque onglet.
  let { sous = '', onSessionPerdue } = $props();

  const onglets = [
    { id: '', titre: 'Ordonnances' },
    { id: 'comptoir', titre: 'Vente au comptoir' },
    { id: 'stock', titre: 'Stock et catalogue' },
    { id: 'livraisons', titre: 'Livraisons' },
  ];
  let onglet = $derived(onglets.some((o) => o.id === sous) ? sous : '');

  let t = $state(null); // { ordonnances, ventes, alertes, joursAlerte, monnaie }
  let erreur = $state('');
  let message = $state('');
  let ouverte = $state(null); // ordonnance en cours de délivrance
  let quantites = $state({});
  let envoi = $state(false);
  let voirAlertes = $state(false);

  onMount(charger);

  // Changer d'onglet efface le message de l'action précédente.
  $effect(() => {
    onglet;
    message = erreur = '';
    ouverte = null;
  });

  async function charger() {
    try {
      t = await api.pharmacie.tableau();
    } catch (e) {
      gerer(e);
    }
  }

  function gerer(e) {
    if (e.statut === 401) onSessionPerdue(e.message);
    else erreur = e.message;
  }

  let aDelivrer = $derived(t?.ordonnances.filter((o) => o.statut === 'a_delivrer') ?? []);
  let traitees = $derived(t?.ordonnances.filter((o) => o.statut !== 'a_delivrer') ?? []);
  let ruptures = $derived(t?.alertes.filter((a) => a.type === 'rupture' || a.type === 'stock_bas') ?? []);
  let peremptions = $derived(t?.alertes.filter((a) => a.type === 'perime' || a.type === 'peremption_proche') ?? []);

  function ouvrir(o) {
    erreur = message = '';
    ouverte = o;
    // Par défaut : la quantité prescrite, dans la limite du stock.
    quantites = Object.fromEntries(
      o.lignes.filter((l) => l.produitId).map((l) => [l.id, Math.min(l.quantite, l.stock)]),
    );
  }

  let totalPrevu = $derived(
    ouverte ? ouverte.lignes.reduce((s, l) => s + (l.produitId ? (Number(quantites[l.id]) || 0) * l.prixVente : 0), 0) : 0,
  );

  async function delivrer() {
    erreur = '';
    envoi = true;
    try {
      const lignes = Object.entries(quantites).map(([id, q]) => ({ ligneId: Number(id), quantite: Number(q) || 0 }));
      const o = await api.pharmacie.delivrer(ouverte.id, lignes);
      message = `Ordonnance de ${o.patient.nomComplet} : ${libelles[o.statut].toLowerCase()}${o.total ? `, ${montant(o.total, t.monnaie)} à encaisser à la caisse` : ''}.`;
      ouverte = null;
      await charger();
    } catch (e) {
      gerer(e);
    } finally {
      envoi = false;
    }
  }

  const libelles = { a_delivrer: 'À délivrer', delivree: 'Délivrée', partielle: 'Délivrée en partie', non_delivree: 'Rien délivré' };
  const classes = { a_delivrer: 'info', delivree: 'actif', partielle: 'gravite-moderee', non_delivree: 'inactif' };
  const jours = (d) => Math.round((new Date(d + 'T00:00:00') - new Date(new Date().toDateString())) / 86400000);
</script>

<nav class="onglets onglets-liens" aria-label="Pages de la pharmacie">
  {#each onglets as o (o.id)}
    <a href="#/module/pharmacie{o.id ? '/' + o.id : ''}" class:actif={onglet === o.id} aria-current={onglet === o.id ? 'page' : undefined}>
      {o.titre}
      {#if o.id === '' && aDelivrer.length}<span class="compte">{aDelivrer.length}</span>{/if}
    </a>
  {/each}
</nav>

{#if t && (ruptures.length || peremptions.length)}
  <div class="alerte alerte-stock" role="status">
    <strong>Alertes :</strong>
    {#if ruptures.length}<span>{ruptures.length} produit{ruptures.length > 1 ? 's' : ''} sous le stock de sécurité</span>{/if}
    {#if peremptions.length}<span>{peremptions.length} lot{peremptions.length > 1 ? 's' : ''} périmé{peremptions.length > 1 ? 's' : ''} ou qui périme{peremptions.length > 1 ? 'nt' : ''} dans moins de {t.joursAlerte} jours</span>{/if}
    <button class="discret petit-bouton" aria-expanded={voirAlertes} onclick={() => (voirAlertes = !voirAlertes)}>{voirAlertes ? 'Masquer' : 'Voir le détail'}</button>
  </div>
  {#if voirAlertes}
    <div class="tableau">
      <table>
        <thead><tr><th>Produit</th><th>Problème</th><th class="nombre">Quantité</th></tr></thead>
        <tbody>
          {#each t.alertes as a, i (i)}
            <tr>
              <td>{a.produit}</td>
              <td>
                {#if a.type === 'rupture'}<span class="stock-rupture">Rupture</span> (stock de sécurité : {a.seuil})
                {:else if a.type === 'stock_bas'}<span class="stock-bas">Stock bas</span> (stock de sécurité : {a.seuil})
                {:else if a.type === 'perime'}<span class="stock-rupture">Lot {a.lotNumero || 'sans numéro'} périmé</span> depuis le {a.peremption.split('-').reverse().join('/')} : à retirer
                {:else}<span class="stock-bas">Lot {a.lotNumero || 'sans numéro'}</span> périme dans {jours(a.peremption)} jours ({a.peremption.split('-').reverse().join('/')})
                {/if}
              </td>
              <td class="nombre">{a.type === 'rupture' || a.type === 'stock_bas' ? a.stock : a.quantite} {a.unite}</td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  {/if}
{/if}

{#if erreur}<p class="alerte" role="alert">{erreur}</p>{/if}
{#if message}<p class="succes" role="status">{message}</p>{/if}

{#if !t}
  {#if !erreur}<p>Chargement…</p>{/if}
{:else if onglet === 'comptoir'}
  <VenteComptoir monnaie={t.monnaie} ventes={t.ventes} onVendu={charger} onErreur={gerer} />
{:else if onglet === 'stock'}
  <StockPharmacie monnaie={t.monnaie} onModifie={charger} onErreur={gerer} />
{:else if onglet === 'livraisons'}
  <Livraisons monnaie={t.monnaie} onLivre={charger} onErreur={gerer} />
{:else if ouverte}
  <section class="panneau">
    <div class="entete">
      <div class="pile">
        <h2>Ordonnance de {ouverte.patient.nomComplet}</h2>
        <p class="petit" style="margin:0">
          Dossier {ouverte.patient.numero}{ouverte.patient.age >= 0 ? `, ${age(ouverte.patient.age)}` : ''} · {ouverte.medecin} · {dateHeure(ouverte.emiseLe)}
        </p>
      </div>
      <a class="bouton secondaire petit-bouton" href="#/imprimer/ordonnance/{ouverte.id}" target="_blank" rel="noopener">Imprimer</a>
    </div>
    <div class="tableau">
      <table>
        <thead>
          <tr><th>Médicament</th><th>Posologie</th><th class="nombre">Prescrit</th><th class="nombre">En stock</th><th class="nombre">À délivrer</th><th class="nombre">Prix</th></tr>
        </thead>
        <tbody>
          {#each ouverte.lignes as l (l.id)}
            <tr>
              <td><strong>{l.libelle}</strong></td>
              <td>{[l.posologie, l.duree && `pendant ${l.duree}`].filter(Boolean).join(', ')}</td>
              {#if l.produitId}
                <td class="nombre">{l.quantite} {l.unite}</td>
                <td class="nombre" class:stock-rupture={l.stock === 0} class:stock-bas={l.stock > 0 && l.stock < l.quantite}>{l.stock}</td>
                <td class="nombre">
                  <input class="quantite nombre" type="number" min="0" max={Math.min(l.quantite, l.stock)} aria-label="Quantité à délivrer de {l.libelle}" bind:value={quantites[l.id]} />
                </td>
                <td class="nombre">{montant((Number(quantites[l.id]) || 0) * l.prixVente, t.monnaie)}</td>
              {:else}
                <td colspan="4" class="petit">Hors catalogue : le patient l'achète ailleurs.</td>
              {/if}
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
    {#if ouverte.remarques}<p class="petit" style="margin:0"><strong>Conseils du médecin :</strong> {ouverte.remarques}</p>{/if}
    <div class="rangee" style="justify-content:space-between">
      <span>Total : <span class="total">{montant(totalPrevu, t.monnaie)}</span> <span class="petit">à encaisser à la caisse</span></span>
      <div class="rangee">
        <button type="button" class="discret" onclick={() => (ouverte = null)}>Retour</button>
        <button type="button" disabled={envoi} onclick={delivrer}>{envoi ? 'Délivrance…' : 'Valider la délivrance'}</button>
      </div>
    </div>
    <p class="petit" style="margin:0">Mettez 0 pour un médicament que vous ne donnez pas (rupture, ou le patient l'achète ailleurs). Une ordonnance ne se délivre qu'une fois.</p>
  </section>
{:else}
  <section class="pile">
    <h2>À délivrer</h2>
    <div class="tableau">
      <table>
        <thead><tr><th>Envoyée</th><th>Patient</th><th>Médecin</th><th>Médicaments</th><th></th></tr></thead>
        <tbody>
          {#each aDelivrer as o (o.id)}
            <tr>
              <td class="mono">{dateHeure(o.emiseLe)}</td>
              <td><strong>{o.patient.nomComplet}</strong><br /><span class="mono petit">{o.patient.numero}</span></td>
              <td>{o.medecin}</td>
              <td>{o.lignes.map((l) => l.libelle).join(', ')}</td>
              <td><button class="petit-bouton" onclick={() => ouvrir(o)}>Délivrer</button></td>
            </tr>
          {:else}
            <tr><td colspan="5" class="vide">Aucune ordonnance en attente. Elles arrivent ici quand le médecin clôture la consultation.</td></tr>
          {/each}
        </tbody>
      </table>
    </div>
  </section>
  {#if traitees.length}
    <section class="pile">
      <h2>Traitées aujourd'hui</h2>
      <div class="tableau">
        <table>
          <thead><tr><th>Heure</th><th>Patient</th><th>Résultat</th><th class="nombre">Montant</th><th>Par</th></tr></thead>
          <tbody>
            {#each traitees as o (o.id)}
              <tr>
                <td class="mono">{heure(o.delivreeLe)}</td>
                <td>{o.patient.nomComplet}</td>
                <td><span class="puce {classes[o.statut]}">{libelles[o.statut]}</span></td>
                <td class="nombre">{montant(o.total, t.monnaie)}</td>
                <td>{o.delivreePar}</td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    </section>
  {/if}
{/if}
