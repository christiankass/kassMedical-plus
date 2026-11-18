<script>
  import { onMount } from 'svelte';
  import { api, dateHeure, lireImage, montant, monnaieCourte } from '../lib/api.js';
  import ListeParametres from '../lib/ListeParametres.svelte';
  import Personnel from './Personnel.svelte';
  import ImportDonnees from './ImportDonnees.svelte';
  import PaiementMobile from './PaiementMobile.svelte';

  let { moi, onSessionPerdue } = $props();

  const onglets = [
    { id: 'clinique', titre: 'Clinique' },
    { id: 'services', titre: 'Services et salles' },
    { id: 'lits', titre: 'Lits' },
    { id: 'tarifs', titre: 'Consultations et tarifs' },
    { id: 'conventions', titre: 'Organismes conventionnés' },
    { id: 'personnel', titre: 'Personnel' },
    // Depuis internet, on ne fait que lire : pas d'import.
    // Le jeton de paiement reste sur le serveur de la clinique.
    ...(moi.distance
      ? []
      : [
          { id: 'paiement', titre: 'Paiement mobile' },
          { id: 'import', titre: 'Import Excel' },
        ]),
  ];
  let onglet = $state('clinique');
  let donnees = $state(null);
  let erreur = $state('');

  // Coordonnées
  let coord = $state({ nom: '', adresse: '', telephone: '' });
  let messageCoord = $state('');
  let erreurCoord = $state('');
  let versionLogo = $state(Date.now());

  // Remise maximale du caissier
  let remiseMax = $state(10);
  let messageRemise = $state('');
  let erreurRemise = $state('');

  async function enregistrerRemise(ev) {
    ev.preventDefault();
    messageRemise = erreurRemise = '';
    try {
      await api.remiseMax(Number(remiseMax));
      messageRemise = 'Remise maximale enregistrée.';
    } catch (e) {
      if (!gerer(e)) erreurRemise = e.message;
    }
  }

  // Marque du site, placée devant les nouveaux numéros (TS1-2026-00001).
  let marque = $state('');
  let messageMarque = $state('');
  let erreurMarque = $state('');
  const annee = new Date().getFullYear();
  let apercuMarque = $derived(marque.trim().toUpperCase() || 'KM');

  async function enregistrerMarque(ev) {
    ev.preventDefault();
    messageMarque = erreurMarque = '';
    try {
      await api.marqueSite(marque);
      await charger();
      messageMarque = marque ? 'Marque du site enregistrée.' : 'Marque du site retirée.';
    } catch (e) {
      if (!gerer(e)) erreurMarque = e.message;
    }
  }

  // Copie des données sur le serveur en ligne (lecture seule pour le directeur).
  let copie = $state(null);
  let accesDistance = $state(false);
  let medecinsDistance = $state(false);
  let erreurDistance = $state('');

  async function changerAccesDistance() {
    erreurDistance = '';
    try {
      await api.accesDistance(accesDistance);
    } catch (e) {
      accesDistance = !accesDistance;
      if (!gerer(e)) erreurDistance = e.message;
    }
  }

  async function changerMedecinsDistance() {
    erreurDistance = '';
    try {
      await api.medecinsDistance(medecinsDistance);
    } catch (e) {
      medecinsDistance = !medecinsDistance;
      if (!gerer(e)) erreurDistance = e.message;
    }
  }

  // Le cadre se met à jour tout seul, sans recharger la page.
  const lireCopie = () => api.synchro().then((e) => (copie = e)).catch(() => {});

  onMount(() => {
    charger();
    if (moi.distance) return;
    lireCopie();
    const minuteur = setInterval(lireCopie, 10_000);
    return () => clearInterval(minuteur);
  });

  async function charger() {
    try {
      donnees = await api.parametres();
      const c = donnees.parametres.clinique;
      coord = { nom: c.nom, adresse: c.adresse, telephone: c.telephone };
      remiseMax = c.remiseMax;
      accesDistance = c.accesDistance;
      medecinsDistance = c.medecinsDistance;
      marque = c.marqueSite;
    } catch (e) {
      if (!gerer(e)) erreur = e.message;
    }
  }

  // gerer renvoie vrai si l'erreur a été traitée (session perdue).
  function gerer(e) {
    if (e.statut === 401) {
      onSessionPerdue(e.message);
      return true;
    }
    return false;
  }

  async function enregistrerCoord(ev) {
    ev.preventDefault();
    messageCoord = erreurCoord = '';
    try {
      await api.coordonnees(coord);
      messageCoord = 'Coordonnées enregistrées.';
      await charger();
    } catch (e) {
      if (!gerer(e)) erreurCoord = e.message;
    }
  }

  async function changerLogo(ev) {
    messageCoord = erreurCoord = '';
    const fichier = ev.currentTarget.files[0];
    if (!fichier) return;
    try {
      await api.logo(await lireImage(fichier));
      versionLogo = Date.now();
      messageCoord = 'Logo enregistré.';
      await charger();
    } catch (e) {
      if (!gerer(e)) erreurCoord = e.message;
    }
    ev.currentTarget.value = '';
  }

  async function retirerLogo() {
    messageCoord = erreurCoord = '';
    try {
      await api.logo('');
      messageCoord = 'Logo retiré.';
      await charger();
    } catch (e) {
      if (!gerer(e)) erreurCoord = e.message;
    }
  }

  let p = $derived(donnees?.parametres);
  let monnaie = $derived(p?.clinique.monnaie);
  let nomService = $derived((id) => p?.services.find((s) => s.id === id)?.nom ?? '—');
  let choixServices = $derived([
    { valeur: null, libelle: 'Aucun service en particulier' },
    ...(p?.services ?? []).filter((s) => s.actif).map((s) => ({ valeur: s.id, libelle: s.nom })),
  ]);
  // Un lit appartient toujours à un service.
  let servicesActifs = $derived((p?.services ?? []).filter((s) => s.actif).map((s) => ({ valeur: s.id, libelle: s.nom })));
  const libellesTypes = { entreprise: 'Entreprise', mutuelle: 'Mutuelle', autre: 'Autre' };
</script>

{#if erreur}
  <p class="alerte">{erreur}</p>
{:else if p}
  <div class="onglets" role="tablist">
    {#each onglets as o (o.id)}
      <button role="tab" aria-selected={onglet === o.id} class:actif={onglet === o.id} onclick={() => (onglet = o.id)}>
        {o.titre}
      </button>
    {/each}
  </div>

  {#if onglet === 'clinique'}
    <div class="grille-champs" style="align-items:start">
      <form class="carte pile" onsubmit={enregistrerCoord}>
        <h2>Coordonnées</h2>
        <p class="petit">Elles apparaîtront sur les reçus et les ordonnances.</p>
        {#if messageCoord}<p class="succes" role="status">{messageCoord}</p>{/if}
        {#if erreurCoord}<p class="alerte" role="alert">{erreurCoord}</p>{/if}
        <label class="champ">Nom de la clinique <input id="p-nom" bind:value={coord.nom} required /></label>
        <label class="champ">Adresse <input id="p-adresse" bind:value={coord.adresse} placeholder="Avenue, numéro, commune, ville" /></label>
        <label class="champ">Téléphone <input id="p-tel" bind:value={coord.telephone} placeholder="+243 …" /></label>
        <div><button type="submit">Enregistrer</button></div>
      </form>
      <div class="carte pile">
        <h2>Logo et pays</h2>
        {#if p.clinique.logo}
          <img class="logo-clinique" style="justify-self:start" src="/api/logo/{p.clinique.code}?v={versionLogo}" alt="Logo de la clinique" />
        {:else}
          <p class="petit">Aucun logo pour l'instant.</p>
        {/if}
        <label class="champ">
          {p.clinique.logo ? 'Changer le logo' : 'Ajouter un logo'}
          <input id="p-logo" type="file" accept="image/png,image/jpeg,image/webp" onchange={changerLogo} />
          <span class="aide">PNG, JPEG ou WebP, 300 Ko au maximum.</span>
        </label>
        {#if p.clinique.logo}<div><button class="danger petit-bouton" onclick={retirerLogo}>Retirer le logo</button></div>{/if}
        <dl class="pile" style="gap:0.4rem;margin:0">
          <div><dt class="etiquette">Code de la clinique</dt><dd class="mono" style="margin:0">{p.clinique.code}</dd></div>
          <div><dt class="etiquette">Pays</dt><dd style="margin:0">{p.clinique.nomPays}</dd></div>
          <div>
            <dt class="etiquette">Monnaie</dt>
            <dd style="margin:0">
              {monnaieCourte(monnaie)} ({monnaie}){p.clinique.monnaieSecondaire ? `, et ${monnaieCourte(p.clinique.monnaieSecondaire)} à la caisse` : ''}
            </dd>
          </div>
        </dl>
        <p class="petit">Le pays et la monnaie sont fixés par kassMedical+ à l'ouverture de la clinique.</p>
      </div>
      <form class="carte pile" onsubmit={enregistrerMarque}>
        <h2>Numéros des dossiers</h2>
        <p class="petit">
          Si votre clinique a plusieurs sites, donnez à chacun sa marque (TS1, TS2…). Elle est placée devant les numéros
          des nouveaux dossiers, examens et séjours, pour qu'ils ne se mélangent jamais d'un site à l'autre. Les numéros
          déjà donnés ne changent pas.
        </p>
        {#if messageMarque}<p class="succes" role="status">{messageMarque}</p>{/if}
        {#if erreurMarque}<p class="alerte" role="alert">{erreurMarque}</p>{/if}
        <label class="champ">
          Marque du site
          <input id="p-marque" bind:value={marque} maxlength="5" placeholder="TS1" autocapitalize="characters" spellcheck="false" class="mono" />
          <span class="aide">2 à 5 lettres ou chiffres, en commençant par une lettre. Laissez vide si la clinique n'a qu'un site.</span>
        </label>
        <dl class="pile" style="gap:0.4rem;margin:0">
          <div><dt class="etiquette">Exemple de dossier</dt><dd class="mono" style="margin:0">{apercuMarque}-{annee}-00001</dd></div>
          <div>
            <dt class="etiquette">Exemples d'examen et de séjour</dt>
            <dd class="mono" style="margin:0">{apercuMarque === 'KM' ? '' : apercuMarque + '-'}L{String(annee).slice(2)}-0001, {apercuMarque === 'KM' ? '' : apercuMarque + '-'}H{String(annee).slice(2)}-0001</dd>
          </div>
        </dl>
        {#if !moi.distance}<div><button type="submit">Enregistrer</button></div>{/if}
      </form>
      {#if copie && !moi.distance}
        <div class="carte pile">
          <h2>Copie en ligne</h2>
          {#if !copie.liee}
            <p class="petit">
              Les données restent sur le serveur de la clinique. La copie de sécurité en ligne sera activée par kassMedical+.
            </p>
          {:else}
            <p class="petit">
              Une copie des données part vers le serveur en ligne de kassMedical+ dès qu'internet est là. Vos données
              restent ici : la clinique continue de fonctionner sans internet.
            </p>
            <dl class="pile" style="gap:0.4rem;margin:0">
              <div><dt class="etiquette">Dernière copie complète</dt><dd style="margin:0">{copie.derniereSynchro ? dateHeure(copie.derniereSynchro) : 'Pas encore'}</dd></div>
              <div><dt class="etiquette">En attente d'envoi</dt><dd style="margin:0">{copie.enAttente} {copie.enAttente > 1 ? 'modifications' : 'modification'}</dd></div>
            </dl>
            {#if copie.derniereErreur}
              <p class="info" style="margin:0">Dernier essai : {copie.derniereErreur} Les modifications partiront au retour de la connexion.</p>
            {:else if copie.enAttente === 0}
              <p class="succes" style="margin:0">Tout est copié.</p>
            {/if}
            <label class="case case-texte">
              <input id="p-acces-distance" type="checkbox" bind:checked={accesDistance} onchange={changerAccesDistance} />
              <span>Le directeur peut consulter cette copie depuis internet, sur app.kassmedical.com, en lecture seule
                (avec le code de son téléphone).</span>
            </label>
            <label class="case case-texte">
              <input id="p-medecins-distance" type="checkbox" bind:checked={medecinsDistance} onchange={changerMedecinsDistance} />
              <span>Les médecins peuvent faire leurs téléconsultations depuis chez eux, sur app.kassmedical.com (avec le code
                de leur téléphone). Ils n'y voient que leurs téléconsultations, et ce qu'ils écrivent est enregistré ici, à la
                clinique : ce serveur doit rester allumé et relié à internet.</span>
            </label>
            {#if erreurDistance}<p class="alerte" role="alert">{erreurDistance}</p>{/if}
            {#if copie.groupe}
              <h3 style="margin:0.4rem 0 0">Autres sites du groupe {copie.groupe}</h3>
              {#if copie.sites.length === 0}
                <p class="petit" style="margin:0">Les dossiers des autres sites arriveront dès qu'ils auront envoyé leur copie.</p>
              {:else}
                <p class="petit" style="margin:0">
                  Les dossiers médicaux des autres sites sont reçus ici, en lecture seule. La caisse, la pharmacie et le stock
                  restent propres à chaque site.
                </p>
                <dl class="pile" style="gap:0.4rem;margin:0">
                  {#each copie.sites as site (site.code)}
                    <div>
                      <dt class="etiquette">{site.nom}{site.marque ? ` (${site.marque})` : ''}</dt>
                      <dd style="margin:0">
                        {site.patients} {site.patients > 1 ? 'dossiers reçus' : 'dossier reçu'}{site.recuLe ? `, mis à jour le ${dateHeure(site.recuLe)}` : ''}
                      </dd>
                    </div>
                  {/each}
                </dl>
              {/if}
            {/if}
          {/if}
        </div>
      {/if}
    </div>
  {:else if onglet === 'services'}
    <ListeParametres
      titre="Services"
      aide="Les grandes parties de la clinique : médecine générale, pédiatrie, maternité…"
      liste="services"
      elements={p.services}
      colonnes={[{ titre: 'Nom', valeur: (e) => e.nom }]}
      champs={[{ cle: 'nom', libelle: 'Nom du service', obligatoire: true }]}
      nouveau={() => ({ id: 0, nom: '', actif: true })}
      libelleAjout="Ajouter un service"
      onModifie={charger}
      onErreur={gerer}
    />
    <ListeParametres
      titre="Salles"
      aide="Cabinets de consultation, salles de soins, salle d'échographie…"
      liste="salles"
      elements={p.salles}
      colonnes={[{ titre: 'Nom', valeur: (e) => e.nom }, { titre: 'Service', valeur: (e) => nomService(e.serviceId) }]}
      champs={[
        { cle: 'nom', libelle: 'Nom de la salle', obligatoire: true },
        { cle: 'serviceId', libelle: 'Service', type: 'choix', options: choixServices },
      ]}
      nouveau={() => ({ id: 0, nom: '', serviceId: null, actif: true })}
      libelleAjout="Ajouter une salle"
      onModifie={charger}
      onErreur={gerer}
    />
  {:else if onglet === 'lits'}
    {#if servicesActifs.length === 0}
      <p class="info">Créez d'abord un service (onglet « Services et salles ») : chaque lit appartient à un service.</p>
    {:else}
      <ListeParametres
        titre="Lits d'hospitalisation"
        aide="Chaque lit apparaît sur la carte des lits de son service. Un lit désactivé est hors service. Le prix par jour servira à la facture du séjour."
        liste="lits"
        elements={p.lits}
        colonnes={[
          { titre: 'Lit', valeur: (e) => e.nom },
          { titre: 'Chambre', valeur: (e) => e.chambre || '—' },
          { titre: 'Service', valeur: (e) => nomService(e.serviceId) },
          { titre: 'Prix par jour', valeur: (e) => montant(e.prixJour, monnaie), nombre: true },
        ]}
        champs={[
          { cle: 'nom', libelle: 'Nom du lit', obligatoire: true, aide: 'Par exemple « MI-1 » ou « Lit 12 ». Deux lits ne peuvent pas avoir le même nom.' },
          { cle: 'chambre', libelle: 'Chambre (facultatif)', aide: 'Par exemple « Chambre 3 » ou « Salle commune ».' },
          { cle: 'serviceId', libelle: 'Service', type: 'choix', options: servicesActifs },
          { cle: 'prixJour', libelle: `Prix par jour (${monnaieCourte(monnaie)})`, type: 'nombre' },
        ]}
        nouveau={() => ({ id: 0, nom: '', chambre: '', serviceId: servicesActifs[0].valeur, prixJour: 0, actif: true })}
        libelleAjout="Ajouter un lit"
        onModifie={charger}
        onErreur={gerer}
      />
    {/if}
  {:else if onglet === 'tarifs'}
    <ListeParametres
      titre="Types de consultation"
      aide="Changer un prix ne modifie pas les factures déjà faites."
      liste="types-consultation"
      elements={p.typesConsultation}
      colonnes={[
        { titre: 'Type', valeur: (e) => e.nom },
        { titre: 'Service', valeur: (e) => nomService(e.serviceId) },
        { titre: 'Prix', valeur: (e) => montant(e.prix, monnaie), nombre: true },
      ]}
      champs={[
        { cle: 'nom', libelle: 'Nom', obligatoire: true },
        { cle: 'serviceId', libelle: 'Service', type: 'choix', options: choixServices },
        { cle: 'prix', libelle: `Prix (${monnaieCourte(monnaie)})`, type: 'nombre' },
      ]}
      nouveau={() => ({ id: 0, nom: '', serviceId: null, prix: 0, actif: true })}
      libelleAjout="Ajouter un type de consultation"
      onModifie={charger}
      onErreur={gerer}
    />
    <ListeParametres
      titre="Actes"
      aide="Pansement, injection, suture… La caisse les ajoute à la main sur une facture, par code ou par nom."
      liste="actes"
      elements={p.actes}
      colonnes={[
        { titre: 'Code', valeur: (e) => e.code || '—' },
        { titre: 'Acte', valeur: (e) => e.nom },
        { titre: 'Prix', valeur: (e) => montant(e.prix, monnaie), nombre: true },
      ]}
      champs={[
        { cle: 'code', libelle: 'Code (facultatif)' },
        { cle: 'nom', libelle: 'Nom', obligatoire: true },
        { cle: 'prix', libelle: `Prix (${monnaieCourte(monnaie)})`, type: 'nombre' },
      ]}
      nouveau={() => ({ id: 0, code: '', nom: '', prix: 0, actif: true })}
      libelleAjout="Ajouter un acte"
      onModifie={charger}
      onErreur={gerer}
    />
    <form class="carte pile" style="max-width:32rem" onsubmit={enregistrerRemise}>
      <h2>Remise du caissier</h2>
      <p class="petit">Le caissier peut accorder seul une remise jusqu'à ce pourcentage de la facture. Au-delà, c'est vous qui l'accordez depuis la caisse.</p>
      {#if messageRemise}<p class="succes" role="status">{messageRemise}</p>{/if}
      {#if erreurRemise}<p class="alerte" role="alert">{erreurRemise}</p>{/if}
      <label class="champ">Remise maximale (%) <input id="p-remise" type="number" min="0" max="100" bind:value={remiseMax} required /></label>
      <div><button type="submit">Enregistrer</button></div>
    </form>
  {:else if onglet === 'conventions'}
    <ListeParametres
      titre="Organismes conventionnés"
      aide="Entreprises et mutuelles qui paient tout ou partie des soins de leurs membres. La caisse sort chaque mois le relevé de ce qu'elles doivent."
      liste="organismes"
      elements={p.organismes}
      colonnes={[
        { titre: 'Organisme', valeur: (e) => e.nom },
        { titre: 'Type', valeur: (e) => libellesTypes[e.type] },
        { titre: 'Téléphone', valeur: (e) => e.telephone || '—' },
        { titre: 'Part prise en charge', valeur: (e) => `${e.tauxPriseEnCharge} %`, nombre: true },
      ]}
      champs={[
        { cle: 'nom', libelle: "Nom de l'organisme", obligatoire: true },
        { cle: 'type', libelle: 'Type', type: 'choix', options: p.typesOrganisme.map((t) => ({ valeur: t, libelle: libellesTypes[t] })) },
        { cle: 'tauxPriseEnCharge', libelle: 'Part prise en charge (%)', type: 'nombre', max: 100, aide: 'Le patient paie le reste.' },
        { cle: 'telephone', libelle: 'Téléphone' },
        { cle: 'adresse', libelle: 'Adresse' },
      ]}
      nouveau={() => ({ id: 0, nom: '', type: 'entreprise', tauxPriseEnCharge: 100, telephone: '', adresse: '', actif: true })}
      libelleAjout="Ajouter un organisme"
      onModifie={charger}
      onErreur={gerer}
    />
  {:else if onglet === 'personnel'}
    <Personnel comptes={donnees.personnel} roles={donnees.roles} moiId={moi.utilisateur.id} codeClinique={p.clinique.code} onModifie={charger} onErreur={gerer} />
  {:else if onglet === 'paiement'}
    <PaiementMobile onErreur={gerer} />
  {:else if onglet === 'import'}
    <ImportDonnees onModifie={charger} onErreur={gerer} />
  {/if}
{/if}
