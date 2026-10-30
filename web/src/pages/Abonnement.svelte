<script>
  import { onMount, onDestroy } from 'svelte';
  import { api, date, montant } from '../lib/api.js';
  import { alerteAbonnement, joursRestants } from '../lib/abonnement.js';

  // Application kassMedical+ > Abonnement (V2, étape 4) : le directeur paie l'abonnement
  // à kassMedical+ par Mobile Money. La demande passe par le serveur en
  // ligne ; la date de fin est repoussée quand le paiement est confirmé.
  let { onErreur } = $props();

  let donnees = $state(null);
  let erreur = $state('');
  let mois = $state(1);
  let telephone = $state('');
  let envoi = $state(false);
  let erreurPaiement = $state('');
  let enCours = $state(null);
  let minuteur = null;

  const libelles = { en_attente: 'En attente de validation', paye: 'Payé', echoue: 'Échoué', a_verifier: 'À vérifier' };

  async function charger() {
    try {
      donnees = await api.abonnement.lire();
    } catch (e) {
      if (!onErreur(e)) erreur = e.message;
    }
  }

  onMount(charger);
  onDestroy(() => clearTimeout(minuteur));

  async function payer(ev) {
    ev.preventDefault();
    erreurPaiement = '';
    envoi = true;
    clearTimeout(minuteur);
    try {
      const r = await api.abonnement.payer(Number(mois), telephone);
      enCours = r.paiement;
      donnees.abonnement = r.abonnement;
      suivre();
    } catch (e) {
      if (!onErreur(e)) erreurPaiement = e.message;
    } finally {
      envoi = false;
    }
  }

  // Redemande l'état toutes les 4 secondes tant que le directeur n'a pas
  // validé sur son téléphone.
  function suivre() {
    clearTimeout(minuteur);
    if (!enCours || enCours.statut !== 'en_attente') return;
    minuteur = setTimeout(async () => {
      try {
        const r = await api.abonnement.suivre(enCours.reference);
        enCours = r.paiement;
        donnees.abonnement = r.abonnement;
      } catch (e) {
        if (onErreur(e)) return;
      }
      suivre();
    }, 4000);
  }

  function tel(n) {
    const m = /^(\d{3})(\d{3})(\d{3})(\d+)$/.exec(n);
    return m ? `+${m[1]} ${m[2]} ${m[3]} ${m[4]}` : n;
  }

  let ab = $derived(donnees?.abonnement);
  let restants = $derived(joursRestants(ab?.payeJusqua));
  let alerte = $derived(alerteAbonnement(ab, donnees?.joursAvantFin));
</script>

{#if erreur}
  <p class="alerte">{erreur}</p>
{:else if donnees}
  <div class="abonnement">
    <div class="carte pile">
      <h2>Abonnement à kassMedical+</h2>
      {#if !donnees.liee}
        <p class="petit">
          La clinique n'est pas encore reliée au serveur en ligne de kassMedical+ (Paramètres de la clinique, onglet « Clinique », cadre « Copie en
          ligne »). Une fois reliée, l'abonnement s'affiche ici et peut être payé par Mobile Money.
        </p>
      {:else if !ab}
        <p class="petit">Le serveur en ligne n'a pas encore donné l'état de l'abonnement. Il arrive avec la prochaine copie des données.</p>
      {:else}
        {#if alerte}<p class="attention" role="status">{alerte}</p>{/if}
        <dl class="chiffres">
          <div>
            <dt class="etiquette">Prix par mois</dt>
            <dd>{ab.prix > 0 ? montant(ab.prix, ab.devise) : 'Pas encore fixé'}</dd>
          </div>
          <div>
            <dt class="etiquette">Payé jusqu'au</dt>
            <dd>
              {ab.payeJusqua ? date(ab.payeJusqua) : '—'}
              {#if restants !== null && restants >= 0}<span class="petit">({restants === 0 ? "dernier jour" : `encore ${restants} j`})</span>{/if}
            </dd>
          </div>
        </dl>
        {#if ab.groupe}
          <p class="petit">Cette clinique fait partie d'un groupe : l'abonnement est payé pour tout le groupe. Contactez kassMedical+ pour le régler.</p>
        {:else if !ab.paiement}
          <p class="petit">Le paiement en ligne n'est pas encore ouvert pour cette clinique. Contactez kassMedical+ pour régler l'abonnement.</p>
        {/if}
      {/if}
    </div>

    {#if ab?.paiement}
      <div class="carte pile">
        <h2>Payer par Mobile Money</h2>
        <p class="petit">
          Une demande arrive sur le téléphone : validez-la avec votre code secret. La date de fin est repoussée dès que le
          paiement est confirmé, même si vous fermez cette page.
        </p>
        {#if erreurPaiement}<p class="alerte" role="alert">{erreurPaiement}</p>{/if}
        <form class="pile" onsubmit={payer}>
          <fieldset class="duree">
            <legend class="etiquette">Durée</legend>
            {#each ab.mois as m (m)}
              <label class="choix" class:actif={Number(mois) === m}>
                <input type="radio" name="ab-mois" value={m} bind:group={mois} />
                <span class="duree-mois">{m} mois</span>
                <span class="duree-prix">{montant(ab.prix * m, ab.devise)}</span>
              </label>
            {/each}
          </fieldset>
          <label class="champ">
            Numéro de téléphone
            <input id="ab-tel" type="tel" bind:value={telephone} placeholder="0812345678" inputmode="tel" required />
          </label>
          <div>
            <button type="submit" disabled={envoi || enCours?.statut === 'en_attente'}>
              {envoi ? 'Envoi…' : `Payer ${montant(ab.prix * Number(mois), ab.devise)}`}
            </button>
          </div>
        </form>

        {#if enCours}
          <div class="pile suivi" style="gap:0.3rem" role="status">
            <span class="puce st-{enCours.statut}">{libelles[enCours.statut]}</span>
            <p style="margin:0">{enCours.montant} {enCours.monnaie} depuis le {tel(enCours.telephone)} ({enCours.nomOperateur})</p>
            {#if enCours.statut === 'en_attente'}
              <p class="petit" style="margin:0">Validez la demande sur le téléphone. Cette page se met à jour toute seule.</p>
            {:else if enCours.statut === 'paye'}
              <p class="petit" style="margin:0">Merci ! L'abonnement est payé jusqu'au {date(ab.payeJusqua)}.</p>
            {:else if enCours.statut === 'echoue'}
              <p class="petit" style="margin:0">{enCours.motif || "Le paiement n'a pas abouti."}</p>
            {:else}
              <p class="petit" style="margin:0">Pas encore de réponse de l'opérateur. kassMedical+ vérifie le paiement et repoussera la date s'il est arrivé.</p>
            {/if}
          </div>
        {/if}
      </div>
    {/if}
  </div>
{/if}

<style>
  .abonnement { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 27rem), 1fr)); gap: 1rem; align-items: start; }
  .chiffres { display: grid; grid-template-columns: repeat(auto-fit, minmax(10rem, 1fr)); gap: 0.8rem; margin: 0; }
  .chiffres dd { margin: 0.2rem 0 0; font-size: 1.35rem; }
  .chiffres dd .petit { font-size: 0.85rem; margin-left: 0.3rem; }
  .attention { margin: 0; padding: 0.6rem 0.8rem; border-radius: 10px; background: var(--attention-pale); color: var(--attention); }
  .duree { border: 0; padding: 0; margin: 0; display: grid; grid-template-columns: repeat(auto-fit, minmax(7rem, 1fr)); gap: 0.5rem; }
  .duree legend { margin-bottom: 0.4rem; }
  .choix { display: grid; gap: 0.15rem; padding: 0.6rem 0.75rem; border: 1px solid var(--trait); border-radius: 10px; cursor: pointer; }
  .choix.actif { border-color: var(--accent); box-shadow: 0 0 0 1px var(--accent); }
  .choix input { position: absolute; opacity: 0; pointer-events: none; }
  .choix:focus-within { outline: 2px solid var(--accent); outline-offset: 2px; }
  .duree-mois { font-weight: 500; }
  .duree-prix { font-size: 0.9rem; color: var(--encre-2); }
  .puce { align-self: flex-start; justify-self: start; }
  .puce.st-en_attente { background: var(--info-pale); color: var(--info); }
  .puce.st-paye { background: var(--succes-pale); color: var(--succes); }
  .puce.st-echoue { background: var(--critique-pale); color: var(--critique); }
  .puce.st-a_verifier { background: var(--attention-pale); color: var(--attention); }
  .suivi { padding: 0.75rem; border: 1px solid var(--trait); border-radius: 10px; }
</style>
