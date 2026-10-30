<script>
  import { onMount, onDestroy } from 'svelte';
  import { api, dateHeure } from '../lib/api.js';

  // Paramètres > Paiement mobile (V2, étape 1) : le compte marchand de la
  // clinique chez pawaPay, puis un paiement d'essai pour vérifier que
  // l'argent arrive bien sur le compte de la clinique.
  let { onErreur } = $props();

  let donnees = $state(null);
  let erreur = $state('');

  // Compte
  let mode = $state('essai');
  let jeton = $state('');
  let envoiCompte = $state(false);
  let messageCompte = $state('');
  let erreurCompte = $state('');
  let confirmerRetrait = $state(false);
  let envoiEspace = $state(false);
  let messageEspace = $state('');
  let erreurEspace = $state('');

  // Paiement d'essai
  let telephone = $state('');
  let montantEssai = $state(100);
  let monnaie = $state('');
  let envoiEssai = $state(false);
  let erreurEssai = $state('');
  let enCours = $state(null); // paiement suivi en ce moment
  let minuteur = null;

  const libelles = { en_attente: 'En attente du patient', paye: 'Payé', echoue: 'Échoué', a_verifier: 'À vérifier' };
  const libellesModes = { essai: 'Essai (aucun argent réel)', reel: 'Vrai compte' };

  async function charger() {
    try {
      donnees = await api.paiement.lire();
      if (donnees.compte.configure) mode = donnees.compte.mode;
      if (!monnaie) monnaie = donnees.monnaies[0];
    } catch (e) {
      if (!onErreur(e)) erreur = e.message;
    }
  }

  onMount(charger);
  onDestroy(() => clearTimeout(minuteur));

  async function enregistrer(ev) {
    ev.preventDefault();
    messageCompte = erreurCompte = '';
    envoiCompte = true;
    try {
      await api.paiement.enregistrer({ mode, jeton });
      jeton = '';
      await charger();
      messageCompte = 'pawaPay a reconnu le compte. Il est enregistré.';
    } catch (e) {
      if (!onErreur(e)) erreurCompte = e.message;
    } finally {
      envoiCompte = false;
    }
  }

  async function retirer() {
    messageCompte = erreurCompte = '';
    try {
      await api.paiement.retirer();
      confirmerRetrait = false;
      clearTimeout(minuteur);
      enCours = null;
      await charger();
      messageCompte = 'Le compte de paiement est retiré.';
    } catch (e) {
      if (!onErreur(e)) erreurCompte = e.message;
    }
  }

  // Les patients peuvent-ils payer leurs factures depuis leur espace ?
  async function changerEspace(ev) {
    const actif = ev.currentTarget.checked;
    messageEspace = erreurEspace = '';
    envoiEspace = true;
    try {
      donnees.compte = await api.paiement.espacePatient(actif);
      messageEspace = actif
        ? 'Les patients peuvent maintenant payer leurs factures depuis leur espace patient.'
        : "Les patients ne peuvent plus payer depuis leur espace patient.";
    } catch (e) {
      if (!onErreur(e)) erreurEspace = e.message;
      await charger();
    } finally {
      envoiEspace = false;
    }
  }

  async function essayer(ev) {
    ev.preventDefault();
    erreurEssai = '';
    envoiEssai = true;
    clearTimeout(minuteur);
    try {
      enCours = await api.paiement.essayer({ telephone, montant: Number(montantEssai), monnaie });
      suivre();
    } catch (e) {
      if (!onErreur(e)) erreurEssai = e.message;
    } finally {
      envoiEssai = false;
    }
  }

  // Redemande l'état toutes les 3 secondes tant que le patient n'a pas
  // validé ; le serveur passe le paiement « à vérifier » après 5 minutes.
  function suivre() {
    clearTimeout(minuteur);
    if (!enCours || enCours.statut !== 'en_attente') {
      charger();
      return;
    }
    minuteur = setTimeout(async () => {
      try {
        enCours = await api.paiement.suivre(enCours.id);
      } catch (e) {
        if (onErreur(e)) return;
      }
      suivre();
    }, 3000);
  }

  async function reverifier(p) {
    try {
      enCours = await api.paiement.suivre(p.id);
      suivre();
    } catch (e) {
      if (!onErreur(e)) erreurEssai = e.message;
    }
  }

  // 243812345678 → +243 812 345 678
  function tel(n) {
    const m = /^(\d{3})(\d{3})(\d{3})(\d+)$/.exec(n);
    return m ? `+${m[1]} ${m[2]} ${m[3]} ${m[4]}` : n;
  }

  let compte = $derived(donnees?.compte);
  let changeDeMode = $derived(compte?.configure && mode !== compte.mode);
  let operateursDuPays = $derived(compte?.operateurs ?? []);
</script>

{#if erreur}
  <p class="alerte">{erreur}</p>
{:else if donnees}
  <div class="paiement">
    <form class="carte pile" onsubmit={enregistrer}>
      <h2>Compte de paiement de la clinique</h2>
      <p class="petit">
        Les patients paient par Mobile Money (M-Pesa, Airtel Money, Orange Money…) grâce à pawaPay. L'argent arrive
        directement sur le compte marchand de la clinique chez pawaPay, jamais chez kassMedical+. Les frais de pawaPay
        sont pris par la clinique.
      </p>
      {#if messageCompte}<p class="succes" role="status">{messageCompte}</p>{/if}
      {#if erreurCompte}<p class="alerte" role="alert">{erreurCompte}</p>{/if}

      {#if compte.configure}
        <dl class="pile" style="gap:0.4rem;margin:0">
          <div><dt class="etiquette">Compte</dt><dd style="margin:0">{compte.entreprise || 'pawaPay'} · {libellesModes[compte.mode]}</dd></div>
          <div><dt class="etiquette">Jeton enregistré</dt><dd class="mono" style="margin:0">{compte.jetonFin ? `…${compte.jetonFin}` : 'oui'}</dd></div>
          <div><dt class="etiquette">Vérifié le</dt><dd style="margin:0">{dateHeure(compte.verifieLe)} par {compte.modifiePar}</dd></div>
          <div>
            <dt class="etiquette">Opérateurs ouverts ({donnees.pays})</dt>
            <dd style="margin:0">
              {#if operateursDuPays.length}
                {operateursDuPays.map((o) => `${o.nom} (${o.monnaies.join(', ')})`).join(' · ')}
              {:else}
                Aucun pour l'instant : demandez à pawaPay d'ouvrir les opérateurs de votre pays.
              {/if}
            </dd>
          </div>
        </dl>
      {/if}

      <fieldset class="pile" style="border:0;padding:0;margin:0;gap:0.4rem">
        <legend class="etiquette">Mode</legend>
        <label class="case case-texte">
          <input type="radio" name="p-mode" value="essai" bind:group={mode} />
          <span>Essai : le « sandbox » gratuit de pawaPay, aucun argent réel ne bouge</span>
        </label>
        <label class="case case-texte">
          <input type="radio" name="p-mode" value="reel" bind:group={mode} />
          <span>Vrai compte : les patients paient vraiment</span>
        </label>
      </fieldset>

      <label class="champ">
        {compte.configure ? 'Nouveau jeton d\'accès' : 'Jeton d\'accès pawaPay'}
        <input
          id="p-jeton"
          type="password"
          bind:value={jeton}
          autocomplete="off"
          spellcheck="false"
          class="mono"
          placeholder={compte.configure && !changeDeMode ? 'Laisser vide pour garder le jeton enregistré' : 'Collez le jeton ici'}
        />
        <span class="aide">
          Dans votre tableau de bord pawaPay, menu « API tokens ». Le jeton est gardé sur le serveur de la clinique
          seulement et ne s'affiche plus jamais ensuite.
        </span>
      </label>
      <div class="rangee" style="gap:0.6rem;flex-wrap:wrap">
        <button type="submit" disabled={envoiCompte}>
          {envoiCompte ? 'Vérification auprès de pawaPay…' : compte.configure ? 'Vérifier et enregistrer' : 'Enregistrer le compte'}
        </button>
        {#if compte.configure && !confirmerRetrait}
          <button type="button" class="secondaire" onclick={() => (confirmerRetrait = true)}>Retirer le compte</button>
        {/if}
      </div>
      {#if confirmerRetrait}
        <div class="info pile" style="gap:0.5rem">
          <p style="margin:0">Le jeton sera effacé et le Mobile Money ne sera plus proposé. Les paiements passés restent.</p>
          <div class="rangee" style="gap:0.6rem">
            <button type="button" class="danger" onclick={retirer}>Oui, retirer</button>
            <button type="button" class="secondaire" onclick={() => (confirmerRetrait = false)}>Annuler</button>
          </div>
        </div>
      {/if}
    </form>

    <div class="carte pile">
      <h2>Paiement d'essai</h2>
      {#if !compte.configure}
        <p class="petit">Enregistrez d'abord le compte de paiement de la clinique.</p>
      {:else}
        <p class="petit">
          Envoyez une petite somme depuis un téléphone pour vérifier que tout marche. La personne reçoit une demande sur
          son téléphone et la valide avec son code secret.
          {#if compte.mode === 'essai'}En mode essai, rien n'est prélevé : pawaPay donne des numéros de test dans sa documentation.{/if}
        </p>
        {#if erreurEssai}<p class="alerte" role="alert">{erreurEssai}</p>{/if}
        <form class="pile" onsubmit={essayer}>
          <label class="champ">
            Numéro de téléphone
            <input id="p-tel" type="tel" bind:value={telephone} placeholder="0812345678" inputmode="tel" required />
          </label>
          <div class="rangee" style="gap:0.6rem;align-items:end">
            <label class="champ" style="flex:1">
              Montant
              <input id="p-montant" type="number" min="1" step="1" bind:value={montantEssai} required />
            </label>
            <label class="champ">
              Monnaie
              <select bind:value={monnaie}>
                {#each donnees.monnaies as m (m)}<option value={m}>{m}</option>{/each}
              </select>
            </label>
          </div>
          <div><button type="submit" disabled={envoiEssai || enCours?.statut === 'en_attente'}>{envoiEssai ? 'Envoi…' : 'Envoyer la demande'}</button></div>
        </form>

        {#if enCours}
          <div class="pile suivi" style="gap:0.3rem" role="status">
            <span class="puce st-{enCours.statut}">{libelles[enCours.statut]}</span>
            <p style="margin:0">
              {enCours.montant} {enCours.monnaie} depuis le {tel(enCours.telephone)} ({enCours.nomOperateur})
            </p>
            {#if enCours.statut === 'en_attente'}
              <p class="petit" style="margin:0">Validez la demande sur le téléphone. Cette page se met à jour toute seule.</p>
            {:else if enCours.statut === 'paye'}
              <p class="petit" style="margin:0">L'argent est sur le compte de la clinique{enCours.refOperateur ? ` (référence ${enCours.refOperateur})` : ''}.</p>
            {:else if enCours.statut === 'echoue'}
              <p class="petit" style="margin:0">{enCours.motif || "Le paiement n'a pas abouti."}</p>
            {:else}
              <p class="petit" style="margin:0">Pas de réponse après 5 minutes. Vérifiez sur le tableau de bord pawaPay avant de considérer le paiement comme reçu.</p>
            {/if}
          </div>
        {/if}

        {#if donnees.essais.length}
          <h3 style="margin:0.6rem 0 0">Derniers essais</h3>
          <div class="tableau">
            <table>
              <thead><tr><th>Date</th><th>Téléphone</th><th>Montant</th><th>État</th><th></th></tr></thead>
              <tbody>
                {#each donnees.essais as p (p.id)}
                  <tr>
                    <td>{dateHeure(p.creeLe)}</td>
                    <td>{tel(p.telephone)}</td>
                    <td>{p.montant} {p.monnaie}</td>
                    <td><span class="puce st-{p.statut}">{libelles[p.statut]}</span></td>
                    <td>{#if p.statut === 'a_verifier'}<button type="button" class="secondaire petit-bouton" onclick={() => reverifier(p)}>Redemander</button>{/if}</td>
                  </tr>
                {/each}
              </tbody>
            </table>
          </div>
        {/if}
      {/if}
    </div>

    {#if compte.configure}
      <div class="carte pile">
        <h2>Paiement depuis l'espace patient</h2>
        <p class="petit">
          Un bouton « Payer par Mobile Money » apparaît sur les factures à payer, dans l'espace patient à la clinique et
          sur internet. Le reçu est fait tout seul quand le patient a validé ; il n'entre dans la clôture d'aucune caisse.
        </p>
        {#if messageEspace}<p class="succes" role="status">{messageEspace}</p>{/if}
        {#if erreurEspace}<p class="alerte" role="alert">{erreurEspace}</p>{/if}
        <label class="case case-texte">
          <input type="checkbox" checked={compte.espacePatient} onchange={changerEspace} disabled={envoiEspace} />
          <span>Les patients peuvent payer leurs factures depuis leur espace patient</span>
        </label>
      </div>
    {/if}
  </div>
{/if}

<style>
  .puce.st-en_attente { background: var(--info-pale); color: var(--info); }
  .puce.st-paye { background: var(--succes-pale); color: var(--succes); }
  .puce.st-echoue { background: var(--critique-pale); color: var(--critique); }
  .puce.st-a_verifier { background: var(--attention-pale); color: var(--attention); }
  .paiement { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 27rem), 1fr)); gap: 1rem; align-items: start; }
  .puce { align-self: flex-start; }
  td { white-space: nowrap; }
  .suivi { padding: 0.75rem; border: 1px solid var(--trait); border-radius: 10px; }
</style>
