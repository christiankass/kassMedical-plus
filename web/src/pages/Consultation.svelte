<script>
  import { onMount, onDestroy } from 'svelte';
  import { api, age, dateHeure, heure } from '../lib/api.js';
  import ChoixDiagnostics from '../lib/ChoixDiagnostics.svelte';
  import RedactionOrdonnance from '../lib/RedactionOrdonnance.svelte';
  import ResultatsExamen from '../lib/ResultatsExamen.svelte';
  import Icone from '../lib/Icone.svelte';

  // Une consultation, de l'ouverture à la clôture. Les textes
  // s'enregistrent tout seuls quand le médecin s'arrête d'écrire.
  // distance : médecin connecté depuis chez lui (seulement ses téléconsultations).
  let { id, onSessionPerdue, distance = false } = $props();

  let d = $state(null); // { consultation, modifiable, auteur, contexte }
  let refs = $state(null);
  let erreur = $state(null);
  let erreurAction = $state('');
  let message = $state('');

  let sections = $state(null);
  let etat = $state(''); // '', 'attente', 'envoi', 'ok', 'erreur'
  let enregistreLe = $state(null);
  let dernierEnvoi = '';
  let minuterie;

  onMount(async () => {
    try {
      [d, refs] = await Promise.all([api.consultations.lire(id), api.consultations.references()]);
      sections = extraireSections(d.consultation);
      dernierEnvoi = JSON.stringify(sections);
      sortir = !!d.consultation.passageId;
    } catch (e) {
      if (!gerer(e)) erreur = e;
    }
    window.addEventListener('beforeunload', avantDepart);
  });

  onDestroy(() => {
    window.removeEventListener('beforeunload', avantDepart);
    if (etat === 'attente') sauver();
  });

  function avantDepart(ev) {
    if (etat === 'attente' || etat === 'envoi') {
      sauver();
      ev.preventDefault();
    }
  }

  function gerer(e) {
    if (e.statut === 401) {
      onSessionPerdue(e.message);
      return true;
    }
    return false;
  }

  const CLES = ['plainte', 'histoire', 'interrogatoire', 'examenPhysique', 'soins', 'conduite', 'ordonnanceSortie'];
  const extraireSections = (c) => Object.fromEntries(CLES.map((k) => [k, c[k] ?? '']));

  // ---------- Enregistrement automatique des textes ----------
  function modifie() {
    etat = 'attente';
    clearTimeout(minuterie);
    minuterie = setTimeout(sauver, 1200);
  }

  async function sauver() {
    clearTimeout(minuterie);
    const corps = $state.snapshot(sections);
    const json = JSON.stringify(corps);
    if (json === dernierEnvoi) {
      if (etat !== 'erreur') etat = enregistreLe ? 'ok' : '';
      return true;
    }
    etat = 'envoi';
    try {
      await api.consultations.enregistrer(id, corps);
      dernierEnvoi = json;
      enregistreLe = new Date();
      etat = JSON.stringify($state.snapshot(sections)) === json ? 'ok' : 'attente';
      if (etat === 'attente') minuterie = setTimeout(sauver, 1200);
      return true;
    } catch (e) {
      if (!gerer(e)) {
        etat = 'erreur';
        erreurAction = e.message;
      }
      return false;
    }
  }

  // ---------- Actions qui rechargent la consultation ----------
  async function agir(action, texte = '') {
    erreurAction = message = '';
    try {
      await action();
      d = await api.consultations.lire(id);
      if (texte) message = texte;
      return true;
    } catch (e) {
      if (!gerer(e)) erreurAction = e.message;
      return false;
    }
  }

  const changerDiagnostics = (liste) => agir(() => api.consultations.diagnostics(id, liste));

  // ---------- Examens ----------
  const etatsLabo = {
    a_prendre: { titre: 'Envoyé', classe: 'inactif' },
    en_cours: { titre: 'En cours au labo', classe: 'gravite-moderee' },
    a_valider: { titre: 'En cours au labo', classe: 'gravite-moderee' },
    valide: { titre: 'Résultat rendu', classe: 'actif' },
  };
  let typeExamen = $state('labo');
  let filtreExamen = $state('');
  let urgent = $state(false);
  let examenLibre = $state('');

  let demandes = $derived(d?.consultation.examens.filter((e) => e.statut === 'demande') ?? []);
  // Repris de MedicoSoft : demandés là-bas mais jamais rendus.
  const NON_RENDU = 'Non rendu dans MedicoSoft';
  let annules = $derived(d?.consultation.examens.filter((e) => e.statut === 'annule' && e.note !== NON_RENDU) ?? []);
  let nonRendus = $derived(d?.consultation.examens.filter((e) => e.statut === 'annule' && e.note === NON_RENDU) ?? []);
  let familles = $derived.by(() => {
    if (!refs) return [];
    const f = filtreExamen.trim().toLowerCase();
    const res = new Map();
    for (const e of refs.examens[typeExamen]) {
      if (f && !(e.libelle.toLowerCase().includes(f) || e.code.toLowerCase().includes(f))) continue;
      if (!res.has(e.famille)) res.set(e.famille, []);
      res.get(e.famille).push(e);
    }
    return [...res];
  });
  const demandeDe = (e) => demandes.find((x) => x.type === typeExamen && x.code === e.code);

  function basculerExamen(e) {
    const deja = demandeDe(e);
    if (deja) agir(() => api.consultations.annulerExamen(id, deja.id), `${e.libelle} : demande annulée.`);
    else agir(() => api.consultations.demanderExamen(id, { type: typeExamen, code: e.code, urgent }));
  }

  async function ajouterExamenLibre(ev) {
    ev.preventDefault();
    if (await agir(() => api.consultations.demanderExamen(id, { type: typeExamen, libelle: examenLibre, urgent }))) examenLibre = '';
  }

  // ---------- Avis ----------
  let avis = $state({ medecinId: null, question: '' });
  async function demanderAvis(ev) {
    ev.preventDefault();
    const nom = refs.confreres.find((m) => m.id === avis.medecinId)?.nomComplet;
    if (await agir(() => api.consultations.demanderAvis(id, avis.medecinId, avis.question), `Demande d'avis envoyée à ${nom}.`))
      avis = { medecinId: null, question: '' };
  }

  // ---------- Téléconsultation ----------
  // L'appel s'ouvre dans sa propre fenêtre (page du serveur en ligne) :
  // le médecin écrit la consultation ici pendant qu'il parle au patient.
  let ouvertureAppel = $state(false);
  async function ouvrirAppel() {
    erreurAction = '';
    ouvertureAppel = true;
    try {
      const r = await api.consultations.appel(id);
      const f = window.open(r.adresse, 'appel-kassmedical', 'width=960,height=680');
      if (!f) location.href = r.adresse;
    } catch (e) {
      if (!gerer(e)) erreurAction = e.message;
    } finally {
      ouvertureAppel = false;
    }
  }

  // ---------- Clôture ----------
  let sortir = $state(true);
  let confirmation = $state(false);
  let redaction = $state();
  async function cloturer() {
    if (!(await sauver())) return;
    if (redaction && !(await redaction.finaliser())) {
      erreurAction = "Complétez l'ordonnance (posologie et quantité de chaque médicament) avant de clôturer.";
      confirmation = false;
      return;
    }
    if (await agir(() => api.consultations.cloturer(id, sortir), 'Consultation clôturée.')) confirmation = false;
  }

  let c = $derived(d?.consultation);
  let ctx = $derived(d?.contexte);
  let modifiable = $derived(d?.modifiable);

  // Constantes affichées dans le résumé, avec leur unité.
  const CONSTANTES = [
    { cle: 'temperature', nom: 'T°', unite: '°C' },
    { cle: 'tension', nom: 'TA', unite: 'mmHg' },
    { cle: 'pouls', nom: 'Pouls', unite: '/min' },
    { cle: 'frequenceResp', nom: 'FR', unite: '/min' },
    { cle: 'spo2', nom: 'SpO₂', unite: '%' },
    { cle: 'glycemie', nom: 'Glycémie', unite: 'g/L' },
    { cle: 'poids', nom: 'Poids', unite: 'kg' },
    { cle: 'imc', nom: 'IMC', unite: '' },
  ];
  const nombre = (v) => String(Math.round(v * 10) / 10).replace('.', ',');
  function valeurConstante(k, cst) {
    if (k === 'tension') {
      if (cst.tensionSystolique == null) return null;
      return {
        texte: `${nombre(cst.tensionSystolique)}/${cst.tensionDiastolique != null ? nombre(cst.tensionDiastolique) : '—'}`,
        anomalie: cst.anomalies?.tensionSystolique || cst.anomalies?.tensionDiastolique,
      };
    }
    if (cst[k] == null) return null;
    return { texte: nombre(cst[k]), anomalie: cst.anomalies?.[k] };
  }

  let antecedents = $derived(
    ctx
      ? [
          ['Médicaux', ctx.infos.antecedentsMedicaux],
          ['Chirurgicaux', ctx.infos.antecedentsChirurgicaux],
          ['Familiaux', ctx.infos.antecedentsFamiliaux],
          ['Gynéco-obstétricaux', ctx.infos.antecedentsGyneco],
          ['Mode de vie', ctx.infos.modeDeVie],
        ].filter(([, v]) => v)
      : [],
  );

  // Parties repliables : ouvertes d'office les essentielles et celles
  // qui ont déjà du contenu.
  const ouverte = (cle, essentielle) => essentielle || !!sections?.[cle];
</script>

{#if erreur}
  <div class="carte refus">
    <h1>{erreur.statut === 404 ? 'Consultation introuvable' : 'Erreur'}</h1>
    <p>{erreur.message}</p>
    <a href="#/module/consultations">Retour aux consultations</a>
  </div>
{:else if d && sections}
  <a class="retour petit" href="#/module/consultations">← Mes consultations</a>

  <div class="bandeau-patient carte">
    <div class="pile" style="gap:0.2rem">
      <h1>{c.patient.nomComplet}</h1>
      <div class="infos-patient">
        <span class="mono">{c.patient.numero}</span>
        <span>{c.patient.sexe === 'F' ? 'Femme' : 'Homme'}, {age(c.patient.age)}</span>
        {#if ctx.infos.groupeSanguin}<span class="puce groupe">{ctx.infos.groupeSanguin}</span>{/if}
        {#if ctx.infos.electrophorese}<span>Électrophorèse {ctx.infos.electrophorese}</span>{/if}
      </div>
    </div>
    <div class="pile" style="gap:0.2rem; justify-items:end">
      {#if c.statut === 'ouverte'}
        <span class="puce info">Ouverte à {heure(c.commenceLe)}</span>
      {:else}
        <span class="puce actif">Clôturée le {dateHeure(c.clotureLe)}</span>
      {/if}
      <span class="petit">{c.medecin}</span>
      {#if !distance}<a class="petit" href="#/module/patients/{c.patient.id}">Ouvrir le dossier</a>{/if}
    </div>
  </div>

  {#if ctx.allergies.length}
    <div class="bandeau-allergies" role="alert">
      <strong>Allergies :</strong>
      {#each ctx.allergies as a, i (a.id)}
        <span class:severe={a.gravite === 'severe'}>{a.substance}{a.gravite === 'severe' ? ' (sévère)' : ''}</span>{i < ctx.allergies.length - 1 ? ', ' : ''}
      {/each}
    </div>
  {/if}

  {#if d.teleconsultation}
    {@const t = d.teleconsultation}
    <div class="carte bandeau-appel">
      <span class="pastille-appel"><Icone nom="video" taille={24} /></span>
      <div class="pile" style="gap:0.1rem">
        <strong>Téléconsultation de {heure(t.debut)}</strong>
        <span class="petit">
          {#if t.paiement && !t.paiement.paye}
            Pas encore payée ({t.paiement.reste} {t.paiement.monnaie} à payer) : le patient ne peut pas rejoindre l'appel avant.
          {:else if c.statut === 'ouverte'}
            L'appel s'ouvre dans une autre fenêtre. Écrivez la consultation ici pendant l'appel.
          {:else}
            Consultation faite à distance, par appel vidéo.
          {/if}
        </span>
      </div>
      {#if c.statut === 'ouverte' && d.auteur}
        <button onclick={ouvrirAppel} disabled={ouvertureAppel}>
          <Icone nom="video" taille={18} />{ouvertureAppel ? 'Préparation…' : "Ouvrir l'appel vidéo"}
        </button>
      {/if}
    </div>
  {/if}

  {#if !d.auteur}
    <p class="info">Consultation de {c.medecin} : vous la lisez sans pouvoir la modifier.</p>
  {/if}
  {#if message}<p class="succes" role="status">{message}</p>{/if}
  {#if erreurAction}<p class="alerte" role="alert">{erreurAction}</p>{/if}

  <div class="consultation">
    <div class="pile" style="gap:0.75rem">
      <!-- ===== Textes ===== -->
      <details class="partie" open={ouverte('plainte', true)}>
        <summary><span class="num">1</span> Plainte et histoire de la maladie</summary>
        <div class="pile corps-partie">
          {#if modifiable}
            <label class="champ">Plainte principale <input id="c-plainte" bind:value={sections.plainte} oninput={modifie} placeholder="Fièvre et céphalées depuis 3 jours" /></label>
            <label class="champ">Histoire de la maladie <textarea id="c-histoire" rows="4" bind:value={sections.histoire} oninput={modifie}></textarea></label>
          {:else}
            <div><span class="etiquette">Plainte</span><p class="texte-lu">{sections.plainte || '—'}</p></div>
            <div><span class="etiquette">Histoire</span><p class="texte-lu">{sections.histoire || '—'}</p></div>
          {/if}
        </div>
      </details>

      <details class="partie" open={ouverte('interrogatoire', false)}>
        <summary><span class="num">2</span> Interrogatoire (revue des appareils)</summary>
        <div class="pile corps-partie">
          {#if antecedents.length}
            <dl class="rappel">
              {#each antecedents as [nom, texte] (nom)}<div><dt>{nom}</dt><dd>{texte}</dd></div>{/each}
            </dl>
          {/if}
          {#if modifiable}
            <textarea id="c-interrogatoire" rows="3" aria-label="Interrogatoire" bind:value={sections.interrogatoire} oninput={modifie} placeholder="Digestif, urinaire, respiratoire…"></textarea>
          {:else}
            <p class="texte-lu">{sections.interrogatoire || '—'}</p>
          {/if}
        </div>
      </details>

      <details class="partie" open={ouverte('examenPhysique', true)}>
        <summary><span class="num">3</span> Examen physique</summary>
        <div class="pile corps-partie">
          {#if ctx.constantes}
            <div class="constantes-rappel">
              <span class="petit">Constantes vitales du {dateHeure(ctx.constantes.priseLe)}</span>
              <div class="rangee" style="gap:0.4rem 1rem">
                {#each CONSTANTES as k (k.cle)}
                  {@const v = valeurConstante(k.cle, ctx.constantes)}
                  {#if v}
                    <span class="constante" class:hors-norme={v.anomalie}><span class="petit">{k.nom}</span> <strong class="mono">{v.texte}</strong> <span class="petit">{k.unite}</span></span>
                  {/if}
                {/each}
              </div>
            </div>
          {:else if modifiable}
            <p class="petit">Pas de constantes vitales prises. L'infirmier peut les saisir dans le dossier du patient.</p>
          {/if}
          {#if modifiable}
            <textarea id="c-examen" rows="4" aria-label="Examen physique" bind:value={sections.examenPhysique} oninput={modifie} placeholder="État général, conjonctives, auscultation, abdomen…"></textarea>
          {:else}
            <p class="texte-lu">{sections.examenPhysique || '—'}</p>
          {/if}
        </div>
      </details>

      <!-- ===== Diagnostic ===== -->
      <details class="partie" open>
        <summary><span class="num">4</span> Diagnostic (CIM-10)</summary>
        <div class="pile corps-partie">
          <ChoixDiagnostics diagnostics={c.diagnostics} {modifiable} onChanger={changerDiagnostics} onErreur={(e) => !gerer(e) && (erreurAction = e.message)} />
        </div>
      </details>

      <!-- ===== Examens ===== -->
      <details class="partie" open={c.examens.length > 0 || modifiable}>
        <summary><span class="num">5</span> Examens demandés {#if demandes.length + nonRendus.length}<span class="compte">{demandes.length + nonRendus.length}</span>{/if}</summary>
        <div class="pile corps-partie">
          {#if demandes.length}
            <ul class="demandes">
              {#each demandes as e (e.id)}
                <li>
                  <span class="puce {e.type === 'labo' ? 'info' : 'imagerie'}">{e.type === 'labo' ? 'Labo' : 'Imagerie'}</span>
                  <span>{e.libelle}</span>
                  {#if e.urgent}<span class="puce urgent">Urgent</span>{/if}
                  <span class="puce {etatsLabo[e.laboratoire.etat].classe}">{etatsLabo[e.laboratoire.etat].titre}</span>
                  {#if e.laboratoire.numero}<span class="mono petit">{e.laboratoire.numero}</span>{/if}
                  {#if modifiable && !e.laboratoire.analyseId}
                    <button type="button" class="discret petit-bouton" onclick={() => agir(() => api.consultations.annulerExamen(id, e.id), `${e.libelle} : demande annulée.`)}>Annuler</button>
                  {/if}
                  {#if e.laboratoire.etat === 'valide'}
                    <div class="rendu-labo">
                      <ResultatsExamen rendu={e.laboratoire} type={e.type} urlImage={(im) => `/api/laboratoire/analyses/${e.laboratoire.analyseId}/images/${im.id}`} />
                      <span class="petit">
                        Validé par {e.laboratoire.validePar}, {dateHeure(e.laboratoire.valideLe)}
                        {#if !distance}· <a href="#/imprimer/resultats/{id}/{e.type}" target="_blank" rel="noopener">Imprimer la fiche</a>{/if}
                      </span>
                    </div>
                  {/if}
                </li>
              {/each}
            </ul>
          {:else if !modifiable && !nonRendus.length}
            <p class="petit">Aucun examen demandé.</p>
          {/if}
          {#if nonRendus.length}
            <ul class="demandes">
              {#each nonRendus as e (e.id)}
                <li>
                  <span class="puce {e.type === 'labo' ? 'info' : 'imagerie'}">{e.type === 'labo' ? 'Labo' : 'Imagerie'}</span>
                  <span>{e.libelle}</span>
                  <span class="puce">Non rendu dans MedicoSoft</span>
                </li>
              {/each}
            </ul>
          {/if}
          {#if annules.length}<p class="petit">Annulés : {annules.map((e) => e.libelle).join(', ')}</p>{/if}

          {#if modifiable}
            <div class="rangee" style="justify-content:space-between">
              <div class="onglets" role="tablist" style="border:0">
                <button type="button" role="tab" aria-selected={typeExamen === 'labo'} class:actif={typeExamen === 'labo'} onclick={() => (typeExamen = 'labo')}>Laboratoire</button>
                <button type="button" role="tab" aria-selected={typeExamen === 'imagerie'} class:actif={typeExamen === 'imagerie'} onclick={() => (typeExamen = 'imagerie')}>Imagerie</button>
              </div>
              <label class="case"><input type="checkbox" bind:checked={urgent} /> Urgent</label>
            </div>
            <input type="search" aria-label="Filtrer les examens" placeholder="Filtrer : NFS, goutte, écho…" bind:value={filtreExamen} />
            {#each familles as [famille, liste] (famille)}
              <div class="famille">
                <span class="etiquette">{famille}</span>
                <div class="pastilles">
                  {#each liste as e (e.code)}
                    <button type="button" class="pastille" class:choisie={demandeDe(e)} aria-pressed={!!demandeDe(e)} onclick={() => basculerExamen(e)}>{e.libelle}</button>
                  {/each}
                </div>
              </div>
            {:else}
              <p class="petit">Aucun examen de la liste ne correspond.</p>
            {/each}
            <form class="rangee" onsubmit={ajouterExamenLibre}>
              <input style="flex:1; min-width:12rem" aria-label="Autre examen" placeholder="Autre examen, en texte libre" bind:value={examenLibre} />
              <button type="submit" class="secondaire petit-bouton" disabled={!examenLibre.trim()}>Demander</button>
            </form>
            <p class="petit">Chaque demande part tout de suite au laboratoire ou à l'imagerie. Les résultats validés s'affichent ici et dans le dossier du patient.</p>
          {/if}
        </div>
      </details>

      <!-- ===== Conduite ===== -->
      <details class="partie" open={ouverte('conduite', true)}>
        <summary><span class="num">6</span> Soins et conduite à tenir</summary>
        <div class="pile corps-partie">
          {#if modifiable}
            <label class="champ">Soins faits sur place <textarea id="c-soins" rows="2" bind:value={sections.soins} oninput={modifie} placeholder="Pansement, injection, perfusion…"></textarea></label>
            <label class="champ">Conduite à tenir <textarea id="c-conduite" rows="3" bind:value={sections.conduite} oninput={modifie} placeholder="Traitement ambulatoire, contrôle dans 7 jours…"></textarea></label>
          {:else}
            <div><span class="etiquette">Soins</span><p class="texte-lu">{sections.soins || '—'}</p></div>
            <div><span class="etiquette">Conduite à tenir</span><p class="texte-lu">{sections.conduite || '—'}</p></div>
          {/if}
        </div>
      </details>

      <details class="partie" open>
        <summary><span class="num">7</span> Ordonnance {#if d.ordonnance?.lignes.length}<span class="compte">{d.ordonnance.lignes.length}</span>{/if}</summary>
        <div class="pile corps-partie">
          <RedactionOrdonnance
            bind:this={redaction}
            consultationId={id}
            ordonnance={d.ordonnance}
            {modifiable}
            onChange={(o) => (d.ordonnance = o)}
            onErreur={(e) => !gerer(e) && (erreurAction = e.message)}
          />
          {#if modifiable}
            <label class="champ">
              Conseils et remarques (imprimés sous l'ordonnance)
              <textarea id="c-ordonnance" rows="2" bind:value={sections.ordonnanceSortie} oninput={modifie} placeholder="Boire beaucoup d'eau, revenir si la fièvre persiste…"></textarea>
            </label>
            {#if d.ordonnance}
              <div><a class="bouton secondaire petit-bouton" href="#/imprimer/ordonnance/{d.ordonnance.id}" target="_blank" rel="noopener">Imprimer l'ordonnance</a></div>
            {/if}
          {:else if sections.ordonnanceSortie}
            <div><span class="etiquette">Conseils et remarques</span><p class="texte-lu">{sections.ordonnanceSortie}</p></div>
          {/if}
        </div>
      </details>

      <!-- ===== Avis ===== -->
      <details class="partie" open={c.avis.length > 0}>
        <summary><span class="num">8</span> Avis d'un confrère {#if c.avis.length}<span class="compte">{c.avis.length}</span>{/if}</summary>
        <div class="pile corps-partie">
          {#each c.avis as a (a.id)}
            <div class="avis">
              <p class="petit">Demandé à <strong>{a.medecin}</strong> le {dateHeure(a.demandeLe)}</p>
              <blockquote class="question">{a.question}</blockquote>
              {#if a.reponduLe}
                <p class="reponse"><strong>Réponse :</strong> {a.reponse}</p>
              {:else}
                <p class="petit">En attente de réponse.</p>
              {/if}
            </div>
          {/each}
          {#if d.auteur}
            {#if refs.confreres.length}
              <form class="pile" style="gap:0.6rem" onsubmit={demanderAvis}>
                <label class="champ">
                  Demander l'avis de
                  <select id="avis-medecin" bind:value={avis.medecinId}>
                    <option value={null}>Choisir un médecin</option>
                    {#each refs.confreres as m (m.id)}<option value={m.id}>{m.nomComplet}</option>{/each}
                  </select>
                </label>
                <label class="champ">Votre question <textarea id="avis-question" rows="2" bind:value={avis.question}></textarea></label>
                <div><button type="submit" class="secondaire petit-bouton" disabled={!avis.medecinId || !avis.question.trim()}>Envoyer la demande</button></div>
              </form>
            {:else}
              <p class="petit">Vous êtes le seul médecin enregistré dans la clinique.</p>
            {/if}
          {/if}
        </div>
      </details>

      <!-- ===== Clôture ===== -->
      {#if modifiable}
        <div class="cloture carte">
          {#if confirmation}
            <p><strong>Clôturer la consultation ?</strong> Elle ne pourra plus être modifiée.</p>
            <div class="rangee">
              <button onclick={cloturer}>Oui, clôturer</button>
              <button class="discret" onclick={() => (confirmation = false)}>Pas encore</button>
            </div>
          {:else}
            <div class="pile" style="gap:0.3rem">
              {#if c.passageId}
                <label class="case"><input type="checkbox" bind:checked={sortir} /> Le patient sort de la file d'attente</label>
              {/if}
              {#if !c.diagnostics.length}<span class="petit">Posez au moins un diagnostic pour pouvoir clôturer.</span>{/if}
              <span class="petit" aria-live="polite">
                {#if etat === 'attente' || etat === 'envoi'}Enregistrement…
                {:else if etat === 'erreur'}<span class="texte-critique">Non enregistré.</span> <button class="discret petit-bouton" onclick={sauver}>Réessayer</button>
                {:else if enregistreLe}Enregistré à {heure(enregistreLe.toISOString())}
                {:else}Les textes s'enregistrent tout seuls.{/if}
              </span>
            </div>
            <button disabled={!c.diagnostics.length} onclick={() => (confirmation = true)}>Clôturer la consultation</button>
          {/if}
        </div>
      {:else if c.statut === 'cloturee' && message}
        <a class="bouton" style="justify-self:start" href="#/module/consultations">Retour à mes consultations</a>
      {/if}
    </div>
  </div>

{/if}
<style>
  .bandeau-appel { display: flex; align-items: center; gap: 0.9rem; flex-wrap: wrap; }
  .bandeau-appel .pile { flex: 1 1 18rem; }
  .bandeau-appel button { display: inline-flex; align-items: center; gap: 0.45rem; }
  .pastille-appel {
    display: inline-flex; align-items: center; justify-content: center; width: 44px; height: 44px; border-radius: 999px;
    background: color-mix(in srgb, var(--accent, #1f6fd6) 12%, transparent); color: var(--accent, #1f6fd6);
  }
</style>
