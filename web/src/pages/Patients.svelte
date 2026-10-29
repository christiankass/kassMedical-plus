<script>
  import { onMount } from 'svelte';
  import { api, age } from '../lib/api.js';
  import FormulaireIdentite from '../lib/FormulaireIdentite.svelte';

  let { onSessionPerdue } = $props();

  let q = $state('');
  let inactifs = $state(false);
  let resultats = $state(null);
  let duGroupe = $state([]); // patients des autres sites du groupe
  let ouverture = $state('');
  let erreur = $state('');

  let nouveau = $state(null); // identité en cours de saisie
  let doublons = $state([]);
  let erreurNouveau = $state('');
  let envoi = $state(false);

  // Mêmes états civils que le serveur ; la fiche les renvoie aussi.
  const etatsCivils = ['Célibataire', 'Marié(e)', 'Union libre', 'Divorcé(e)', 'Veuf(ve)'];

  const vide = () => ({
    nom: '', postNom: '', prenom: '', sexe: '', dateNaissance: '', lieuNaissance: '', nationalite: '',
    telephone1: '', telephone2: '', telephone3: '', email: '', profession: '', etatCivil: '',
    ville: '', commune: '', adresse: '', contactNom: '', contactTelephone: '', numeroFosa: '',
  });

  onMount(chercher);

  function gerer(e) {
    if (e.statut === 401) {
      onSessionPerdue(e.message);
      return true;
    }
    return false;
  }

  // On cherche pendant la frappe, avec un petit délai pour ne pas
  // interroger le serveur à chaque lettre.
  let minuterie;
  function pendantFrappe() {
    clearTimeout(minuterie);
    minuterie = setTimeout(chercher, 250);
  }

  async function chercher() {
    erreur = '';
    try {
      resultats = await api.patients.chercher(q.trim(), inactifs);
      duGroupe = q.trim() ? await api.patients.groupe(q.trim()).catch(() => []) : [];
    } catch (e) {
      if (!gerer(e)) erreur = e.message;
    }
  }

  // Ouvre ici le dossier d'un patient venu d'un autre site du groupe.
  async function ouvrirIci(p) {
    erreur = '';
    ouverture = p.site + p.ligne;
    try {
      const rep = await api.patients.reprendre(p.site, p.ligne);
      location.hash = `#/module/patients/${rep.id}`;
    } catch (e) {
      if (!gerer(e)) erreur = e.message;
    } finally {
      ouverture = '';
    }
  }

  function ouvrirNouveau() {
    nouveau = vide();
    // Ce qui a été tapé dans la recherche sert de point de départ.
    const mots = q.trim().split(/\s+/).filter((m) => m && !/\d/.test(m));
    if (mots.length) [nouveau.nom = '', nouveau.postNom = '', nouveau.prenom = ''] = mots;
    if (/^\+?[\d .-]{6,}$/.test(q.trim())) nouveau.telephone1 = q.trim();
    doublons = [];
    erreurNouveau = '';
  }

  async function creer(ev, forcer = false) {
    ev?.preventDefault();
    erreurNouveau = '';
    envoi = true;
    try {
      const rep = await api.patients.creer(nouveau, forcer);
      location.hash = `#/module/patients/${rep.id}`;
    } catch (e) {
      if (gerer(e)) return;
      doublons = e.statut === 409 ? (e.donnees.doublons ?? []) : [];
      erreurNouveau = e.message;
    } finally {
      envoi = false;
    }
  }
</script>

<div class="entete">
  <div class="pile">
    <h1>Patients</h1>
    <p class="sous-titre">Cherchez toujours le patient avant d'ouvrir un nouveau dossier.</p>
  </div>
  {#if !nouveau}<button onclick={ouvrirNouveau}>Nouveau patient</button>{/if}
</div>

{#if nouveau}
  <form class="panneau" onsubmit={(ev) => creer(ev)}>
    <div class="entete">
      <h2>Nouveau patient</h2>
      <span class="petit">Le numéro de dossier est attribué à l'enregistrement.</span>
    </div>
    {#if erreurNouveau}<p class="alerte" role="alert">{erreurNouveau}</p>{/if}
    {#if doublons.length}
      <div class="carte doublons pile">
        <h3>Patients qui ressemblent</h3>
        <ul class="liste-simple">
          {#each doublons as d (d.id)}
            <li>
              <a href="#/module/patients/{d.id}"><strong>{d.nomComplet}</strong></a>
              <span class="mono petit">{d.numero}</span>
              <span class="petit">{age(d.age)} · {d.raison}</span>
            </li>
          {/each}
        </ul>
        <div class="rangee">
          <span class="petit">Ce n'est aucun d'eux ?</span>
          <button type="button" class="secondaire petit-bouton" disabled={envoi} onclick={() => creer(null, true)}>Créer quand même</button>
        </div>
      </div>
    {/if}
    <FormulaireIdentite bind:identite={nouveau} {etatsCivils} prefixe="nouveau" />
    <div class="rangee">
      <button type="submit" disabled={envoi}>{envoi ? 'Enregistrement…' : 'Enregistrer le patient'}</button>
      <button type="button" class="discret" onclick={() => (nouveau = null)}>Annuler</button>
    </div>
  </form>
{/if}

<div class="recherche">
  <label class="champ" style="flex:1">
    <span class="visuellement-cache">Rechercher un patient</span>
    <input
      id="recherche-patient"
      type="search"
      placeholder="Nom, numéro de dossier ou téléphone"
      bind:value={q}
      oninput={pendantFrappe}
      autocomplete="off"
    />
  </label>
  <label class="case"><input type="checkbox" bind:checked={inactifs} onchange={chercher} /> Montrer les dossiers désactivés</label>
</div>

{#if erreur}<p class="alerte" role="alert">{erreur}</p>{/if}

{#if resultats}
  <div class="tableau">
    <table>
      <thead>
        <tr><th>Dossier</th><th>Patient</th><th>Âge</th><th>Téléphone</th><th>Prise en charge</th></tr>
      </thead>
      <tbody>
        {#each resultats as p (p.id)}
          <tr class:inactive={!p.actif} class="cliquable" onclick={() => (location.hash = `#/module/patients/${p.id}`)}>
            <td class="mono">{p.numero}</td>
            <td>
              <a href="#/module/patients/{p.id}" class="nom-patient">{p.nomComplet}</a>
              <span class="petit">{p.sexe === 'F' ? 'F' : 'M'}</span>
              {#if !p.actif}<span class="puce inactif">Désactivé</span>{/if}
            </td>
            <td>{age(p.age)}</td>
            <td class="mono">{p.telephone || '—'}</td>
            <td>
              {#if p.organisme}<span class="puce conventionne">{p.organisme}</span>{:else}<span class="petit">Privé</span>{/if}
            </td>
          </tr>
        {:else}
          <tr><td colspan="5" class="vide">{q.trim() ? 'Aucun patient ne correspond.' : 'Aucun patient enregistré pour l\'instant.'}</td></tr>
        {/each}
      </tbody>
    </table>
  </div>
  {#if !q.trim() && resultats.length}<p class="petit">Les derniers patients enregistrés. Tapez un nom pour chercher dans tous les dossiers.</p>{/if}
  {#if duGroupe.length}
    <h2 style="margin-top:1.5rem">Dans les autres sites du groupe</h2>
    <p class="petit">Ces patients ont un dossier dans un autre site. Ouvrez-le ici pour le soigner : il garde son numéro, et les
      modifications faites ici ou là-bas se rejoignent.</p>
    <div class="tableau">
      <table>
        <thead><tr><th>Dossier</th><th>Patient</th><th>Téléphone</th><th>Site</th><th></th></tr></thead>
        <tbody>
          {#each duGroupe as p (p.site + p.ligne)}
            <tr>
              <td class="mono">{p.numero}</td>
              <td>{p.nomComplet} <span class="petit">{p.sexe}</span></td>
              <td class="mono">{p.telephone || '—'}</td>
              <td>{p.siteNom}</td>
              <td style="text-align:right">
                <button class="secondaire" disabled={ouverture === p.site + p.ligne} onclick={() => ouvrirIci(p)}>Ouvrir le dossier ici</button>
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  {/if}
{/if}
