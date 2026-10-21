<script>
  import { onMount } from 'svelte';
  import { api, dateHeure, montant } from '../lib/api.js';
  import ChoixProduit from '../lib/ChoixProduit.svelte';

  // Réception d'une livraison : chaque ligne est un lot (numéro, date de
  // péremption, quantité, prix d'achat).
  let { monnaie, onLivre, onErreur } = $props();

  let historique = $state([]);
  let formulaire = $state(null);
  let envoi = $state(false);
  let message = $state('');

  onMount(charger);

  async function charger() {
    try {
      historique = await api.pharmacie.livraisons();
    } catch (e) {
      onErreur(e);
    }
  }

  const libelle = (p) => [p.nom, p.dosage, p.forme].filter(Boolean).join(' ');

  function nouvelle() {
    message = '';
    formulaire = { fournisseur: '', reference: '', note: '', lignes: [] };
  }

  function ajouter(p) {
    formulaire.lignes.push({ produitId: p.id, libelle: libelle(p), unite: p.unite, numero: '', peremption: '', quantite: '', prixAchat: '' });
    setTimeout(() => document.getElementById(`l-lot-${formulaire.lignes.length - 1}`)?.focus(), 0);
  }

  let valeur = $derived(formulaire?.lignes.reduce((s, l) => s + (Number(l.quantite) || 0) * (Number(l.prixAchat) || 0), 0) ?? 0);

  async function enregistrer(ev) {
    ev.preventDefault();
    envoi = true;
    try {
      await api.pharmacie.livrer({
        ...formulaire,
        lignes: formulaire.lignes.map((l) => ({
          produitId: l.produitId,
          numero: l.numero,
          peremption: l.peremption,
          quantite: Number(l.quantite) || 0,
          prixAchat: Number(l.prixAchat) || 0,
        })),
      });
      message = `Livraison de ${formulaire.fournisseur} enregistrée : le stock est à jour.`;
      formulaire = null;
      await charger();
      onLivre();
    } catch (e) {
      onErreur(e);
    } finally {
      envoi = false;
    }
  }
</script>

<div class="entete">
  <p class="sous-titre" style="margin:0">Chaque produit reçu entre en stock avec son numéro de lot et sa date de péremption.</p>
  {#if !formulaire}<button onclick={nouvelle}>Nouvelle livraison</button>{/if}
</div>
{#if message}<p class="succes" role="status">{message}</p>{/if}

{#if formulaire}
  <form class="panneau" onsubmit={enregistrer}>
    <h2>Nouvelle livraison</h2>
    <div class="grille-champs">
      <label class="champ">Fournisseur <input id="l-fournisseur" bind:value={formulaire.fournisseur} required placeholder="Shalina, Pharmakina…" /></label>
      <label class="champ">N° du bon de livraison <input id="l-reference" bind:value={formulaire.reference} /></label>
      <label class="champ">Remarque <input bind:value={formulaire.note} /></label>
    </div>
    <ChoixProduit id="l-produit" avecStock={false} placeholder="Ajouter un produit reçu…" onChoisir={ajouter} {onErreur} />
    {#if formulaire.lignes.length}
      <div class="tableau">
        <table>
          <thead>
            <tr><th>Produit</th><th>N° de lot</th><th>Péremption</th><th class="nombre">Quantité</th><th class="nombre">Prix d'achat unitaire</th><th></th></tr>
          </thead>
          <tbody>
            {#each formulaire.lignes as l, i (i)}
              <tr>
                <td>{l.libelle}</td>
                <td><input id="l-lot-{i}" style="width:8rem" aria-label="Numéro de lot" bind:value={l.numero} /></td>
                <td><input type="date" aria-label="Date de péremption" bind:value={l.peremption} required /></td>
                <td class="nombre">
                  <input class="quantite nombre" type="number" min="1" aria-label="Quantité reçue" bind:value={l.quantite} required />
                  <span class="petit">{l.unite}</span>
                </td>
                <td class="nombre"><input class="quantite nombre" type="number" min="0" aria-label="Prix d'achat" bind:value={l.prixAchat} /></td>
                <td><button type="button" class="discret petit-bouton" onclick={() => formulaire.lignes.splice(i, 1)}>Retirer</button></td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
      <p style="margin:0">Valeur d'achat : <strong class="mono">{montant(valeur, monnaie)}</strong></p>
    {:else}
      <p class="petit">Cherchez chaque produit reçu pour l'ajouter. S'il n'existe pas encore, créez-le d'abord dans « Stock et catalogue ».</p>
    {/if}
    <div class="rangee">
      <button type="submit" disabled={envoi || !formulaire.lignes.length}>{envoi ? 'Enregistrement…' : 'Enregistrer la livraison'}</button>
      <button type="button" class="discret" onclick={() => (formulaire = null)}>Annuler</button>
    </div>
  </form>
{/if}

<div class="tableau">
  <table>
    <thead><tr><th>Reçue le</th><th>Fournisseur</th><th>Bon</th><th class="nombre">Lignes</th><th class="nombre">Valeur d'achat</th><th>Par</th></tr></thead>
    <tbody>
      {#each historique as l (l.id)}
        <tr>
          <td class="mono">{dateHeure(l.recueLe)}</td>
          <td>{l.fournisseur}</td>
          <td>{l.reference || '—'}</td>
          <td class="nombre">{l.lignes}</td>
          <td class="nombre">{montant(l.valeur, monnaie)}</td>
          <td>{l.recuePar}</td>
        </tr>
      {:else}
        <tr><td colspan="6" class="vide">Aucune livraison enregistrée.</td></tr>
      {/each}
    </tbody>
  </table>
</div>
