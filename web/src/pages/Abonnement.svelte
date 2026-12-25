<script>
  import { onMount, onDestroy } from 'svelte';
  import { api, date, montant } from '../lib/api.js';
  import { alerteAbonnement, joursRestants } from '../lib/abonnement.js';
  import Puce from '../lib/ui/Puce.svelte';
  import Encadre from '../lib/ui/Encadre.svelte';
  import { tonPaiement } from '../lib/ui/tons.js';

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
  <div class="grid grid-cols-[repeat(auto-fit,minmax(min(100%,27rem),1fr))] items-start gap-4">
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
        {#if alerte}<p class="m-0 rounded-md bg-attention-pale px-[0.8rem] py-[0.6rem] text-attention" role="status">{alerte}</p>{/if}
        <dl class="m-0 grid grid-cols-[repeat(auto-fit,minmax(10rem,1fr))] gap-[0.8rem]">
          <div>
            <dt class="etiquette">Prix par mois</dt>
            <dd class="mt-[0.2rem] mb-0 ml-0 text-[1.35rem]">{ab.prix > 0 ? montant(ab.prix, ab.devise) : 'Pas encore fixé'}</dd>
          </div>
          <div>
            <dt class="etiquette">Payé jusqu'au</dt>
            <dd class="mt-[0.2rem] mb-0 ml-0 text-[1.35rem]">
              {ab.payeJusqua ? date(ab.payeJusqua) : '—'}
              {#if restants !== null && restants >= 0}<span class="petit ml-[0.3rem] text-[0.85rem]">({restants === 0 ? "dernier jour" : `encore ${restants} j`})</span>{/if}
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
          <fieldset class="m-0 grid grid-cols-[repeat(auto-fit,minmax(7rem,1fr))] gap-2 border-0 p-0">
            <legend class="etiquette mb-[0.4rem]">Durée</legend>
            {#each ab.mois as m (m)}
              <label class="grid cursor-pointer gap-[0.15rem] rounded-md border px-3 py-[0.6rem] focus-within:outline-2 focus-within:outline-offset-2 focus-within:outline-accent {Number(mois) === m ? 'border-accent shadow-[0_0_0_1px_var(--accent)]' : 'border-trait'}">
                <input class="pointer-events-none absolute opacity-0" type="radio" name="ab-mois" value={m} bind:group={mois} />
                <span class="font-medium">{m} mois</span>
                <span class="text-[0.9rem] text-encre-2">{montant(ab.prix * m, ab.devise)}</span>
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
          <Encadre role="status">
            <Puce ton={tonPaiement[enCours.statut]} class="self-start justify-self-start">{libelles[enCours.statut]}</Puce>
            <p class="m-0">{enCours.montant} {enCours.monnaie} depuis le {tel(enCours.telephone)} ({enCours.nomOperateur})</p>
            {#if enCours.statut === 'en_attente'}
              <p class="petit m-0">Validez la demande sur le téléphone. Cette page se met à jour toute seule.</p>
            {:else if enCours.statut === 'paye'}
              <p class="petit m-0">Merci ! L'abonnement est payé jusqu'au {date(ab.payeJusqua)}.</p>
            {:else if enCours.statut === 'echoue'}
              <p class="petit m-0">{enCours.motif || "Le paiement n'a pas abouti."}</p>
            {:else}
              <p class="petit m-0">Pas encore de réponse de l'opérateur. kassMedical+ vérifie le paiement et repoussera la date s'il est arrivé.</p>
            {/if}
          </Encadre>
        {/if}
      </div>
    {/if}
  </div>
{/if}
