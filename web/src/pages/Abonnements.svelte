<script>
  // Serveur en ligne : les cliniques abonnées, leur utilisation (en
  // nombres seulement) et leur suspension.
  import { onMount } from 'svelte';
  import { api, date, dateHeure } from '../lib/api.js';
  import { joursRestants } from '../lib/abonnement.js';
  import PaiementKassmedical from './PaiementKassmedical.svelte';

  let { onSessionPerdue } = $props();

  let fiches = $state([]);
  let erreur = $state('');
  let formulaire = $state(null);
  let envoi = $state(false);
  // Clé à donner à la clinique : affichée une seule fois.
  let cleMontree = $state(null);
  let copiee = $state(false);
  // Action en cours sur une ligne : { code, type: 'suspendre' | 'cle', motif }
  let action = $state(null);
  // Tarif en cours de modification : { code, nom, prix, devise, payeJusqua }
  let tarif = $state(null);

  // Groupes : les sites d'un même propriétaire, avec un seul prix.
  let groupes = $state([]);
  const devises = ['USD', 'EUR', 'CDF', 'XAF', 'XOF'];
  // { id?, nom, prix, devise } pendant la création ou la modification
  let formGroupe = $state(null);
  // { id, nom, type: 'suspendre' | 'supprimer', motif }
  let actionGroupe = $state(null);

  const nomDuSite = (code) => fiches.find((f) => f.code === code)?.nom ?? code;
  const groupeSuspendu = (g) => g.sites.length > 0 && g.sites.every((c) => fiches.find((f) => f.code === c)?.suspendue);
  const prix = (g) => `${g.prix.toLocaleString('fr-FR')} ${g.devise} par mois`;

  const adresse = location.origin;
  // Ouvert sur le serveur lui-même : la clinique, elle, doit utiliser
  // l'adresse IP publique du serveur (ou son nom de domaine).
  const surLeServeur = ['127.0.0.1', 'localhost', '[::1]'].includes(location.hostname);
  const adresseClinique = surLeServeur ? `${location.protocol}//<adresse IP du serveur>${location.port ? ':' + location.port : ''}` : adresse;
  const pluriel = (n, mot) => `${n} ${mot}${n > 1 ? 's' : ''}`;

  onMount(charger);

  async function charger() {
    try {
      [fiches, groupes] = await Promise.all([api.admin.abonnements(), api.admin.groupes()]);
    } catch (e) {
      gerer(e);
    }
  }

  function gerer(e) {
    if (e.statut === 401) onSessionPerdue?.(e.message);
    else erreur = e.message;
  }

  function fermerTout() {
    erreur = '';
    cleMontree = null;
    action = null;
    formulaire = null;
    formGroupe = null;
    actionGroupe = null;
    tarif = null;
  }

  function editerTarif(f) {
    fermerTout();
    tarif = { code: f.code, nom: f.nom, prix: f.prix, devise: f.devise || 'USD', payeJusqua: f.payeJusqua };
  }

  async function enregistrerTarif(ev) {
    ev.preventDefault();
    erreur = '';
    envoi = true;
    try {
      const { code, prix, devise, payeJusqua } = tarif;
      await api.admin.tarif(code, { prix: Number(prix) || 0, devise, payeJusqua });
      tarif = null;
      await charger();
    } catch (e) {
      gerer(e);
    } finally {
      envoi = false;
    }
  }

  // Cliniques seules dont l'abonnement se termine dans 7 jours ou moins.
  let finProche = $derived(
    fiches
      .filter((f) => !f.groupeId && f.payeJusqua && joursRestants(f.payeJusqua) <= 7)
      .sort((a, b) => a.payeJusqua.localeCompare(b.payeJusqua)),
  );
  function fin(f) {
    const n = joursRestants(f.payeJusqua);
    if (n < 0) return `terminé depuis le ${date(f.payeJusqua)}`;
    if (n === 0) return "se termine aujourd'hui";
    return `se termine le ${date(f.payeJusqua)} (dans ${n} j)`;
  }

  function nouveau() {
    fermerTout();
    formulaire = { nom: '', code: '' };
  }

  function editerGroupe(g) {
    fermerTout();
    formGroupe = g ? { id: g.id, nom: g.nom, prix: g.prix, devise: g.devise } : { nom: '', prix: 0, devise: 'USD' };
  }

  async function enregistrerGroupe(ev) {
    ev.preventDefault();
    erreur = '';
    envoi = true;
    try {
      const { id, ...g } = formGroupe;
      g.prix = Number(g.prix) || 0;
      if (id) await api.admin.modifierGroupe(id, g);
      else await api.admin.creerGroupe(g);
      formGroupe = null;
      await charger();
    } catch (e) {
      gerer(e);
    } finally {
      envoi = false;
    }
  }

  function ouvrirGroupe(g, type) {
    fermerTout();
    actionGroupe = { id: g.id, nom: g.nom, type, motif: '' };
  }

  async function confirmerGroupe(ev) {
    ev.preventDefault();
    erreur = '';
    envoi = true;
    try {
      if (actionGroupe.type === 'supprimer') await api.admin.supprimerGroupe(actionGroupe.id);
      else await api.admin.suspendreGroupe(actionGroupe.id, true, actionGroupe.motif);
      actionGroupe = null;
      await charger();
    } catch (e) {
      gerer(e);
    } finally {
      envoi = false;
    }
  }

  async function reactiverGroupe(g) {
    erreur = '';
    try {
      await api.admin.suspendreGroupe(g.id, false);
      await charger();
    } catch (e) {
      gerer(e);
    }
  }

  async function ranger(f, valeur) {
    erreur = '';
    try {
      await api.admin.rangerSite(f.code, valeur === '' ? null : Number(valeur));
      await charger();
    } catch (e) {
      gerer(e);
      await charger();
    }
  }

  async function creer(ev) {
    ev.preventDefault();
    erreur = '';
    envoi = true;
    try {
      const { cle } = await api.admin.creerAbonnement(formulaire.code, formulaire.nom);
      montrerCle(formulaire.nom, cle);
      formulaire = null;
      await charger();
    } catch (e) {
      gerer(e);
    } finally {
      envoi = false;
    }
  }

  function montrerCle(nom, cle) {
    copiee = false;
    cleMontree = { nom, cle };
  }

  async function copier(ev) {
    try {
      await navigator.clipboard.writeText(cleMontree.cle);
      copiee = true;
    } catch {
      // Sans presse-papiers (adresse non sécurisée) : on sélectionne la clé.
      ev.currentTarget.closest('.succes').querySelector('input').select();
    }
  }

  function ouvrir(f, type) {
    fermerTout();
    action = { code: f.code, nom: f.nom, type, motif: '' };
  }

  async function confirmer(ev) {
    ev.preventDefault();
    erreur = '';
    envoi = true;
    try {
      if (action.type === 'cle') {
        const { cle } = await api.admin.nouvelleCle(action.code);
        montrerCle(action.nom, cle);
      } else {
        await api.admin.suspendre(action.code, true, action.motif);
      }
      action = null;
      await charger();
    } catch (e) {
      gerer(e);
    } finally {
      envoi = false;
    }
  }

  async function reactiver(f) {
    erreur = '';
    try {
      await api.admin.suspendre(f.code, false);
      await charger();
    } catch (e) {
      gerer(e);
    }
  }
</script>

<div class="entete">
  <div class="pile">
    <h1>Cliniques abonnées</h1>
    <p class="sous-titre">Chaque clinique envoie ici une copie de ses données. Vous ne voyez que des nombres, jamais les dossiers des patients.</p>
  </div>
  {#if !formulaire}<button onclick={nouveau}>Nouvel abonnement</button>{/if}
</div>

{#if erreur}<p class="alerte" role="alert">{erreur}</p>{/if}

{#if finProche.length}
  <div class="attention-fin pile" role="status">
    <strong>Abonnements à surveiller</strong>
    <ul>
      {#each finProche as f (f.code)}
        <li>{f.nom} : {fin(f)}{f.suspendue ? ' · déjà suspendue' : ''}</li>
      {/each}
    </ul>
    <p class="petit" style="margin:0">Aucune clinique n'est suspendue toute seule : c'est vous qui décidez.</p>
  </div>
{/if}

{#if cleMontree}
  <div class="succes pile" role="status">
    <p style="margin:0"><strong>Clé de liaison de {cleMontree.nom}.</strong> Copiez-la maintenant : elle ne sera plus jamais affichée.</p>
    <div class="rangee">
      <input class="mono" style="flex:1;min-width:16rem" readonly value={cleMontree.cle} onfocus={(e) => e.currentTarget.select()} aria-label="Clé de liaison" />
      <button class="petit-bouton" onclick={copier}>{copiee ? 'Copiée' : 'Copier'}</button>
    </div>
    <p class="petit" style="margin:0">
      Sur le serveur de la clinique, ouvrez l'espace administrateur, cliquez sur « Liaison » à côté de la clinique, puis
      collez l'adresse <code>{adresseClinique}</code> et cette clé.
      {#if surLeServeur}Remplacez <code>&lt;adresse IP du serveur&gt;</code> par son adresse publique (celle du VPS).{/if}
    </p>
  </div>
{/if}

{#if formulaire}
  <form class="panneau" onsubmit={creer}>
    <h2>Nouvel abonnement</h2>
    <div class="grille-champs">
      <label class="champ">Nom de la clinique <input id="a-nom" bind:value={formulaire.nom} required /></label>
      <label class="champ">
        Code de la clinique
        <input id="a-code" class="mono" bind:value={formulaire.code} required />
        <span class="aide">Exactement le même code que sur le serveur de la clinique.</span>
      </label>
    </div>
    <div class="rangee">
      <button type="submit" disabled={envoi}>{envoi ? 'Création…' : 'Créer et afficher la clé'}</button>
      <button type="button" class="discret" onclick={() => (formulaire = null)}>Annuler</button>
    </div>
  </form>
{/if}

{#if tarif}
  <form class="panneau" onsubmit={enregistrerTarif}>
    <h2>Abonnement de {tarif.nom}</h2>
    <div class="grille-champs">
      <label class="champ">
        Prix par mois
        <input id="t-prix" type="number" min="0" step="1" bind:value={tarif.prix} required />
        <span class="aide">0 = pas de paiement en ligne pour cette clinique.</span>
      </label>
      <label class="champ">
        Devise
        <select id="t-devise" bind:value={tarif.devise}>
          {#each devises as d}<option>{d}</option>{/each}
        </select>
        <span class="aide">Une monnaie que les téléphones du pays de la clinique acceptent (USD ou CDF en RDC…).</span>
      </label>
      <label class="champ">
        Payé jusqu'au
        <input id="t-fin" type="date" bind:value={tarif.payeJusqua} />
        <span class="aide">À remplir pour un paiement reçu autrement (espèces, virement).</span>
      </label>
    </div>
    <div class="rangee">
      <button type="submit" disabled={envoi}>{envoi ? 'Enregistrement…' : 'Enregistrer'}</button>
      <button type="button" class="discret" onclick={() => (tarif = null)}>Annuler</button>
    </div>
  </form>
{/if}

{#if action}
  <form class="panneau" onsubmit={confirmer}>
    {#if action.type === 'cle'}
      <h2>Nouvelle clé pour {action.nom}</h2>
      <p class="petit" style="margin:0">
        L'ancienne clé ne marchera plus : la clinique n'enverra plus rien tant que la nouvelle n'est pas collée sur son serveur.
      </p>
    {:else}
      <h2>Suspendre {action.nom}</h2>
      <p class="petit" style="margin:0">
        Au prochain envoi, plus personne ne pourra se connecter dans cette clinique. Le motif leur sera affiché.
      </p>
      <label class="champ">
        Motif
        <input id="a-motif" bind:value={action.motif} placeholder="Abonnement d'octobre non réglé" required />
      </label>
    {/if}
    <div class="rangee">
      <button type="submit" class:danger={action.type === 'suspendre'} disabled={envoi}>
        {action.type === 'cle' ? 'Créer la nouvelle clé' : 'Suspendre la clinique'}
      </button>
      <button type="button" class="discret" onclick={() => (action = null)}>Annuler</button>
    </div>
  </form>
{/if}

<PaiementKassmedical onErreur={(e) => (gerer(e), true)} />

<section class="pile" aria-labelledby="titre-groupes">
  <div class="entete">
    <div class="pile">
      <h2 id="titre-groupes">Groupes de sites</h2>
      <p class="sous-titre">Les sites d'un même propriétaire (par exemple une clinique et son extension) paient un seul prix pour tout le groupe.</p>
    </div>
    {#if !formGroupe}<button class="secondaire" onclick={() => editerGroupe(null)}>Nouveau groupe</button>{/if}
  </div>

  {#if formGroupe}
    <form class="panneau" onsubmit={enregistrerGroupe}>
      <h2>{formGroupe.id ? `Modifier ${formGroupe.nom}` : 'Nouveau groupe'}</h2>
      <div class="grille-champs">
        <label class="champ">Nom du groupe <input id="g-nom" bind:value={formGroupe.nom} placeholder="Tshiamala" required /></label>
        <label class="champ">
          Prix par mois
          <input id="g-prix" type="number" min="0" step="1" bind:value={formGroupe.prix} required />
          <span class="aide">Pour tous les sites du groupe ensemble.</span>
        </label>
        <label class="champ">
          Devise
          <select id="g-devise" bind:value={formGroupe.devise}>
            {#each devises as d}<option>{d}</option>{/each}
          </select>
        </label>
      </div>
      <div class="rangee">
        <button type="submit" disabled={envoi}>{envoi ? 'Enregistrement…' : 'Enregistrer le groupe'}</button>
        <button type="button" class="discret" onclick={() => (formGroupe = null)}>Annuler</button>
      </div>
    </form>
  {/if}

  {#if actionGroupe}
    <form class="panneau" onsubmit={confirmerGroupe}>
      {#if actionGroupe.type === 'supprimer'}
        <h2>Supprimer le groupe {actionGroupe.nom}</h2>
        <p class="petit" style="margin:0">Ses sites redeviennent des cliniques seules. Leurs abonnements, leurs clés et leurs données ne bougent pas.</p>
      {:else}
        <h2>Suspendre tout le groupe {actionGroupe.nom}</h2>
        <p class="petit" style="margin:0">Au prochain envoi, plus personne ne pourra se connecter dans aucun des sites du groupe. Le motif leur sera affiché.</p>
        <label class="champ">
          Motif
          <input id="g-motif" bind:value={actionGroupe.motif} placeholder="Abonnement du groupe non réglé" required />
        </label>
      {/if}
      <div class="rangee">
        <button type="submit" class="danger" disabled={envoi}>
          {actionGroupe.type === 'supprimer' ? 'Supprimer le groupe' : 'Suspendre le groupe'}
        </button>
        <button type="button" class="discret" onclick={() => (actionGroupe = null)}>Annuler</button>
      </div>
    </form>
  {/if}

  <div class="tableau">
    <table>
      <thead>
        <tr><th>Groupe</th><th>Prix</th><th>Sites</th><th></th></tr>
      </thead>
      <tbody>
        {#each groupes as g (g.id)}
          <tr>
            <td style="min-width:10rem">
              <strong>{g.nom}</strong>
              {#if groupeSuspendu(g)}<br /><span class="puce gravite-severe">Suspendu</span>{/if}
            </td>
            <td>{prix(g)}</td>
            <td>
              {#if g.sites.length}
                {g.sites.map(nomDuSite).join(', ')}
              {:else}
                <span class="petit">Aucun site : rangez-les dans le tableau des cliniques ci-dessous.</span>
              {/if}
            </td>
            <td>
              <div class="rangee" style="flex-wrap:nowrap">
                <button class="petit-bouton discret" onclick={() => editerGroupe(g)}>Modifier</button>
                {#if groupeSuspendu(g)}
                  <button class="petit-bouton" onclick={() => reactiverGroupe(g)}>Réactiver</button>
                {:else if g.sites.length}
                  <button class="petit-bouton danger" onclick={() => ouvrirGroupe(g, 'suspendre')}>Suspendre</button>
                {/if}
                <button class="petit-bouton discret" onclick={() => ouvrirGroupe(g, 'supprimer')}>Supprimer</button>
              </div>
            </td>
          </tr>
        {:else}
          <tr><td colspan="4" class="vide">Aucun groupe. Une clinique seule n'en a pas besoin.</td></tr>
        {/each}
      </tbody>
    </table>
  </div>
</section>

<h2>Cliniques</h2>
<div class="tableau">
  <table>
    <thead>
      <tr>
        <th>Clinique</th><th>Groupe</th><th>Abonnement</th><th>État</th><th>Dernier envoi</th><th>Utilisation</th><th></th>
      </tr>
    </thead>
    <tbody>
      {#each fiches as f (f.code)}
        {@const u = f.utilisation}
        <tr>
          <td style="min-width:11rem"><strong>{f.nom}</strong><br /><span class="mono petit">{f.code}</span></td>
          <td>
            <select style="min-width:8rem" aria-label="Groupe de {f.nom}" value={f.groupeId ?? ''} onchange={(e) => ranger(f, e.currentTarget.value)}>
              <option value="">Seule</option>
              {#each groupes as g (g.id)}<option value={g.id}>{g.nom}</option>{/each}
            </select>
          </td>
          <td>
            {#if f.groupeId}
              <span class="petit">Avec le groupe</span>
            {:else}
              <span class="nowrap">{f.prix > 0 ? `${f.prix.toLocaleString('fr-FR')} ${f.devise} / mois` : 'Prix non fixé'}</span>
              <br /><span class="petit nowrap">{f.payeJusqua ? `Jusqu'au ${date(f.payeJusqua)}` : 'Aucune date de fin'}</span>
            {/if}
          </td>
          <td>
            {#if f.suspendue}
              <span class="puce gravite-severe" title={f.motif}>Suspendue</span>
              <br /><span class="petit">{f.motif}</span>
            {:else}
              <span class="puce actif">Active</span>
            {/if}
          </td>
          <td>
            {#if f.derniereSynchro}
              {dateHeure(f.derniereSynchro)}
              {#if f.enAttente > 0}<br /><span class="petit">{f.enAttente} lignes encore à venir</span>{/if}
            {:else}
              <span class="petit">Jamais reçu</span>
            {/if}
          </td>
          <td>
            {#if u}
              {pluriel(u.patients, 'patient')}, {pluriel(u.comptes, 'compte')}
              <br /><span class="petit">Ce mois : {pluriel(u.passagesDuMois, 'passage')}, {pluriel(u.consultationsDuMois, 'consultation')}</span>
              <br /><span class="petit">{u.tailleMo.toFixed(1).replace('.', ',')} Mo</span>
            {:else}
              <span class="petit">Rien reçu</span>
            {/if}
          </td>
          <td>
            <div class="rangee" style="flex-wrap:nowrap">
              {#if f.suspendue}
                <button class="petit-bouton" onclick={() => reactiver(f)}>Réactiver</button>
              {:else}
                <button class="petit-bouton danger" onclick={() => ouvrir(f, 'suspendre')}>Suspendre</button>
              {/if}
              {#if !f.groupeId}<button class="petit-bouton discret" onclick={() => editerTarif(f)}>Tarif</button>{/if}
              <button class="petit-bouton discret" onclick={() => ouvrir(f, 'cle')}>Nouvelle clé</button>
            </div>
          </td>
        </tr>
      {:else}
        <tr><td colspan="7" class="vide">Aucun abonnement pour l'instant. Cliquez sur « Nouvel abonnement » pour relier la première clinique.</td></tr>
      {/each}
    </tbody>
  </table>
</div>

<style>
  .attention-fin { gap: 0.4rem; padding: 0.8rem 1rem; border-radius: 12px; background: var(--attention-pale); color: var(--attention); }
  .nowrap { white-space: nowrap; }
  .attention-fin ul { margin: 0; padding-left: 1.2rem; }
</style>
