<script>
  import { api, date } from '../lib/api.js';

  // Reprise d'une clinique qui quitte MedicoSoft : on envoie la sauvegarde
  // de sa base (fichier .psc fait avec Navicat). Le fichier est d'abord
  // analysé (rien n'est enregistré), puis repris quand on confirme.
  let { onModifie, onErreur } = $props();

  let fichier = $state(null);
  // Le contenu est lu une seule fois, au choix du fichier : le second envoi
  // (l'import) ne relit pas le disque. Sous Windows, un fichier touché entre
  // les deux (antivirus, OneDrive, Navicat) faisait échouer l'envoi.
  let contenu = null;
  let rapport = $state(null);
  let resultat = $state(null);
  let erreur = $state('');
  let envoi = $state(false);
  let saisie;

  const lignes = [
    ['patients', 'Patients'],
    ['consultations', 'Consultations'],
    ['diagnostics', 'Diagnostics'],
    ['traitements', 'Traitements prescrits'],
    ['examens', 'Examens (laboratoire et imagerie)'],
    ['constantes', 'Prises de constantes vitales'],
    ['antecedents', 'Antécédents'],
    ['rendezVous', 'Rendez-vous'],
  ];
  const nb = (n) => n.toLocaleString('fr-FR');

  function recommencer() {
    fichier = null;
    contenu = null;
    rapport = null;
    resultat = null;
    erreur = '';
    if (saisie) saisie.value = '';
  }

  async function analyser(e) {
    const f = e.currentTarget.files[0];
    if (!f) return;
    rapport = null;
    resultat = null;
    erreur = '';
    fichier = f;
    envoi = true;
    try {
      try {
        contenu = new Blob([await f.arrayBuffer()]);
      } catch {
        throw new Error("Le fichier n'a pas pu être lu. Copiez-le sur le bureau de cet ordinateur, puis choisissez-le à nouveau.");
      }
      rapport = await api.importerMedicoSoft(f.name, contenu, true);
    } catch (err) {
      if (!onErreur(err)) erreur = err.message;
      fichier = null;
      contenu = null;
      if (saisie) saisie.value = '';
    } finally {
      envoi = false;
    }
  }

  async function importer() {
    envoi = true;
    erreur = '';
    try {
      resultat = await api.importerMedicoSoft(fichier.name, contenu, false);
      rapport = null;
      contenu = null;
      onModifie?.();
    } catch (err) {
      if (onErreur(err)) return;
      erreur = err.message;
      if (err.statut === 0) {
        // Le serveur répond-il encore ? Si oui, c'est l'envoi qui a été
        // coupé : on peut relancer sans risque, rien n'est repris deux fois.
        try {
          await api.config();
          erreur = "L'envoi a été interrompu avant la fin. Cliquez à nouveau sur le bouton : ce qui a déjà été repris ne sera pas doublé.";
        } catch {
          erreur = "Le serveur kassMedical+ s'est arrêté pendant l'import. Attendez une minute qu'il redémarre, puis cliquez à nouveau sur le bouton : ce qui a déjà été repris ne sera pas doublé.";
        }
      }
    } finally {
      envoi = false;
    }
  }

  let total = $derived(rapport ? lignes.reduce((n, [k]) => n + rapport[k].repris, 0) : 0);
</script>

<div class="carte etapes-import">
  <div class="etape-import">
    <span class="numero-etape" aria-hidden="true">1</span>
    <div class="pile" style="gap:0.5rem">
      <h3>Faites la sauvegarde de MedicoSoft</h3>
      <p class="petit" style="margin:0">Sur l'ordinateur où se trouve la base de MedicoSoft, ouvrez Navicat, faites une sauvegarde de la base (« Backup ») et prenez le fichier <span class="mono">.psc</span> créé. kassMedical+ en reprend les patients et leur historique médical : consultations, diagnostics, traitements, examens (rendus ou non), constantes vitales, antécédents et rendez-vous.</p>
      <p class="petit" style="margin:0">Les patients déjà enregistrés ici sont reconnus. Vous pouvez envoyer plus tard une sauvegarde plus récente : seul ce qui est nouveau sera ajouté.</p>
    </div>
  </div>
  <div class="etape-import">
    <span class="numero-etape" aria-hidden="true">2</span>
    <div class="pile" style="gap:0.5rem">
      <h3>Choisissez la sauvegarde</h3>
      <label class="champ" style="max-width:28rem">
        Sauvegarde MedicoSoft (.psc)
        <input id="i-medicosoft" bind:this={saisie} type="file" accept=".psc" onchange={analyser} disabled={envoi} />
        <span class="aide">Rien n'est enregistré à cette étape : vous voyez d'abord ce qui sera repris.</span>
      </label>
    </div>
  </div>
</div>

{#if erreur}<p class="alerte" role="alert">{erreur}</p>{/if}
{#if envoi && !rapport}<p class="info" role="status">Lecture de « {fichier?.name} »… Cela peut prendre une minute.</p>{/if}

{#if resultat}
  <div class="succes pile" role="status" style="gap:0.4rem">
    <strong>Reprise terminée : {nb(resultat.patients.repris)} patients et {nb(resultat.consultations.repris)} consultations ajoutés.</strong>
    <span class="petit">Examens : {nb(resultat.examens.repris)}, constantes vitales : {nb(resultat.constantes.repris)}, rendez-vous : {nb(resultat.rendezVous.repris)}.</span>
    {#if resultat.comptes.length}
      <span class="petit">Les médecins de MedicoSoft ont un compte désactivé ici (Paramètres > Personnel) : activez celui des médecins qui travaillent encore à la clinique.</span>
    {/if}
    <span class="petit">La reprise est inscrite au journal d'audit.</span>
    <div><button class="secondaire petit-bouton" onclick={recommencer}>Envoyer une autre sauvegarde</button></div>
  </div>
{/if}

{#if rapport}
  <section class="pile" aria-label="Analyse de la sauvegarde">
    <div class="pile" style="gap:0.2rem">
      <h3>Analyse de « {fichier.name} »</h3>
      <p class="petit" style="margin:0">
        {rapport.clinique || 'Clinique inconnue'}{rapport.du ? ` · données du ${date(rapport.du)} au ${date(rapport.au)}` : ''}
      </p>
    </div>

    <div class="tableau">
      <table>
        <thead><tr><th>Données</th><th class="nombre">Dans MedicoSoft</th><th class="nombre">À reprendre</th><th class="nombre">Déjà ici</th><th class="nombre">Non repris</th></tr></thead>
        <tbody>
          {#each lignes as [cle, titre] (cle)}
            <tr>
              <td>{titre}</td>
              <td class="nombre mono">{nb(rapport[cle].total)}</td>
              <td class="nombre mono"><strong>{nb(rapport[cle].repris)}</strong></td>
              <td class="nombre mono">{nb(rapport[cle].deja)}</td>
              <td class="nombre mono">{nb(rapport[cle].ecarte)}</td>
            </tr>
          {/each}
          <tr>
            <td>Factures</td>
            <td class="nombre mono">{nb(rapport.factures)}</td>
            <td class="nombre mono">0</td><td></td><td class="nombre mono">{nb(rapport.factures)}</td>
          </tr>
        </tbody>
      </table>
    </div>

    <ul class="petit pile" style="gap:0.25rem;margin:0">
      {#each rapport.remarques as r, i (i)}<li>{r}</li>{/each}
      <li>Les factures de MedicoSoft ne sont pas reprises : la caisse de kassMedical+ commence avec vos prochaines factures.</li>
      {#if rapport.patients.deja}
        <li>« Déjà ici » pour les patients : fiches déjà enregistrées, ou fiches en double dans MedicoSoft (même nom et même date de naissance). Leur historique est rattaché au même dossier.</li>
      {/if}
      {#if rapport.comptes.length}
        <li>{rapport.comptes.length} médecins de MedicoSoft recevront un compte désactivé, pour que leurs consultations portent leur nom : {rapport.comptes.join(', ')}.</li>
      {/if}
    </ul>

    <div class="actions-formulaire">
      <button onclick={importer} disabled={envoi || total === 0}>
        {envoi ? 'Reprise en cours…' : total === 0 ? 'Rien de nouveau à reprendre' : 'Reprendre ces données'}
      </button>
      <button class="discret" onclick={recommencer} disabled={envoi}>Annuler</button>
    </div>
  </section>
{/if}
