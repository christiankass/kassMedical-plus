<script>
  import { onMount } from 'svelte';
  import { api, date } from '../lib/api.js';
  import ImportMedicoSoft from './ImportMedicoSoft.svelte';

  // Import des données existantes d'une clinique : patients et stock de la
  // pharmacie, depuis un fichier Excel ou CSV. Le fichier est d'abord
  // analysé (rien n'est enregistré), puis importé quand on confirme.
  let { onModifie, onErreur } = $props();

  const sortes = {
    patients: {
      titre: 'Patients',
      quoi: 'patients',
      aide: "Le registre des patients : un patient par ligne. Les patients déjà enregistrés sont reconnus et ne sont pas ajoutés deux fois. L'ancien numéro du dossier est gardé : on peut le taper dans la recherche.",
      unite: (n) => (n > 1 ? `${n} patients` : `${n} patient`),
      lues: (n) => (n > 1 ? `${n} patients lus` : `${n} patient lu`),
    },
    stock: {
      titre: 'Stock de la pharmacie',
      quoi: 'stock',
      aide: 'Une ligne par lot : un même produit peut revenir sur plusieurs lignes, une par numéro de lot et date de péremption. Les prix sont en monnaie de la clinique. Les produits déjà au catalogue ne sont pas modifiés : seul leur stock est ajouté.',
      unite: (n) => (n > 1 ? `${n} lignes` : `${n} ligne`),
      lues: (n) => (n > 1 ? `${n} lignes lues` : `${n} ligne lue`),
    },
  };

  let sorte = $state('patients');
  let champs = $state(null);
  let fichier = $state(null);
  let rapport = $state(null);
  let resultat = $state(null);
  let erreur = $state('');
  let envoi = $state(false);
  let filtre = $state('');
  let saisie;

  onMount(async () => {
    try {
      champs = await api.champsImport();
    } catch (e) {
      if (!onErreur(e)) erreur = e.message;
    }
  });

  function changerSorte(s) {
    sorte = s;
    recommencer();
  }

  function recommencer() {
    fichier = null;
    rapport = null;
    resultat = null;
    erreur = '';
    filtre = '';
    if (saisie) saisie.value = '';
  }

  async function analyser(e) {
    const f = e.currentTarget.files[0];
    if (!f) return;
    rapport = null;
    resultat = null;
    erreur = '';
    filtre = '';
    fichier = f;
    envoi = true;
    try {
      rapport = await api.importer(sorte, f, true);
    } catch (err) {
      if (!onErreur(err)) erreur = err.message;
      fichier = null;
      if (saisie) saisie.value = '';
    } finally {
      envoi = false;
    }
  }

  async function importer() {
    envoi = true;
    erreur = '';
    try {
      resultat = await api.importer(sorte, fichier, false);
      rapport = null;
      onModifie?.();
    } catch (err) {
      if (!onErreur(err)) erreur = err.message;
    } finally {
      envoi = false;
    }
  }

  const libellesGenre = { erreur: 'Écartée', doublon: 'Doublon', avertissement: 'À vérifier' };
  let remarques = $derived(rapport ? rapport.remarques.filter((r) => !filtre || r.genre === filtre) : []);
  let s = $derived(sortes[sorte]);
  // Les dates de l'aperçu sont écrites à la française.
  const cellule = (v) => (/^\d{4}-\d{2}-\d{2}$/.test(v) ? date(v) : v);
</script>

<section class="pile import">
  <div class="choix-import" role="group" aria-label="Que voulez-vous importer ?">
    {#each Object.values(sortes) as o (o.quoi)}
      <button class="compteur" aria-pressed={sorte === o.quoi} onclick={() => changerSorte(o.quoi)}>
        <span class="titre">{o.titre}</span>
        <span class="petit">{o.quoi === 'patients' ? 'Identité, téléphones, prise en charge' : 'Produits, lots, péremptions, prix'}</span>
      </button>
    {/each}
    <button class="compteur" aria-pressed={sorte === 'medicosoft'} onclick={() => changerSorte('medicosoft')}>
      <span class="titre">Depuis MedicoSoft</span>
      <span class="petit">Patients et historique médical (sauvegarde .psc)</span>
    </button>
  </div>

  {#if sorte === 'medicosoft'}
    <ImportMedicoSoft {onModifie} {onErreur} />
  {:else}

  <div class="carte etapes-import">
    <div class="etape-import">
      <span class="numero-etape" aria-hidden="true">1</span>
      <div class="pile" style="gap:0.5rem">
        <h3>Préparez le fichier</h3>
        <p class="petit" style="margin:0">{s.aide}</p>
        <p style="margin:0">
          <a class="bouton secondaire" href="/api/parametres/import/{sorte}/modele" download>Télécharger le fichier modèle</a>
        </p>
        {#if champs}
          <details>
            <summary>Colonnes reconnues</summary>
            <p class="petit">Les titres sont reconnus sans tenir compte des majuscules ni des accents, et les colonnes peuvent être dans n'importe quel ordre. Les autres colonnes sont ignorées.</p>
            <div class="tableau">
              <table>
                <thead><tr><th>Colonne</th><th>Autres titres acceptés</th><th>Exemple</th></tr></thead>
                <tbody>
                  {#each champs[sorte] as c (c.titre)}
                    <tr>
                      <td><strong>{c.titre}</strong>{#if c.obligatoire} <span class="puce remarque-avertissement">obligatoire</span>{/if}</td>
                      <td class="petit">{(c.autres ?? []).join(', ') || '—'}</td>
                      <td class="mono petit">{c.exemple || ''}</td>
                    </tr>
                  {/each}
                </tbody>
              </table>
            </div>
            {#if sorte === 'patients'}
              <p class="petit">Le nom peut aussi être dans une seule colonne « Nom complet » ou « Noms » : le premier mot est le nom, le deuxième le post-nom, la suite le prénom.</p>
            {/if}
          </details>
        {/if}
      </div>
    </div>

    <div class="etape-import">
      <span class="numero-etape" aria-hidden="true">2</span>
      <div class="pile" style="gap:0.5rem">
        <h3>Choisissez le fichier</h3>
        <label class="champ" style="max-width:28rem">
          Classeur Excel (.xlsx) ou fichier CSV
          <input id="i-fichier" bind:this={saisie} type="file" accept=".xlsx,.csv,application/vnd.openxmlformats-officedocument.spreadsheetml.sheet,text/csv" onchange={analyser} disabled={envoi} />
          <span class="aide">Rien n'est enregistré à cette étape : vous voyez d'abord ce qui sera importé.</span>
        </label>
      </div>
    </div>
  </div>

  {#if erreur}<p class="alerte" role="alert">{erreur}</p>{/if}
  {#if envoi && !rapport}<p class="info">Lecture de « {fichier?.name} »…</p>{/if}

  {#if resultat}
    <div class="succes pile" role="status" style="gap:0.4rem">
      <strong>Import terminé : {sorte === 'patients' ? sortes.patients.unite(resultat.importes) + ' importés' : sortes.stock.unite(resultat.importes) + ' importées'}.</strong>
      {#if resultat.details}<span>{sorte === 'patients' ? `Numéros donnés : ${resultat.details}.` : resultat.details}</span>{/if}
      {#if resultat.doublons + resultat.erreurs > 0}
        <span class="petit">{resultat.doublons + resultat.erreurs} lignes n'ont pas été importées. Corrigez-les dans le fichier puis importez-le à nouveau : ce qui est déjà importé sera reconnu.</span>
      {/if}
      <span class="petit">L'import est inscrit au journal d'audit.</span>
      <div><button class="secondaire petit-bouton" onclick={recommencer}>Importer un autre fichier</button></div>
    </div>
  {/if}

  {#if rapport}
    <section class="pile" aria-label="Analyse du fichier">
      <div class="entete">
        <div class="pile" style="gap:0.2rem">
          <h3>Analyse de « {fichier.name} »</h3>
          <p class="petit" style="margin:0">{s.lues(rapport.lignes)}. Colonnes utilisées : {rapport.colonnes.join(', ')}.
            {#if rapport.ignorees.length}Ignorées : {rapport.ignorees.join(', ')}.{/if}</p>
        </div>
      </div>

      <div class="compteurs">
        <div class="compteur resume-ok"><span class="chiffre">{rapport.importes}</span><span class="titre">à importer</span>
          {#if rapport.avertissements}<span class="petit">{rapport.avertissements} {rapport.avertissements > 1 ? 'remarques' : 'remarque'} à vérifier</span>{/if}</div>
        {#if sorte === 'patients'}
        <button class="compteur resume-doublon" aria-pressed={filtre === 'doublon'} onclick={() => (filtre = filtre === 'doublon' ? '' : 'doublon')} disabled={!rapport.doublons}>
          <span class="chiffre">{rapport.doublons}</span><span class="titre">{sorte === 'patients' ? 'déjà enregistrés' : 'doublons'}</span></button>
        {/if}
        <button class="compteur resume-erreur" aria-pressed={filtre === 'erreur'} onclick={() => (filtre = filtre === 'erreur' ? '' : 'erreur')} disabled={!rapport.erreurs}>
          <span class="chiffre">{rapport.erreurs}</span><span class="titre">écartées (erreur)</span></button>
      </div>

      {#if rapport.apercu.length}
        <h4>Aperçu de ce qui sera enregistré</h4>
        <div class="tableau">
          <table>
            <thead><tr>{#each rapport.apercuTitres as t (t)}<th>{t}</th>{/each}</tr></thead>
            <tbody>
              {#each rapport.apercu as l, i (i)}
                <tr>{#each l as v, j (j)}<td class:mono={j === 0 || j === 1}>{cellule(v) || '—'}</td>{/each}</tr>
              {/each}
            </tbody>
          </table>
        </div>
        {#if rapport.importes > rapport.apercu.length}<p class="petit" style="margin:0">… et {rapport.importes - rapport.apercu.length} autres.</p>{/if}
      {/if}

      {#if rapport.remarques.length}
        <div class="rangee" style="justify-content:space-between">
          <h4>Lignes à regarder</h4>
          <select aria-label="Filtrer les remarques" bind:value={filtre} style="width:auto">
            <option value="">Toutes ({rapport.erreurs + rapport.doublons + rapport.avertissements})</option>
            <option value="erreur">Écartées ({rapport.erreurs})</option>
            {#if sorte === 'patients'}<option value="doublon">Doublons ({rapport.doublons})</option>{/if}
            <option value="avertissement">À vérifier ({rapport.avertissements})</option>
          </select>
        </div>
        <div class="tableau">
          <table>
            <thead><tr><th class="nombre">Ligne</th><th></th><th>{sorte === 'patients' ? 'Patient' : 'Produit'}</th><th>Remarque</th></tr></thead>
            <tbody>
              {#each remarques as r, i (i)}
                <tr>
                  <td class="nombre mono">{r.ligne}</td>
                  <td><span class="puce remarque-{r.genre}">{libellesGenre[r.genre]}</span></td>
                  <td>{r.quoi || '—'}</td>
                  <td>{r.message}</td>
                </tr>
              {:else}
                <tr><td colspan="4" class="vide">Aucune ligne de ce genre.</td></tr>
              {/each}
            </tbody>
          </table>
        </div>
        {#if rapport.remarques.length < rapport.erreurs + rapport.doublons + rapport.avertissements}
          <p class="petit" style="margin:0">Seules les {rapport.remarques.length} premières remarques sont affichées.</p>
        {/if}
      {/if}

      <div class="actions-formulaire">
        <button onclick={importer} disabled={envoi || rapport.importes === 0}>
          {envoi ? 'Import en cours…' : rapport.importes === 0 ? 'Rien à importer' : `Importer ${s.unite(rapport.importes)}`}
        </button>
        <button class="discret" onclick={recommencer} disabled={envoi}>Annuler</button>
        {#if rapport.erreurs + rapport.doublons > 0 && rapport.importes > 0}
          <span class="petit">Les lignes écartées ne seront pas importées.</span>
        {/if}
      </div>
    </section>
  {/if}
  {/if}
</section>
