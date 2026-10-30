<script>
  // Serveur en ligne (V2, étape 4) : le compte pawaPay de kassMedical+, qui
  // reçoit les abonnements payés par les directeurs, et les derniers
  // paiements reçus.
  import { onMount } from 'svelte';
  import { api, dateHeure } from '../lib/api.js';

  let { onErreur } = $props();

  let donnees = $state(null);
  let ouvert = $state(false);
  let mode = $state('essai');
  let jeton = $state('');
  let pays = $state('CD');
  let envoi = $state(false);
  let message = $state('');
  let erreur = $state('');
  let confirmerRetrait = $state(false);

  const libellesModes = { essai: 'Essai (aucun argent réel)', reel: 'Vrai compte' };
  const libelles = { en_attente: 'En attente', paye: 'Payé', echoue: 'Échoué', a_verifier: 'À vérifier' };

  async function charger() {
    try {
      donnees = await api.admin.paiement();
      if (donnees.compte.configure) mode = donnees.compte.mode;
      pays = donnees.pays || 'CD';
    } catch (e) {
      if (!onErreur(e)) erreur = e.message;
    }
  }

  onMount(charger);

  async function enregistrer(ev) {
    ev.preventDefault();
    message = erreur = '';
    envoi = true;
    try {
      await api.admin.enregistrerPaiement({ mode, jeton, pays });
      jeton = '';
      ouvert = false;
      await charger();
      message = 'pawaPay a reconnu le compte de kassMedical+. Il est enregistré.';
    } catch (e) {
      if (!onErreur(e)) erreur = e.message;
    } finally {
      envoi = false;
    }
  }

  async function retirer() {
    message = erreur = '';
    try {
      await api.admin.retirerPaiement();
      confirmerRetrait = false;
      await charger();
      message = "Le compte est retiré : les cliniques ne peuvent plus payer l'abonnement en ligne.";
    } catch (e) {
      if (!onErreur(e)) erreur = e.message;
    }
  }

  function tel(n) {
    const m = /^(\d{3})(\d{3})(\d{3})(\d+)$/.exec(n);
    return m ? `+${m[1]} ${m[2]} ${m[3]} ${m[4]}` : n;
  }

  let compte = $derived(donnees?.compte);
  let nomPays = $derived(donnees?.listePays.find((p) => p.code === donnees.pays)?.nom ?? donnees?.pays);
</script>

{#if donnees}
  <section class="pile" aria-labelledby="titre-paiement">
    <div class="entete">
      <div class="pile">
        <h2 id="titre-paiement">Paiement des abonnements</h2>
        <p class="sous-titre">
          Les directeurs paient l'abonnement par Mobile Money depuis leur clinique. L'argent arrive sur le compte pawaPay de
          kassMedical+, et la date de fin est repoussée toute seule.
        </p>
      </div>
      {#if donnees.enLigne && !ouvert}
        <button class="secondaire" onclick={() => (ouvert = true)}>{compte.configure ? 'Changer le compte' : 'Enregistrer le compte'}</button>
      {/if}
    </div>
    {#if message}<p class="succes" role="status">{message}</p>{/if}
    {#if erreur}<p class="alerte" role="alert">{erreur}</p>{/if}

    {#if compte.configure}
      <p class="petit" style="margin:0">
        Compte {compte.entreprise || 'pawaPay'} · {libellesModes[compte.mode]} · {nomPays} · jeton …{compte.jetonFin} · vérifié le
        {dateHeure(compte.verifieLe)} par {compte.modifiePar}
        {#if !compte.operateurs?.length}<br />Aucun opérateur ouvert dans ce pays : demandez à pawaPay de les ouvrir.{/if}
      </p>
    {:else if donnees.enLigne}
      <p class="petit" style="margin:0">Aucun compte : les directeurs ne peuvent pas encore payer en ligne.</p>
    {:else}
      <p class="petit" style="margin:0">Le compte de kassMedical+ se règle dans l'espace administrateur du serveur en ligne.</p>
    {/if}

    {#if ouvert}
      <form class="panneau" onsubmit={enregistrer}>
        <h2>Compte pawaPay de kassMedical+</h2>
        <div class="grille-champs">
          <label class="champ">
            Mode
            <select id="k-mode" bind:value={mode}>
              <option value="essai">Essai (sandbox, aucun argent réel)</option>
              <option value="reel">Vrai compte</option>
            </select>
          </label>
          <label class="champ">
            Pays du compte
            <select id="k-pays" bind:value={pays}>
              {#each donnees.listePays as p (p.code)}<option value={p.code}>{p.nom}</option>{/each}
            </select>
          </label>
          <label class="champ">
            {compte.configure ? 'Nouveau jeton d\'accès' : 'Jeton d\'accès pawaPay'}
            <input id="k-jeton" type="password" class="mono" bind:value={jeton} autocomplete="off" spellcheck="false"
              placeholder={compte.configure && mode === compte.mode ? 'Laisser vide pour garder le jeton' : 'Collez le jeton ici'} />
            <span class="aide">Gardé sur ce serveur seulement, il ne s'affiche plus jamais ensuite.</span>
          </label>
        </div>
        <div class="rangee">
          <button type="submit" disabled={envoi}>{envoi ? 'Vérification auprès de pawaPay…' : 'Vérifier et enregistrer'}</button>
          <button type="button" class="discret" onclick={() => (ouvert = false)}>Annuler</button>
          {#if compte.configure && !confirmerRetrait}
            <button type="button" class="discret" onclick={() => (confirmerRetrait = true)}>Retirer le compte</button>
          {/if}
        </div>
        {#if confirmerRetrait}
          <div class="info pile" style="gap:0.5rem">
            <p style="margin:0">Le jeton sera effacé et les cliniques ne pourront plus payer en ligne. Les paiements passés restent.</p>
            <div class="rangee">
              <button type="button" class="danger" onclick={retirer}>Oui, retirer</button>
              <button type="button" class="discret" onclick={() => (confirmerRetrait = false)}>Annuler</button>
            </div>
          </div>
        {/if}
      </form>
    {/if}

    {#if donnees.paiements.length}
      <div class="tableau">
        <table>
          <thead><tr><th>Date</th><th>Clinique</th><th>Durée</th><th>Montant</th><th>Téléphone</th><th>État</th></tr></thead>
          <tbody>
            {#each donnees.paiements as p (p.reference)}
              <tr>
                <td>{dateHeure(p.creeLe)}</td>
                <td class="mono">{p.clinique}</td>
                <td>{p.mois} mois</td>
                <td>{p.montant.toLocaleString('fr-FR')} {p.monnaie}</td>
                <td>{tel(p.telephone)}</td>
                <td>
                  <span class="puce st-{p.statut}">{libelles[p.statut] ?? p.statut}</span>
                  {#if p.motif}<br /><span class="petit">{p.motif}</span>{/if}
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    {/if}
  </section>
{/if}

<style>
  td { white-space: nowrap; }
  .puce.st-en_attente { background: var(--info-pale); color: var(--info); }
  .puce.st-paye { background: var(--succes-pale); color: var(--succes); }
  .puce.st-echoue { background: var(--critique-pale); color: var(--critique); }
  .puce.st-a_verifier { background: var(--attention-pale); color: var(--attention); }
</style>
