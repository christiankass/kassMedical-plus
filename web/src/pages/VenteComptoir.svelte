<script>
  import { api, heure, montant } from '../lib/api.js';
  import ChoixProduit from '../lib/ChoixProduit.svelte';

  // Vente au comptoir à une personne qui n'a pas forcément de dossier.
  // L'argent est reçu à la caisse.
  let { monnaie, ventes, onVendu, onErreur } = $props();

  let client = $state('');
  let panier = $state([]);
  let envoi = $state(false);
  let derniere = $state(null);

  const libelle = (p) => [p.nom, p.dosage, p.forme].filter(Boolean).join(' ');

  function ajouter(p) {
    derniere = null;
    const deja = panier.find((l) => l.produitId === p.id);
    if (deja) {
      deja.quantite = Number(deja.quantite) + 1;
      return;
    }
    panier.push({ produitId: p.id, libelle: libelle(p), unite: p.unite, stock: p.stock, prix: p.prixVente, quantite: 1 });
  }

  let total = $derived(panier.reduce((s, l) => s + (Number(l.quantite) || 0) * l.prix, 0));
  let trop = $derived(panier.some((l) => Number(l.quantite) > l.stock));

  async function vendre(ev) {
    ev.preventDefault();
    envoi = true;
    try {
      derniere = await api.pharmacie.vendre({
        client,
        lignes: panier.map((l) => ({ produitId: l.produitId, quantite: Number(l.quantite) || 0 })),
      });
      panier = [];
      client = '';
      onVendu();
    } catch (e) {
      onErreur(e);
    } finally {
      envoi = false;
    }
  }
</script>

<div class="grille-champs" style="align-items:start">
  <form class="carte pile" onsubmit={vendre} style="grid-column: span 2">
    <h2>Nouvelle vente</h2>
    {#if derniere}
      <p class="succes" role="status">
        Vente n° {derniere.id} enregistrée : <strong>{montant(derniere.total, monnaie)}</strong> à encaisser à la caisse.
      </p>
    {/if}
    <label class="champ">
      Client (facultatif)
      <input id="v-client" bind:value={client} placeholder="Nom de la personne" />
    </label>
    <ChoixProduit id="v-produit" placeholder="Ajouter un produit : paracétamol, SRO…" onChoisir={ajouter} {onErreur} />
    {#if panier.length}
      <div class="tableau">
        <table>
          <thead><tr><th>Produit</th><th class="nombre">Stock</th><th class="nombre">Quantité</th><th class="nombre">Prix</th><th></th></tr></thead>
          <tbody>
            {#each panier as l, i (l.produitId)}
              <tr>
                <td>{l.libelle}</td>
                <td class="nombre" class:stock-rupture={Number(l.quantite) > l.stock}>{l.stock} {l.unite}</td>
                <td class="nombre"><input class="quantite nombre" type="number" min="1" max={l.stock} aria-label="Quantité de {l.libelle}" bind:value={l.quantite} /></td>
                <td class="nombre">{montant((Number(l.quantite) || 0) * l.prix, monnaie)}</td>
                <td><button type="button" class="discret petit-bouton" onclick={() => panier.splice(i, 1)}>Retirer</button></td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
      {#if trop}<p class="alerte" style="margin:0">Une quantité dépasse le stock disponible.</p>{/if}
      <div class="rangee" style="justify-content:space-between">
        <span>Total : <span class="total">{montant(total, monnaie)}</span></span>
        <button type="submit" disabled={envoi || trop || panier.some((l) => !(Number(l.quantite) > 0))}>{envoi ? 'Enregistrement…' : 'Enregistrer la vente'}</button>
      </div>
    {:else}
      <p class="petit">Cherchez un produit pour l'ajouter. Le prix vient du catalogue.</p>
    {/if}
  </form>

  <section class="carte pile">
    <h2>Ventes du jour</h2>
    {#if ventes.length}
      <ul class="liste-simple" style="list-style:none;margin:0;padding:0;display:grid;gap:0.5rem">
        {#each ventes as v (v.id)}
          <li>
            <div class="rangee" style="justify-content:space-between">
              <span><span class="mono">{heure(v.vendueLe)}</span> · {v.client || 'Client de passage'}</span>
              <strong class="mono">{montant(v.total, monnaie)}</strong>
            </div>
            <span class="petit">{v.lignes.map((l) => `${l.libelle} × ${l.quantite}`).join(', ')}</span>
          </li>
        {/each}
      </ul>
      <p class="petit" style="margin:0">Total du jour : <strong>{montant(ventes.reduce((s, v) => s + v.total, 0), monnaie)}</strong></p>
    {:else}
      <p class="petit">Aucune vente aujourd'hui.</p>
    {/if}
  </section>
</div>
