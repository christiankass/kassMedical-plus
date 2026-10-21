<script>
  import { onMount } from 'svelte';
  import { api, date, dateHeure, montant } from '../lib/api.js';

  // Catalogue de la pharmacie et stock de chaque produit, lot par lot.
  let { monnaie, onModifie, onErreur } = $props();

  let produits = $state([]);
  let q = $state('');
  let filtre = $state('tous'); // tous, alerte
  let inactifs = $state(false);
  let formulaire = $state(null);
  let fiche = $state(null); // { produit, lots, mouvements }
  let correction = $state(null); // { lot, quantite, motif }
  let message = $state('');
  let charge = $state(false);
  let minuterie;

  onMount(charger);

  async function charger() {
    try {
      produits = await api.pharmacie.produits(q, inactifs);
      charge = true;
    } catch (e) {
      onErreur(e);
    }
  }

  function frappe() {
    clearTimeout(minuterie);
    minuterie = setTimeout(charger, 200);
  }

  let affiches = $derived(filtre === 'alerte' ? produits.filter((p) => p.stock < p.stockSecurite || p.perime > 0) : produits);
  const libelle = (p) => [p.nom, p.dosage, p.forme].filter(Boolean).join(' ');

  async function listeDeDepart() {
    try {
      const { ajoutes } = await api.pharmacie.catalogueDeDepart();
      message = `${ajoutes} médicaments ajoutés. Complétez leur prix de vente et leur stock de sécurité.`;
      await charger();
    } catch (e) {
      onErreur(e);
    }
  }

  function nouveau() {
    message = '';
    fiche = null;
    formulaire = { id: 0, code: '', nom: '', generique: '', dosage: '', forme: '', famille: '', unite: 'comprimé', prixVente: 0, stockSecurite: 0, actif: true };
  }

  function modifier(p) {
    message = '';
    formulaire = { ...p };
  }

  async function enregistrer(ev) {
    ev.preventDefault();
    try {
      const p = await api.pharmacie.enregistrerProduit({
        ...formulaire,
        prixVente: Number(formulaire.prixVente) || 0,
        stockSecurite: Number(formulaire.stockSecurite) || 0,
      });
      message = `${libelle(p)} enregistré.`;
      formulaire = null;
      await charger();
      if (fiche?.produit.id === p.id) await ouvrir(p);
      onModifie();
    } catch (e) {
      onErreur(e);
    }
  }

  async function ouvrir(p) {
    formulaire = null;
    correction = null;
    try {
      fiche = await api.pharmacie.produit(p.id);
    } catch (e) {
      onErreur(e);
    }
  }

  async function corriger(ev) {
    ev.preventDefault();
    try {
      await api.pharmacie.ajusterLot(correction.lot.id, Number(correction.quantite), correction.motif);
      message = 'Quantité corrigée.';
      correction = null;
      await ouvrir(fiche.produit);
      await charger();
      onModifie();
    } catch (e) {
      onErreur(e);
    }
  }

  const types = { livraison: 'Livraison', delivrance: 'Ordonnance', vente: 'Vente au comptoir', ajustement: 'Correction' };
  const unites = ['comprimé', 'gélule', 'flacon', 'ampoule', 'sachet', 'poche', 'tube', 'boîte', 'unité'];
</script>

{#if message}<p class="succes" role="status">{message}</p>{/if}

{#if formulaire}
  <form class="panneau" onsubmit={enregistrer}>
    <h2>{formulaire.id ? `Modifier ${formulaire.nom}` : 'Nouveau produit'}</h2>
    <div class="grille-champs">
      <label class="champ">Nom commercial <input id="p-nom" bind:value={formulaire.nom} required /></label>
      <label class="champ">
        Code <input id="p-code" class="mono" bind:value={formulaire.code} required placeholder="PARA500" />
        <span class="aide">Court et unique, sans espace.</span>
      </label>
      <label class="champ">Nom générique (DCI) <input bind:value={formulaire.generique} /></label>
      <label class="champ">Dosage <input bind:value={formulaire.dosage} placeholder="500 mg" /></label>
      <label class="champ">Forme <input bind:value={formulaire.forme} placeholder="comprimé, sirop, injectable…" /></label>
      <label class="champ">Famille <input bind:value={formulaire.famille} placeholder="Antibiotiques" /></label>
      <label class="champ">
        Unité de vente
        <select bind:value={formulaire.unite}>
          {#each unites as u (u)}<option value={u}>{u}</option>{/each}
          {#if !unites.includes(formulaire.unite)}<option value={formulaire.unite}>{formulaire.unite}</option>{/if}
        </select>
        <span class="aide">Le stock et les ordonnances sont comptés dans cette unité.</span>
      </label>
      <label class="champ">Prix de vente ({monnaie}) par {formulaire.unite} <input id="p-prix" type="number" min="0" bind:value={formulaire.prixVente} /></label>
      <label class="champ">
        Stock de sécurité <input id="p-securite" type="number" min="0" bind:value={formulaire.stockSecurite} />
        <span class="aide">En dessous, une alerte apparaît.</span>
      </label>
    </div>
    {#if formulaire.id}
      <label class="case"><input type="checkbox" bind:checked={formulaire.actif} /> Au catalogue (décochez pour ne plus le proposer)</label>
    {/if}
    <div class="rangee">
      <button type="submit">Enregistrer</button>
      <button type="button" class="discret" onclick={() => (formulaire = null)}>Annuler</button>
    </div>
  </form>
{:else if fiche}
  {@const p = fiche.produit}
  <section class="panneau">
    <div class="entete">
      <div class="pile">
        <h2>{libelle(p)}</h2>
        <p class="petit" style="margin:0">
          <span class="mono">{p.code}</span>{p.generique ? ` · ${p.generique}` : ''}{p.famille ? ` · ${p.famille}` : ''} ·
          {montant(p.prixVente, monnaie)} par {p.unite}
        </p>
      </div>
      <div class="rangee">
        <button class="secondaire petit-bouton" onclick={() => modifier(p)}>Modifier</button>
        <button class="discret petit-bouton" onclick={() => (fiche = null)}>Retour à la liste</button>
      </div>
    </div>
    <p style="margin:0">
      Stock : <strong class:stock-rupture={p.stock === 0} class:stock-bas={p.stock > 0 && p.stock < p.stockSecurite}>{p.stock} {p.unite}</strong>
      <span class="petit">(stock de sécurité : {p.stockSecurite})</span>
      {#if p.perime}<span class="stock-rupture"> · {p.perime} périmé(s) à retirer</span>{/if}
    </p>

    <h3 style="margin:0">Lots en stock</h3>
    <div class="tableau">
      <table>
        <thead><tr><th>N° de lot</th><th>Péremption</th><th class="nombre">Reçu</th><th class="nombre">Reste</th><th class="nombre">Prix d'achat</th><th></th></tr></thead>
        <tbody>
          {#each fiche.lots as l (l.id)}
            <tr>
              <td class="mono">{l.numero || '—'}</td>
              <td class:stock-rupture={l.perime}>{date(l.peremption)}{l.perime ? ' (périmé)' : ''}</td>
              <td class="nombre">{l.quantiteRecue}</td>
              <td class="nombre">{l.quantite}</td>
              <td class="nombre">{montant(l.prixAchat, monnaie)}</td>
              <td><button class="discret petit-bouton" onclick={() => (correction = { lot: l, quantite: l.quantite, motif: '' })}>Corriger</button></td>
            </tr>
          {:else}
            <tr><td colspan="6" class="vide">Aucun lot en stock. Enregistrez une livraison pour en ajouter.</td></tr>
          {/each}
        </tbody>
      </table>
    </div>

    {#if correction}
      <form class="carte pile" onsubmit={corriger}>
        <strong>Corriger le lot {correction.lot.numero || 'sans numéro'} après comptage</strong>
        <div class="grille-champs">
          <label class="champ">Quantité réellement présente <input id="a-quantite" type="number" min="0" bind:value={correction.quantite} required /></label>
          <label class="champ">Motif <input id="a-motif" bind:value={correction.motif} required placeholder="Casse, périmé détruit, erreur de comptage…" /></label>
        </div>
        <div class="rangee">
          <button type="submit">Enregistrer la correction</button>
          <button type="button" class="discret" onclick={() => (correction = null)}>Annuler</button>
        </div>
      </form>
    {/if}

    <h3 style="margin:0">Derniers mouvements</h3>
    <div class="tableau">
      <table>
        <thead><tr><th>Date</th><th>Mouvement</th><th>Lot</th><th class="nombre">Quantité</th><th>Par</th></tr></thead>
        <tbody>
          {#each fiche.mouvements as m (m.id)}
            <tr>
              <td class="mono">{dateHeure(m.le)}</td>
              <td>{types[m.type]}{m.motif ? ` : ${m.motif}` : ''}</td>
              <td class="mono">{m.lotNumero || '—'}</td>
              <td class="nombre" class:stock-rupture={m.quantite < 0}>{m.quantite > 0 ? '+' : ''}{m.quantite}</td>
              <td>{m.par}</td>
            </tr>
          {:else}
            <tr><td colspan="5" class="vide">Aucun mouvement.</td></tr>
          {/each}
        </tbody>
      </table>
    </div>
  </section>
{:else}
  <div class="entete">
    <div class="rangee">
      <input type="search" style="min-width:16rem" aria-label="Chercher dans le catalogue" placeholder="Chercher : nom, code, famille…" bind:value={q} oninput={frappe} />
      <select aria-label="Filtre" bind:value={filtre}>
        <option value="tous">Tous les produits</option>
        <option value="alerte">Seulement les alertes</option>
      </select>
      <label class="case"><input type="checkbox" bind:checked={inactifs} onchange={charger} /> Retirés du catalogue</label>
    </div>
    <button onclick={nouveau}>Nouveau produit</button>
  </div>

  {#if charge && !produits.length && !q && !inactifs}
    <div class="carte pile">
      <h2>Le catalogue est vide</h2>
      <p>Vous pouvez ajouter d'un clic une liste de départ de 30 médicaments essentiels courants (paracétamol, amoxicilline, artéméther-luméfantrine, SRO…), puis compléter leurs prix.</p>
      <div><button onclick={listeDeDepart}>Ajouter la liste de départ</button></div>
    </div>
  {:else}
    <div class="tableau">
      <table>
        <thead>
          <tr><th>Code</th><th>Produit</th><th>Famille</th><th class="nombre">Prix</th><th class="nombre">Stock</th><th>Péremption la plus proche</th></tr>
        </thead>
        <tbody>
          {#each affiches as p (p.id)}
            <tr class:refus={!p.actif}>
              <td class="mono">{p.code}</td>
              <td><button class="lien-bouton" onclick={() => ouvrir(p)}>{libelle(p)}</button>{#if !p.actif} <span class="puce inactif">Retiré</span>{/if}</td>
              <td>{p.famille || '—'}</td>
              <td class="nombre">{p.prixVente ? montant(p.prixVente, monnaie) : '—'}</td>
              <td class="nombre" class:stock-rupture={p.stock === 0 && p.stockSecurite > 0} class:stock-bas={p.stock > 0 && p.stock < p.stockSecurite}>
                {p.stock} {p.unite}
              </td>
              <td>{p.prochainePeremption ? date(p.prochainePeremption) : '—'}{p.perime ? ' · périmé en stock' : ''}</td>
            </tr>
          {:else}
            <tr><td colspan="6" class="vide">Aucun produit ne correspond.</td></tr>
          {/each}
        </tbody>
      </table>
    </div>
  {/if}
{/if}
