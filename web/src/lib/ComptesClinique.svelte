<script>
  // Comptes d'une clinique vus depuis l'espace administrateur : en cas de
  // mot de passe oublié (le directeur surtout), l'administrateur en donne
  // un nouveau. Aucune donnée de patient n'est montrée ici.
  import { onMount } from 'svelte';
  import { api } from './api.js';

  let { clinique, onFermer, onSessionPerdue } = $props();

  let comptes = $state(null);
  let erreur = $state('');
  let message = $state('');
  let mdp = $state(null); // { id, nom, motDePasse }
  let envoi = $state(false);

  onMount(async () => {
    try {
      comptes = await api.admin.comptes(clinique.code);
    } catch (e) {
      gerer(e);
    }
  });

  function gerer(e) {
    if (e.statut === 401) onSessionPerdue?.(e.message);
    else erreur = e.message;
  }

  async function enregistrer(ev) {
    ev.preventDefault();
    erreur = '';
    message = '';
    envoi = true;
    try {
      await api.admin.reinitialiser(clinique.code, mdp.id, mdp.motDePasse);
      message = `Nouveau mot de passe enregistré pour ${mdp.nom}. Donnez-le-lui de vive voix ; il pourra ensuite le changer lui-même.`;
      mdp = null;
    } catch (e) {
      gerer(e);
    } finally {
      envoi = false;
    }
  }
</script>

<section class="panneau" aria-label="Comptes de {clinique.nom}">
  <div class="entete">
    <div class="pile" style="gap:0.2rem">
      <h2>Comptes : {clinique.nom}</h2>
      <p class="sous-titre">En cas de mot de passe oublié, donnez un nouveau mot de passe au compte concerné.</p>
    </div>
    <button class="discret petit-bouton" onclick={onFermer}>Fermer</button>
  </div>

  {#if message}<p class="succes" role="status">{message}</p>{/if}
  {#if erreur}<p class="alerte" role="alert">{erreur}</p>{/if}

  {#if mdp}
    <form class="carte pile" onsubmit={enregistrer}>
      <h3>Nouveau mot de passe pour {mdp.nom}</h3>
      <label class="champ">
        Nouveau mot de passe
        <input id="cc-mdp" bind:value={mdp.motDePasse} autocomplete="off" required />
        <span class="aide">8 caractères au moins, dont un chiffre. Le compte est débloqué et ses sessions ouvertes sont fermées.</span>
      </label>
      <div class="rangee">
        <button type="submit" disabled={envoi}>{envoi ? 'Enregistrement…' : 'Enregistrer'}</button>
        <button type="button" class="discret" onclick={() => (mdp = null)}>Annuler</button>
      </div>
    </form>
  {/if}

  {#if comptes}
    <div class="tableau">
      <table>
        <thead><tr><th>Nom</th><th>Identifiant</th><th>Rôle</th><th>État</th><th></th></tr></thead>
        <tbody>
          {#each comptes as c (c.id)}
            <tr class:inactive={!c.actif}>
              <td><strong>{c.nomComplet}</strong></td>
              <td class="mono">{c.identifiant}</td>
              <td>{c.libelleRole}</td>
              <td><span class="puce {c.actif ? 'actif' : 'inactif'}">{c.actif ? 'Actif' : 'Désactivé'}</span></td>
              <td class="actions">
                <button class="discret petit-bouton" onclick={() => { message = ''; erreur = ''; mdp = { id: c.id, nom: c.nomComplet, motDePasse: '' }; }}>
                  Nouveau mot de passe
                </button>
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  {:else if !erreur}
    <p>Chargement…</p>
  {/if}
</section>
