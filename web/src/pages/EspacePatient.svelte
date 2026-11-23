<script>
  import { onMount, onDestroy } from 'svelte';
  import { formaterCode, formaterNumero, tirets } from '../lib/tirets.js';
  import { api, date, dateHeure, heure, jourLong, majuscule, montant, age } from '../lib/api.js';
  import { libellesStatut, libellesMode, telephoneLisible } from '../lib/caisse.js';
  import Marque from '../lib/Marque.svelte';
  import Icone from '../lib/Icone.svelte';
  import ResultatsExamen from '../lib/ResultatsExamen.svelte';

  // Espace du patient : ses rendez-vous, ses résultats validés, ses
  // ordonnances et ses factures, en lecture seule, pensé pour le
  // téléphone. Marche sur le serveur de la clinique et en ligne.
  // codeClinique vient de l'adresse #/patient/<code> (fiche d'accès).
  let { codeClinique = '', config = null } = $props();

  let moi = $state(null);
  let d = $state(null);
  let chargement = $state(true);
  let message = $state('');

  // ---------- Connexion ----------
  let clinique = $state('');
  let numero = $state('');
  let code = $state('');
  let erreur = $state('');
  let envoi = $state(false);
  let cliniqueConnue = $derived(codeClinique || config?.clinique?.code || '');

  onMount(async () => {
    clinique = cliniqueConnue;
    try {
      moi = await api.espacePatient.moi();
      await charger();
    } catch {
      moi = null;
    } finally {
      chargement = false;
    }
  });

  async function charger() {
    try {
      d = await api.espacePatient.dossier();
    } catch (e) {
      perdu(e);
    }
  }

  function perdu(e) {
    if (e.statut === 401 || e.statut === 403) {
      moi = d = null;
      message = e.message;
      return true;
    }
    message = e.message;
    return false;
  }

  async function connecter(ev) {
    ev.preventDefault();
    erreur = message = '';
    envoi = true;
    try {
      moi = await api.espacePatient.connexion(clinique, numero, code);
      code = '';
      onglet = 'rendez-vous';
      await charger();
    } catch (e) {
      erreur = e.message;
      code = '';
    } finally {
      envoi = false;
    }
  }

  async function deconnecter() {
    try {
      await api.espacePatient.deconnexion();
    } catch {}
    moi = d = null;
    detail = {};
    arreterSuivis();
    message = 'Vous êtes déconnecté. Pensez à fermer cette page sur un téléphone prêté.';
  }

  // ---------- Contenu ----------
  let onglet = $state('rendez-vous');
  let monnaie = $derived(moi?.clinique.monnaie);
  let onglets = $derived(
    d
      ? [
          { id: 'rendez-vous', titre: 'Rendez-vous', icone: 'rendez-vous', n: d.prochains.length },
          { id: 'resultats', titre: 'Résultats', icone: 'laboratoire', n: d.resultats.length },
          { id: 'ordonnances', titre: 'Ordonnances', icone: 'pharmacie', n: d.ordonnances.length },
          { id: 'factures', titre: 'Factures', icone: 'caisse', n: d.factures.length },
        ]
      : [],
  );

  const statutsRdv = { prevu: 'Prévu', arrive: 'Venu', absent: 'Absent', annule: 'Annulé' };
  const statutsOrdonnance = {
    a_delivrer: 'À retirer à la pharmacie',
    delivree: 'Remise par la pharmacie',
    partielle: 'Remise en partie',
    non_delivree: 'Non remise',
    hors_pharmacie: 'À acheter hors de la clinique',
  };
  const signes = { haut: '↑', bas: '↓', anormal: '!' };
  const libellesAnormal = { haut: 'au-dessus de la normale', bas: 'en dessous de la normale', anormal: 'anormal' };
  const avec = (r) => [r.medecin, r.service].filter(Boolean).join(' · ');

  // ---------- Téléconsultation ----------
  // Le jour du rendez-vous, le patient rejoint l'appel vidéo d'ici.
  const aujourdhui = () => {
    const j = new Date();
    return `${j.getFullYear()}-${String(j.getMonth() + 1).padStart(2, '0')}-${String(j.getDate()).padStart(2, '0')}`;
  };
  let rejoindreEnCours = $state(0);
  let erreurAppel = $state({});
  async function rejoindre(r) {
    erreurAppel = {};
    rejoindreEnCours = r.id;
    try {
      const rep = await api.espacePatient.appel(r.id);
      location.href = rep.adresse;
    } catch (e) {
      if (!perdu(e)) {
        message = '';
        erreurAppel = { [r.id]: e.message };
      }
    } finally {
      rejoindreEnCours = 0;
    }
  }

  // Détail d'une facture, chargé quand on l'ouvre.
  let detail = $state({});
  async function ouvrirFacture(ev, id) {
    if (!ev.currentTarget.open || detail[id]) return;
    await lireFacture(id);
  }

  async function lireFacture(id) {
    try {
      const rep = await api.espacePatient.facture(id);
      detail[id] = rep.facture;
      if (rep.enCours && !suivis[id]) {
        suivis[id] = rep.enCours;
        suivre(id);
      }
    } catch (e) {
      perdu(e);
    }
  }

  // ---------- Paiement par Mobile Money (V2, étape 3) ----------
  // Le patient paie une facture avec son téléphone. Sur le serveur en
  // ligne, la demande passe d'abord par le serveur de la clinique.
  let paiement = $derived(moi?.paiement ?? { possible: false, monnaies: [] });
  let formulaires = $state({}); // facture → { telephone, montant, monnaie }
  let suivis = $state({}); // facture → demande suivie
  let envoisPaiement = $state({});
  let erreursPaiement = $state({});
  const minuteurs = {};

  const libellesSuivi = {
    nouvelle: 'Envoi à la clinique…',
    en_attente: 'Validez sur votre téléphone',
    paye: 'Paiement reçu',
    echoue: 'Paiement non abouti',
    a_verifier: 'En vérification',
    refusee: 'Demande refusée',
  };

  function arreterSuivis() {
    for (const id in minuteurs) clearTimeout(minuteurs[id]);
    suivis = {};
    formulaires = {};
  }
  onDestroy(() => {
    for (const id in minuteurs) clearTimeout(minuteurs[id]);
  });

  // Montant proposé : le reste, converti au taux du jour dans l'autre
  // monnaie (arrondi au-dessus : on paie en unités entières).
  function montantPropose(x, m) {
    if (m === monnaie || !paiement.taux) return x.reste;
    return Math.ceil(x.reste / paiement.taux);
  }

  function ouvrirPaiement(x) {
    erreursPaiement[x.id] = '';
    const m = paiement.monnaies[0];
    formulaires[x.id] = { telephone: '', monnaie: m, montant: montantPropose(x, m) };
  }

  function changerMonnaie(x) {
    const f = formulaires[x.id];
    f.montant = montantPropose(x, f.monnaie);
  }

  async function payer(ev, x) {
    ev.preventDefault();
    const f = formulaires[x.id];
    erreursPaiement[x.id] = '';
    envoisPaiement[x.id] = true;
    try {
      suivis[x.id] = await api.espacePatient.payer(x.id, { telephone: f.telephone, montant: Number(f.montant), monnaie: f.monnaie });
      delete formulaires[x.id];
      suivre(x.id);
    } catch (e) {
      if (!perdu(e)) erreursPaiement[x.id] = e.message;
    } finally {
      envoisPaiement[x.id] = false;
    }
  }

  // Redemande l'état toutes les 3 secondes tant que la demande attend.
  function suivre(id) {
    clearTimeout(minuteurs[id]);
    const s = suivis[id];
    if (!s) return;
    if (s.statut === 'paye') {
      // Le reçu est fait à la clinique ; en ligne, il arrive avec la
      // copie suivante des données.
      lireFacture(id);
      charger();
      if (moi?.enLigne) minuteurs[id] = setTimeout(() => (lireFacture(id), charger()), 35000);
      return;
    }
    if (s.statut !== 'nouvelle' && s.statut !== 'en_attente') return;
    minuteurs[id] = setTimeout(async () => {
      try {
        suivis[id] = await api.espacePatient.suivrePaiement(s.reference);
      } catch (e) {
        if (perdu(e)) return;
      }
      suivre(id);
    }, 3000);
  }

  function fermerSuivi(id) {
    clearTimeout(minuteurs[id]);
    delete suivis[id];
  }
</script>

<svelte:head><title>Espace patient · kassMedical+</title></svelte:head>

{#if chargement}
  <p class="centre">Chargement…</p>
{:else if !moi}
  <div class="page-seule">
    <form class="carte boite connexion-patient" onsubmit={connecter}>
      <Marque href="#/patient{codeClinique ? `/${codeClinique}` : ''}" />
      {#if cliniqueConnue}
        <img class="logo-clinique" src="/api/logo/{cliniqueConnue}" alt="" onerror={(e) => (e.currentTarget.hidden = true)} />
      {/if}
      <div class="pile" style="gap:0.25rem;text-align:center">
        <h1>Espace patient</h1>
        <p class="petit" style="margin:0">Vos rendez-vous, résultats, ordonnances et factures.</p>
      </div>

      {#if message}<p class="info">{message}</p>{/if}
      {#if erreur}<p class="alerte" role="alert">{erreur}</p>{/if}

      {#if !cliniqueConnue}
        <label class="champ">
          Code de la clinique
          <input id="clinique" bind:value={clinique} autocomplete="organization" autocapitalize="none" spellcheck="false" required />
          <span class="aide">Écrit sur la fiche remise par la clinique.</span>
        </label>
      {/if}
      <label class="champ">
        Numéro de dossier
        <input id="numero" bind:value={numero} use:tirets={formaterNumero} placeholder="KM-2026-00412" maxlength="16" autocomplete="username" autocapitalize="characters" autocorrect="off" spellcheck="false" required />
      </label>
      <label class="champ">
        Code d'accès
        <input id="code" bind:value={code} use:tirets={formaterCode} placeholder="K7M2-QX9P" maxlength="9" autocomplete="current-password" autocapitalize="characters" autocorrect="off" spellcheck="false" required class="mono" />
        <span class="aide">Tapez les lettres et les chiffres : les tirets se placent tout seuls.</span>
        <span class="aide">Code perdu ? Demandez-en un nouveau à l'accueil de la clinique.</span>
      </label>
      <button type="submit" disabled={envoi}>{envoi ? 'Ouverture…' : 'Ouvrir mon espace'}</button>
      {#if config && !config.enLigne}
        <p class="lien-bas"><a href="#/">Vous travaillez à la clinique ? Connexion du personnel</a></p>
      {/if}
    </form>
  </div>
{:else}
  <div class="espace-patient">
    <header class="barre-patient">
      <div class="qui">
        {#if moi.clinique.logo}
          <img class="logo-mini" src="/api/logo/{moi.clinique.code}" alt="" />
        {/if}
        <strong>{moi.clinique.nom}</strong>
      </div>
      <button class="discret petit-bouton" onclick={deconnecter}>Se déconnecter</button>
    </header>

    <main class="contenu-patient">
      <section class="accueil-patient">
        <p class="petit" style="margin:0">Bonjour,</p>
        <h1>{moi.patient.nomComplet}</h1>
        <p class="infos-patient">
          <span class="mono">{moi.patient.numero}</span>
          {#if moi.patient.age >= 0}<span>{age(moi.patient.age)}</span>{/if}
        </p>
        {#if moi.enLigne && moi.misAJourLe}
          <p class="mise-a-jour">Informations reçues de la clinique le {dateHeure(moi.misAJourLe)}.</p>
        {/if}
      </section>

      {#if message}<p class="alerte" role="alert">{message}</p>{/if}

      {#if d && onglet === 'rendez-vous'}
        <div class="resume-patient">
          <div class="carte resume">
            <span class="etiquette">Prochain rendez-vous</span>
            {#if d.prochains.length}
              {@const r = d.prochains[0]}
              <strong>{majuscule(jourLong(r.debut.slice(0, 10)))} à {heure(r.debut)}</strong>
              {#if avec(r)}<span class="petit">{avec(r)}</span>{/if}
            {:else}
              <span>Aucun pour l'instant</span>
            {/if}
          </div>
          <div class="carte resume" class:a-payer={d.resteAPayer > 0}>
            <span class="etiquette">Reste à payer</span>
            <strong class="mono">{montant(d.resteAPayer, monnaie)}</strong>
            {#if d.resteAPayer > 0}<span class="petit">À régler à la caisse de la clinique.</span>{/if}
          </div>
        </div>
      {/if}

      {#if d}
        <nav class="onglets-patient" aria-label="Mon dossier">
          {#each onglets as o (o.id)}
            <button class:actif={onglet === o.id} aria-current={onglet === o.id ? 'page' : undefined} onclick={() => (onglet = o.id)}>
              <Icone nom={o.icone} taille={22} />
              <span>{o.titre}</span>
              {#if o.n}<span class="compte">{o.n}</span>{/if}
            </button>
          {/each}
        </nav>

        <!-- ===== Rendez-vous ===== -->
        {#if onglet === 'rendez-vous'}
          <section class="pile">
            <h2>Mes prochains rendez-vous</h2>
            {#each d.prochains as r (r.debut + r.medecin)}
              <article class="carte rdv-patient">
                <div class="quand">
                  <span class="jour">{majuscule(jourLong(r.debut.slice(0, 10)))}</span>
                  <span class="heure mono">{heure(r.debut)}</span>
                </div>
                <div class="pile" style="gap:0.15rem">
                  {#if avec(r)}<strong>{avec(r)}</strong>{/if}
                  {#if r.teleconsultation}
                    <span class="puce info"><Icone nom="video" taille={14} />Téléconsultation, depuis chez vous</span>
                  {:else if r.salle}<span class="petit">{r.salle}</span>{/if}
                  {#if r.motif}<span class="petit">Motif : {r.motif}</span>{/if}
                </div>
                {#if r.teleconsultation}
                  <div class="appel-patient">
                    {#if r.aPayer}
                      <p class="petit">
                        Payez d'abord la téléconsultation ({montant(r.aPayer.reste, monnaie)}) dans l'onglet
                        <button class="lien-bouton" onclick={() => (onglet = 'factures')}>Factures</button>, ou à la caisse.
                        L'appel s'ouvrira ensuite.
                      </p>
                    {:else if r.debut.slice(0, 10) <= aujourdhui()}
                      <button class="rejoindre" onclick={() => rejoindre(r)} disabled={rejoindreEnCours === r.id}>
                        <Icone nom="video" taille={20} />{rejoindreEnCours === r.id ? 'Ouverture…' : "Rejoindre l'appel"}
                      </button>
                      <p class="petit">Autorisez la caméra et le micro quand le téléphone le demande.</p>
                    {:else}
                      <p class="petit">Le jour du rendez-vous, revenez ici : un bouton « Rejoindre l'appel » apparaîtra.</p>
                    {/if}
                    {#if erreurAppel[r.id]}<p class="alerte" role="alert">{erreurAppel[r.id]}</p>{/if}
                  </div>
                {/if}
              </article>
            {:else}
              <p class="carte vide">Aucun rendez-vous prévu. Pour en prendre un, appelez la clinique{moi.clinique.telephone ? ` au ${moi.clinique.telephone}` : ''}.</p>
            {/each}
            {#if d.teleconsultations?.length}
              <h3>Mes téléconsultations</h3>
              {#each d.teleconsultations as t (t.le)}
                <article class="carte compte-rendu-tele">
                  <div class="rangee" style="justify-content:space-between">
                    <strong>{majuscule(jourLong(t.le.slice(0, 10)))}</strong>
                    <span class="petit">{t.medecin}</span>
                  </div>
                  {#if t.diagnostics.length}
                    <p><span class="etiquette">Ce que le médecin a trouvé</span><br />{t.diagnostics.join(', ')}</p>
                  {/if}
                  {#if t.conseils}
                    <p><span class="etiquette">Conseils du médecin</span><br /><span class="texte-libre">{t.conseils}</span></p>
                  {/if}
                  {#if t.examens.length}
                    <p><span class="etiquette">Examens à faire à la clinique</span><br />{t.examens.join(', ')}</p>
                  {/if}
                  <p class="petit">Votre ordonnance, s'il y en a une, est dans l'onglet Ordonnances.</p>
                </article>
              {/each}
            {/if}
            {#if d.passes.length}
              <h3>Derniers rendez-vous</h3>
              <ul class="liste-simple">
                {#each d.passes as r (r.debut + r.medecin)}
                  <li>
                    <span>{date(r.debut.slice(0, 10))} à {heure(r.debut)}{avec(r) ? ` · ${avec(r)}` : ''}</span>
                    <span class="puce rdv-{r.statut}">{statutsRdv[r.statut]}</span>
                  </li>
                {/each}
              </ul>
            {/if}
          </section>
        {/if}

        <!-- ===== Résultats ===== -->
        {#if onglet === 'resultats'}
          <section class="pile">
            <h2>Mes résultats d'examens</h2>
            <p class="petit" style="margin:0">Seuls les résultats validés par la clinique apparaissent ici. Votre médecin vous les explique.</p>
            {#each d.resultats as x, i (x.analyseId)}
              <details class="carte resultat-patient" open={i === 0}>
                <summary>
                  <span class="pile" style="gap:0.1rem">
                    <strong>{x.libelle}</strong>
                    <span class="petit">{x.type === 'imagerie' ? 'Imagerie' : 'Laboratoire'} · {date(x.valideLe)}{x.medecin ? ` · demandé par ${x.medecin}` : ''}</span>
                  </span>
                  {#if x.resultats.some((v) => v.anormal)}<span class="puce gravite-moderee">Hors norme</span>{/if}
                </summary>
                <div class="pile" style="gap:0.75rem;padding-top:0.75rem">
                  {#if x.resultats.length}
                    <ul class="valeurs-patient">
                      {#each x.resultats as v (v.parametre)}
                        <li class:hors-norme={v.anormal}>
                          <span class="parametre">{v.parametre}</span>
                          <span class="valeur mono">
                            {v.valeur}{v.unite ? ` ${v.unite}` : ''}
                            {#if v.anormal}<span class="signe">{signes[v.anormal]}<span class="visuellement-cache"> ({libellesAnormal[v.anormal]})</span></span>{/if}
                          </span>
                          {#if v.normale}<span class="normale">Normal : {v.normale}</span>{/if}
                        </li>
                      {/each}
                    </ul>
                  {/if}
                  <ResultatsExamen rendu={{ ...x, resultats: [] }} type={x.type} urlImage={(im) => `/api/patient/images/${x.analyseId}/${im.id}`} />
                </div>
              </details>
            {:else}
              <p class="carte vide">Pas encore de résultat. Ils apparaissent ici dès que le laboratoire les valide.</p>
            {/each}
          </section>
        {/if}

        <!-- ===== Ordonnances ===== -->
        {#if onglet === 'ordonnances'}
          <section class="pile">
            <h2>Mes ordonnances</h2>
            {#each d.ordonnances as o, i (i)}
              <article class="carte pile ordonnance-patient">
                <div class="entete">
                  <span class="pile" style="gap:0.1rem">
                    <strong>Le {date(o.le)}</strong>
                    <span class="petit">{o.medecin}</span>
                  </span>
                  {#if statutsOrdonnance[o.statut]}<span class="puce ord-{o.statut}">{statutsOrdonnance[o.statut]}</span>{/if}
                </div>
                <ol class="medicaments-patient">
                  {#each o.medicaments as m, j (j)}
                    <li>
                      <strong>{m.libelle}</strong>
                      <span>{[m.posologie, m.voie, m.duree && `pendant ${m.duree}`].filter(Boolean).join(' · ')}</span>
                    </li>
                  {/each}
                </ol>
                {#if o.remarques}<p class="texte-lu" style="white-space:pre-wrap;margin:0">{o.remarques}</p>{/if}
              </article>
            {:else}
              <p class="carte vide">Pas encore d'ordonnance.</p>
            {/each}
          </section>
        {/if}

        <!-- ===== Factures ===== -->
        {#if onglet === 'factures'}
          <section class="pile">
            <h2>Mes factures</h2>
            {#each d.factures as f (f.id)}
              <details class="carte facture-patient" ontoggle={(ev) => ouvrirFacture(ev, f.id)}>
                <summary>
                  <span class="pile" style="gap:0.1rem">
                    <strong class="mono">{f.numero}</strong>
                    <span class="petit">{date(f.creeLe)}{f.organisme ? ` · ${f.organisme}` : ''}</span>
                  </span>
                  <span class="pile" style="gap:0.2rem;justify-items:end">
                    <strong class="mono">{montant(f.partPatient, monnaie)}</strong>
                    <span class="puce st-{f.statut}">{libellesStatut[f.statut]}</span>
                    {#if f.reste > 0}<span class="petit">Reste {montant(f.reste, monnaie)}</span>{/if}
                  </span>
                </summary>
                {#if detail[f.id]}
                  {@const x = detail[f.id]}
                  <div class="pile" style="gap:0.6rem;padding-top:0.75rem">
                    <ul class="lignes-patient">
                      {#each x.lignes as l, j (j)}
                        <li><span>{l.libelle}{l.quantite > 1 ? ` × ${l.quantite}` : ''}</span><span class="mono">{montant(l.montant, monnaie)}</span></li>
                      {/each}
                    </ul>
                    <dl class="totaux-patient">
                      {#if x.remise}<div><dt>Remise</dt><dd class="mono">− {montant(x.remise, monnaie)}</dd></div>{/if}
                      {#if x.partOrganisme}<div><dt>Payé par {x.organisme}</dt><dd class="mono">{montant(x.partOrganisme, monnaie)}</dd></div>{/if}
                      <div><dt>Votre part</dt><dd class="mono">{montant(x.partPatient, monnaie)}</dd></div>
                      {#if x.statut !== 'pro_forma'}
                        <div><dt>Déjà payé</dt><dd class="mono">{montant(x.paye, monnaie)}</dd></div>
                        {#if x.reste > 0}<div class="reste"><dt>Reste à payer</dt><dd class="mono">{montant(x.reste, monnaie)}</dd></div>{/if}
                      {/if}
                    </dl>
                    {#if x.statut === 'pro_forma'}<p class="petit" style="margin:0">Pro forma : c'est un devis, pas une facture à payer.</p>{/if}
                    {#if x.echeance && x.reste > 0}<p class="petit" style="margin:0">Reste prévu pour le {date(x.echeance)}.</p>{/if}
                    {#if paiement.possible && x.reste > 0 && x.statut !== 'pro_forma'}
                      {@const s = suivis[x.id]}
                      {@const fo = formulaires[x.id]}
                      {#if s}
                        <div class="suivi-paiement pile" role="status">
                          <span class="puce mob-{s.statut}">{libellesSuivi[s.statut] ?? s.statut}</span>
                          <p style="margin:0">
                            {montant(s.montant, s.monnaie)} depuis le {telephoneLisible(s.telephone)}{s.operateur ? ` (${s.operateur})` : ''}
                          </p>
                          {#if s.statut === 'nouvelle'}
                            <p class="petit" style="margin:0">La demande part vers la clinique. Gardez votre téléphone près de vous.</p>
                          {:else if s.statut === 'en_attente'}
                            <p class="petit" style="margin:0">Un message de paiement arrive sur votre téléphone : validez-le avec votre code secret Mobile Money. Cette page se met à jour toute seule.</p>
                          {:else if s.statut === 'paye'}
                            <p class="petit" style="margin:0">Merci ! Le paiement est arrivé à la clinique. Le reçu s'affiche ici dans quelques instants.</p>
                          {:else if s.statut === 'a_verifier'}
                            <p class="petit" style="margin:0">Pas encore de réponse de l'opérateur. Si l'argent a quitté votre compte, ne payez pas une deuxième fois : la clinique vérifie.</p>
                          {:else}
                            <p class="petit" style="margin:0">{s.motif || "Le paiement n'a pas abouti. Aucun argent n'a été pris."}</p>
                          {/if}
                          {#if s.statut === 'echoue' || s.statut === 'refusee'}
                            <div><button type="button" class="secondaire petit-bouton" onclick={() => fermerSuivi(x.id)}>Réessayer</button></div>
                          {/if}
                        </div>
                      {:else if fo}
                        <form class="pile payer-patient" onsubmit={(ev) => payer(ev, x)}>
                          {#if erreursPaiement[x.id]}<p class="alerte" role="alert" style="margin:0">{erreursPaiement[x.id]}</p>{/if}
                          <label class="champ">
                            Numéro Mobile Money
                            <input type="tel" bind:value={fo.telephone} placeholder="0812345678" inputmode="tel" autocomplete="tel" required />
                          </label>
                          <div class="rangee" style="gap:0.6rem;align-items:end">
                            <label class="champ" style="flex:1;min-width:0">
                              Montant
                              <input type="number" min="1" step="1" bind:value={fo.montant} required />
                            </label>
                            {#if paiement.monnaies.length > 1}
                              <label class="champ">
                                Monnaie
                                <select bind:value={fo.monnaie} onchange={() => changerMonnaie(x)}>
                                  {#each paiement.monnaies as m (m)}<option value={m}>{m}</option>{/each}
                                </select>
                              </label>
                            {/if}
                          </div>
                          {#if fo.monnaie !== monnaie && paiement.taux}
                            <p class="petit" style="margin:0">Taux du jour : 1 {fo.monnaie} = {montant(paiement.taux, monnaie)}.</p>
                          {/if}
                          <div class="rangee" style="gap:0.6rem;flex-wrap:wrap">
                            <button type="submit" disabled={envoisPaiement[x.id]}>{envoisPaiement[x.id] ? 'Envoi…' : 'Envoyer la demande'}</button>
                            <button type="button" class="secondaire" onclick={() => delete formulaires[x.id]}>Annuler</button>
                          </div>
                        </form>
                      {:else}
                        <div><button type="button" onclick={() => ouvrirPaiement(x)}>Payer par Mobile Money</button></div>
                      {/if}
                    {/if}
                    {#if x.paiements.length}
                      <span class="etiquette">Mes reçus</span>
                      <ul class="lignes-patient">
                        {#each x.paiements as p (p.id)}
                          <li>
                            <span><span class="mono">{p.numero}</span> · {date(p.le)} · {libellesMode[p.mode] ?? p.mode}</span>
                            <span class="mono">{montant(p.montant, monnaie)}</span>
                          </li>
                        {/each}
                      </ul>
                    {/if}
                  </div>
                {:else}
                  <p class="petit" style="padding-top:0.75rem;margin:0">Chargement…</p>
                {/if}
              </details>
            {:else}
              <p class="carte vide">Pas encore de facture.</p>
            {/each}
          </section>
        {/if}
      {/if}

      <p class="pied-patient petit">
        Une question sur vos soins ? Appelez {moi.clinique.nom}{moi.clinique.telephone ? ` au ${moi.clinique.telephone}` : ''}.
      </p>
    </main>
  </div>
{/if}
