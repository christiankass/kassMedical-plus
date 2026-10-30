<script>
  import { onMount } from 'svelte';
  import { api, montant } from '../lib/api.js';
  import Icone from '../lib/Icone.svelte';
  import { alerteAbonnement } from '../lib/abonnement.js';

  let { moi } = $props();

  // Tableau de bord clair (essai du 28/10/2026, d'après le modèle choisi
  // par christian) : cartes claires, une seule couleur d'accent, un petit
  // graphique de la semaine dans chaque carte de chiffre.
  const aModule = (id) => moi.modules.some((m) => m.id === id);
  const prenom = moi.utilisateur.nomComplet;
  const aujourdhui = new Date().toLocaleDateString('fr-FR', { weekday: 'long', day: 'numeric', month: 'long', year: 'numeric' });
  const jourISO = new Date().toLocaleDateString('sv-SE'); // AAAA-MM-JJ, heure locale

  let chiffres = $state(null); // directeur
  let rendezVous = $state(null); // accueil, infirmier, médecin
  let passages = $state(null);
  let alerteAb = $state(''); // directeur, sur le serveur de la clinique

  onMount(() => {
    if (aModule('parametres') && !moi.distance)
      api.abonnement.lire().then((a) => (alerteAb = alerteAbonnement(a.abonnement, a.joursAvantFin))).catch(() => {});
    if (aModule('statistiques')) api.statistiques().then((t) => (chiffres = t)).catch(() => {});
    if (aModule('rendez-vous')) {
      api.accueil.agenda(jourISO).then((a) => (rendezVous = a.rendezVous)).catch(() => {});
      api.accueil.file().then((f) => (passages = f.passages)).catch(() => {});
    }
  });

  // Les 7 derniers jours (jusqu'à aujourd'hui) d'une série du mois.
  const semaine = (points = []) => points.filter((p) => p.jour <= jourISO).slice(-7);
  const jourCourt = (j) => new Date(j + 'T12:00:00').toLocaleDateString('fr-FR', { weekday: 'short' }).replace('.', '');

  // Courbe lissée d'une semaine, dans une boîte de 260 × 70.
  function courbe(points) {
    if (points.length < 2) return null;
    const max = Math.max(1, ...points.map((p) => p.valeur));
    const xy = points.map((p, i) => [(i * 260) / (points.length - 1), 62 - (p.valeur / max) * 54]);
    let d = `M${xy[0][0]},${xy[0][1]}`;
    for (let i = 1; i < xy.length; i++) {
      const [x0, y0] = xy[i - 1];
      const [x1, y1] = xy[i];
      const mx = (x0 + x1) / 2;
      d += ` C${mx},${y0} ${mx},${y1} ${x1},${y1}`;
    }
    return { d, aire: `${d} L260,70 L0,70 Z`, dernier: xy[xy.length - 1] };
  }

  let consultations = $derived(chiffres ? semaine(chiffres.consultations.parJour) : []);
  let recettes = $derived(chiffres ? semaine(chiffres.recettes.parJour) : []);
  let maxRecettes = $derived(Math.max(1, ...recettes.map((p) => p.valeur)));
  let traceConsultations = $derived(courbe(consultations));
  let tauxLits = $derived(chiffres && chiffres.lits.actifs ? Math.round((chiffres.lits.occupes * 100) / chiffres.lits.actifs) : 0);

  // Rendez-vous du jour, dans l'ordre de l'heure.
  let rdvJour = $derived((rendezVous ?? []).filter((r) => r.statut !== 'annule').sort((a, b) => a.debut.localeCompare(b.debut)));
  let enAttente = $derived((passages ?? []).filter((p) => p.statut === 'attente').length);
  let enConsultation = $derived((passages ?? []).filter((p) => p.statut === 'consultation').length);
  const libellesRdv = { prevu: 'Prévu', arrive: 'Arrivé', absent: 'Absent', annule: 'Annulé' };
  const heure = (d) => d.slice(11, 16);
</script>

<header class="tdb-entete">
  <div class="pile" style="gap:0.15rem">
    <p class="tdb-date">{aujourdhui}</p>
    <h1>Bonjour, {prenom} !</h1>
    <p class="tdb-role">{moi.libelleRole} · {moi.clinique.nom}</p>
  </div>
  {#if aModule('statistiques')}
    <a class="bouton secondaire" href="#/module/statistiques"><Icone nom="statistiques" taille={18} /> Toutes les statistiques</a>
  {/if}
</header>

{#if alerteAb}
  <p class="tdb-abonnement" role="status">
    <Icone nom="alerte" taille={20} />
    <span>{alerteAb} Allez dans Paramètres, onglet « Abonnement », pour le payer par Mobile Money.</span>
  </p>
{/if}

{#if chiffres}
  <section class="tdb-cartes" aria-label="Aujourd'hui dans la clinique">
    <a class="tdb-carte" href="#/module/statistiques">
      <div class="tdb-titre"><span class="tdb-icone"><Icone nom="consultations" taille={20} /></span>Consultations du jour</div>
      <p class="tdb-chiffre">{chiffres.aujourdhui.consultations}</p>
      <p class="tdb-note">{chiffres.consultations.total} ce mois-ci</p>
      {#if traceConsultations}
        <svg class="tdb-graphique" viewBox="0 0 260 86" role="img" aria-label="Consultations des 7 derniers jours">
          <path d={traceConsultations.aire} class="aire" />
          <path d={traceConsultations.d} class="trait" />
          <circle cx={traceConsultations.dernier[0]} cy={traceConsultations.dernier[1]} r="4.5" class="point" />
          {#each consultations as p, i (p.jour)}
            <text x={(i * 260) / (consultations.length - 1)} y="84" text-anchor={i === 0 ? 'start' : i === consultations.length - 1 ? 'end' : 'middle'}>{jourCourt(p.jour)}</text>
          {/each}
        </svg>
      {/if}
    </a>

    <a class="tdb-carte" href="#/module/statistiques">
      <div class="tdb-titre"><span class="tdb-icone"><Icone nom="caisse" taille={20} /></span>Encaissé aujourd'hui</div>
      <p class="tdb-chiffre petit-chiffre">{montant(chiffres.aujourdhui.encaisse, chiffres.monnaie)}</p>
      <p class="tdb-note">{montant(chiffres.recettes.encaisse, chiffres.monnaie)} ce mois-ci</p>
      {#if recettes.length}
        <div class="tdb-barres" role="img" aria-label="Encaissements des 7 derniers jours">
          {#each recettes as p (p.jour)}
            <div class="tdb-barre" class:aujourdhui={p.jour === jourISO}>
              <span style="height:{Math.max(4, (p.valeur / maxRecettes) * 100)}%"></span>
              <small>{jourCourt(p.jour)}</small>
            </div>
          {/each}
        </div>
      {/if}
    </a>

    <a class="tdb-carte" href="#/module/statistiques">
      <div class="tdb-titre"><span class="tdb-icone"><Icone nom="hospitalisation" taille={20} /></span>Lits occupés</div>
      <p class="tdb-chiffre">{chiffres.lits.occupes} <small>/ {chiffres.lits.actifs}</small></p>
      <p class="tdb-note">{tauxLits} % d'occupation · {chiffres.lits.admissions} admissions ce mois-ci</p>
      <div class="tdb-jauge" role="img" aria-label="{tauxLits} % des lits occupés"><span style="width:{tauxLits}%"></span></div>
      <p class="tdb-note">{chiffres.aujourdhui.patients} patients reçus aujourd'hui</p>
    </a>

    <a class="tdb-carte" href="#/module/statistiques">
      <div class="tdb-titre"><span class="tdb-icone"><Icone nom="pharmacie" taille={20} /></span>Médicaments à commander</div>
      <p class="tdb-chiffre" class:alerte-chiffre={chiffres.stock.ruptures.length > 0}>{chiffres.stock.ruptures.length}</p>
      {#if chiffres.stock.ruptures.length}
        <ul class="tdb-liste">
          {#each chiffres.stock.ruptures.slice(0, 3) as r (r.produitId)}<li>{r.produit}</li>{/each}
          {#if chiffres.stock.ruptures.length > 3}<li class="tdb-note">et {chiffres.stock.ruptures.length - 3} {chiffres.stock.ruptures.length - 3 > 1 ? "autres" : "autre"}</li>{/if}
        </ul>
      {:else}
        <p class="tdb-note">Le stock est suffisant.</p>
      {/if}
    </a>
  </section>
{/if}

{#if rendezVous}
  <section class="tdb-cartes" aria-label="La journée">
    <div class="tdb-carte">
      <div class="tdb-titre"><span class="tdb-icone"><Icone nom="rendez-vous" taille={20} /></span>Rendez-vous du jour</div>
      <p class="tdb-chiffre">{rdvJour.length}</p>
      <p class="tdb-note">{rdvJour.filter((r) => r.statut === 'arrive').length} déjà arrivés</p>
    </div>
    <div class="tdb-carte">
      <div class="tdb-titre"><span class="tdb-icone"><Icone nom="patients" taille={20} /></span>Salle d'attente</div>
      <p class="tdb-chiffre">{enAttente}</p>
      <p class="tdb-note">{enConsultation} en consultation en ce moment</p>
    </div>
  </section>

  <section class="tdb-carte tdb-large" aria-labelledby="titre-rdv">
    <div class="tdb-entete-carte">
      <div class="tdb-titre" id="titre-rdv"><span class="tdb-icone"><Icone nom="rendez-vous" taille={20} /></span>Rendez-vous d'aujourd'hui</div>
      <a href="#/module/rendez-vous">Voir l'agenda</a>
    </div>
    {#if rdvJour.length}
      <div class="tableau">
        <table>
          <thead><tr><th>Heure</th><th>Patient</th><th>Médecin</th><th>Motif</th><th>Statut</th></tr></thead>
          <tbody>
            {#each rdvJour.slice(0, 8) as r (r.id)}
              <tr>
                <td class="mono">{heure(r.debut)}</td>
                <td><strong>{r.patient.nomComplet}</strong><br /><span class="petit mono">{r.patient.numero}</span></td>
                <td>{r.medecin || '—'}{#if r.service}<br /><span class="petit">{r.service}</span>{/if}</td>
                <td>{r.motif || '—'}</td>
                <td><span class="puce rdv-{r.statut}">{libellesRdv[r.statut]}</span></td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
      {#if rdvJour.length > 8}<p class="tdb-note">et {rdvJour.length - 8} {rdvJour.length - 8 > 1 ? "autres" : "autre"} dans l'agenda.</p>{/if}
    {:else}
      <p class="tdb-note">Aucun rendez-vous aujourd'hui.</p>
    {/if}
  </section>
{/if}

<section class="pile" aria-labelledby="titre-acces" style="gap:0.75rem">
  <h2 id="titre-acces" class="tdb-h2">Accès rapide</h2>
  <div class="tdb-acces">
    {#each moi.modules as m (m.id)}
      <a class="tdb-module" href="#/module/{m.id}">
        <span class="tdb-icone"><Icone nom={m.id} taille={22} /></span>
        <span class="pile" style="gap:0.1rem">
          <strong>{m.titre}</strong>
          <span class="petit">{m.description}</span>
        </span>
      </a>
    {:else}
      <p>Aucun module n'est disponible pour votre rôle.</p>
    {/each}
  </div>
</section>

<style>
  .tdb-abonnement { display: flex; gap: 0.6rem; align-items: center; margin: 0 0 1rem; padding: 0.75rem 1rem; border-radius: 12px;
    background: var(--attention-pale); color: var(--attention); border: 1px solid color-mix(in srgb, var(--attention) 30%, transparent); }
  .tdb-entete { display: flex; flex-wrap: wrap; align-items: flex-end; justify-content: space-between; gap: 1rem; }
  .tdb-entete h1 { font-size: 2rem; font-weight: 400; color: var(--encre); }
  .tdb-date { margin: 0; font-size: 0.9rem; color: var(--encre-2); }
  .tdb-date::first-letter { text-transform: uppercase; }
  .tdb-role { margin: 0; color: var(--encre-2); }

  .tdb-cartes { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(250px, 100%), 1fr)); gap: 1rem; }
  .tdb-carte {
    display: grid; align-content: start; gap: 0.35rem; min-width: 0;
    padding: 1.1rem 1.25rem; border-radius: 18px; background: var(--surface);
    border: 1px solid var(--trait); box-shadow: var(--ombre); color: var(--encre); text-decoration: none;
  }
  a.tdb-carte:hover { border-color: var(--bleu-medical); }
  .tdb-titre { display: flex; align-items: center; gap: 0.6rem; font-weight: 500; }
  .tdb-icone {
    display: inline-flex; align-items: center; justify-content: center; flex: none;
    width: 2.2rem; height: 2.2rem; border-radius: 50%; background: var(--bleu-pale); color: var(--bleu-medical);
  }
  .tdb-chiffre { margin: 0.35rem 0 0; font: 400 2.4rem/1.1 var(--f-titre); color: var(--encre); }
  .tdb-chiffre small { font-size: 1.2rem; color: var(--encre-2); }
  .tdb-chiffre.petit-chiffre { font-size: 1.9rem; }
  .tdb-chiffre.alerte-chiffre { color: var(--critique); }
  .tdb-note { margin: 0; font-size: 0.88rem; color: var(--encre-2); }

  .tdb-graphique { width: 100%; height: auto; margin-top: 0.4rem; overflow: visible; }
  .tdb-graphique .trait { fill: none; stroke: var(--bleu-medical); stroke-width: 2.5; }
  .tdb-graphique .aire { fill: var(--bleu-pale); }
  .tdb-graphique .point { fill: var(--surface); stroke: var(--bleu-fort); stroke-width: 2.5; }
  .tdb-graphique text { font-size: 10px; fill: var(--encre-2); }

  .tdb-barres { display: grid; grid-auto-flow: column; grid-auto-columns: 1fr; gap: 0.4rem; height: 86px; margin-top: 0.4rem; }
  .tdb-barre { display: grid; grid-template-rows: 1fr auto; justify-items: center; gap: 0.2rem; min-height: 0; }
  .tdb-barre span { align-self: end; width: 100%; max-width: 1.6rem; border-radius: 6px; background: var(--trait); }
  .tdb-barre.aujourdhui span { background: var(--bleu-medical); }
  .tdb-barre small { font-size: 10px; color: var(--encre-2); }

  .tdb-jauge { height: 0.8rem; border-radius: 99px; background: var(--bleu-pale); overflow: hidden; margin: 0.5rem 0 0.2rem; }
  .tdb-jauge span { display: block; height: 100%; border-radius: 99px; background: var(--bleu-medical); }

  .tdb-liste { margin: 0.2rem 0 0; padding-left: 1.1rem; font-size: 0.92rem; }

  .tdb-large { gap: 0.75rem; }
  .tdb-entete-carte { display: flex; justify-content: space-between; align-items: center; gap: 1rem; flex-wrap: wrap; }

  .tdb-h2 { font-size: 1.15rem; font-weight: 500; }
  .tdb-acces { display: grid; grid-template-columns: repeat(auto-fill, minmax(min(260px, 100%), 1fr)); gap: 0.75rem; }
  .tdb-module {
    display: flex; gap: 0.8rem; align-items: flex-start; padding: 0.9rem 1rem; border-radius: 14px;
    background: var(--surface); border: 1px solid var(--trait); color: var(--encre); text-decoration: none;
  }
  .tdb-module:hover { border-color: var(--bleu-medical); }
  .tdb-module strong { font-weight: 500; }
</style>
