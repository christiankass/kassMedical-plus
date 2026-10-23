<script>
  // Serveur en ligne : les cliniques abonnées, leur utilisation (en
  // nombres seulement) et leur suspension.
  import { onMount } from 'svelte';
  import { api, dateHeure } from '../lib/api.js';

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

  const adresse = location.origin;
  // Ouvert sur le serveur lui-même : la clinique, elle, doit utiliser
  // l'adresse IP publique du serveur (ou son nom de domaine).
  const surLeServeur = ['127.0.0.1', 'localhost', '[::1]'].includes(location.hostname);
  const adresseClinique = surLeServeur ? `${location.protocol}//<adresse IP du serveur>${location.port ? ':' + location.port : ''}` : adresse;
  const pluriel = (n, mot) => `${n} ${mot}${n > 1 ? 's' : ''}`;

  onMount(charger);

  async function charger() {
    try {
      fiches = await api.admin.abonnements();
    } catch (e) {
      gerer(e);
    }
  }

  function gerer(e) {
    if (e.statut === 401) onSessionPerdue?.(e.message);
    else erreur = e.message;
  }

  function nouveau() {
    erreur = '';
    cleMontree = null;
    action = null;
    formulaire = { nom: '', code: '' };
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
    erreur = '';
    cleMontree = null;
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

<div class="tableau">
  <table>
    <thead>
      <tr>
        <th>Clinique</th><th>État</th><th>Dernier envoi</th><th>Utilisation</th><th></th>
      </tr>
    </thead>
    <tbody>
      {#each fiches as f (f.code)}
        {@const u = f.utilisation}
        <tr>
          <td style="min-width:11rem"><strong>{f.nom}</strong><br /><span class="mono petit">{f.code}</span></td>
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
              <button class="petit-bouton discret" onclick={() => ouvrir(f, 'cle')}>Nouvelle clé</button>
            </div>
          </td>
        </tr>
      {:else}
        <tr><td colspan="5" class="vide">Aucun abonnement pour l'instant. Cliquez sur « Nouvel abonnement » pour relier la première clinique.</td></tr>
      {/each}
    </tbody>
  </table>
</div>
