<script>
  import { onMount } from 'svelte';
  import { api, dateHeure, depuis } from '../lib/api.js';
  import BonLabo from './BonLabo.svelte';
  import CatalogueExamens from './CatalogueExamens.svelte';

  // Module du laboratoire : la file des bons (examens d'une consultation)
  // avec ses compteurs, pour le laboratoire et pour l'imagerie, et le
  // catalogue des examens.
  let { sous = '', onSessionPerdue } = $props();

  const onglets = [
    { id: '', titre: 'Laboratoire' },
    { id: 'imagerie', titre: 'Imagerie' },
    { id: 'catalogue', titre: 'Catalogue des examens' },
  ];
  let onglet = $derived(onglets.some((o) => o.id === sous) ? sous : '');
  let type = $derived(onglet === 'imagerie' ? 'imagerie' : 'labo');

  let t = $state(null); // { bons, compteurs, monnaie }
  let erreur = $state('');
  let ouvert = $state(null); // { consultationId, type }
  let filtre = $state('a_traiter');
  let maintenant = $state(Date.now());

  onMount(() => {
    // Les nouvelles demandes arrivent sans recharger la page.
    const minuteur = setInterval(() => {
      maintenant = Date.now();
      if (!ouvert && onglet !== 'catalogue') charger();
    }, 30000);
    return () => clearInterval(minuteur);
  });

  // Changer d'onglet recharge la file du bon type.
  $effect(() => {
    onglet;
    ouvert = null;
    erreur = '';
    filtre = 'a_traiter';
    t = null;
    if (onglet !== 'catalogue') charger();
  });

  async function charger() {
    try {
      t = await api.laboratoire.tableau(type);
    } catch (e) {
      gerer(e);
    }
  }

  function gerer(e) {
    if (e.statut === 401) onSessionPerdue(e.message);
    else erreur = e.message;
  }

  const etats = [
    { id: 'a_prendre', titre: 'À prendre en charge', aide: 'Demandes reçues' },
    { id: 'en_cours', titre: 'En attente de résultat', aide: 'Prélevés, à analyser' },
    { id: 'a_valider', titre: 'À valider', aide: 'Résultats saisis' },
    { id: 'valide', titre: "Validés aujourd'hui", aide: 'Envoyés au médecin' },
  ];
  const libelleEtat = Object.fromEntries(etats.map((e) => [e.id, e.titre]));
  const classeEtat = { a_prendre: 'info', en_cours: 'gravite-moderee', a_valider: 'imagerie', valide: 'actif' };

  let bons = $derived(
    t?.bons.filter((b) => (filtre === 'a_traiter' ? b.etat !== 'valide' : b.etat === filtre)) ?? [],
  );

  async function fermer() {
    ouvert = null;
    await charger();
  }
</script>

<nav class="onglets onglets-liens" aria-label="Pages du laboratoire">
  {#each onglets as o (o.id)}
    <a href="#/module/laboratoire{o.id ? '/' + o.id : ''}" class:actif={onglet === o.id} aria-current={onglet === o.id ? 'page' : undefined}>{o.titre}</a>
  {/each}
</nav>

{#if erreur}<p class="alerte" role="alert">{erreur}</p>{/if}

{#if onglet === 'catalogue'}
  <CatalogueExamens onErreur={gerer} />
{:else if ouvert}
  {#key ouvert.consultationId + ouvert.type}
    <BonLabo consultationId={ouvert.consultationId} type={ouvert.type} monnaie={t?.monnaie} onRetour={fermer} onErreur={gerer} />
  {/key}
{:else if !t}
  {#if !erreur}<p>Chargement…</p>{/if}
{:else}
  <div class="compteurs" role="group" aria-label="Filtrer les bons">
    {#each etats as e (e.id)}
      <button type="button" class="compteur etat-{e.id}" aria-pressed={filtre === e.id} onclick={() => (filtre = filtre === e.id ? 'a_traiter' : e.id)}>
        <span class="chiffre">{t.compteurs[e.id]}</span>
        <span class="titre">{e.titre}</span>
        <span class="petit">{e.aide}</span>
      </button>
    {/each}
  </div>

  <section class="pile">
    <div class="entete">
      <h2>
        {filtre === 'a_traiter' ? 'Bons à traiter' : libelleEtat[filtre]}
        <span class="compte">{bons.length}</span>
      </h2>
      {#if filtre !== 'a_traiter'}<button class="discret petit-bouton" onclick={() => (filtre = 'a_traiter')}>Voir tous les bons à traiter</button>{/if}
    </div>
    <div class="tableau">
      <table>
        <thead><tr><th>N° {type === 'labo' ? 'labo' : 'imagerie'}</th><th>Patient</th><th>Examens</th><th>Demandé</th><th>État</th><th></th></tr></thead>
        <tbody>
          {#each bons as b (b.consultationId)}
            <tr>
              <td class="mono">{b.numero || '—'}</td>
              <td><strong>{b.patient.nomComplet}</strong><br /><span class="mono petit">{b.patient.numero}</span></td>
              <td>
                {#if b.urgent}<span class="puce urgent">Urgent</span>{/if}
                {b.lignes.map((l) => l.code || l.libelle).join(', ')}
                <br /><span class="petit">{b.medecin}</span>
              </td>
              <td title={dateHeure(b.demandeLe)}>{maintenant - new Date(b.demandeLe) < 6e4 ? "à l'instant" : maintenant - new Date(b.demandeLe) < 864e5 ? `il y a ${depuis(b.demandeLe, maintenant)}` : dateHeure(b.demandeLe)}</td>
              <td><span class="puce {classeEtat[b.etat]}">{libelleEtat[b.etat]}</span></td>
              <td>
                <button class="petit-bouton" class:secondaire={b.etat === 'valide'} onclick={() => (ouvert = { consultationId: b.consultationId, type: b.type })}>
                  {b.etat === 'a_prendre' ? 'Prendre en charge' : b.etat === 'valide' ? 'Voir' : 'Saisir'}
                </button>
              </td>
            </tr>
          {:else}
            <tr>
              <td colspan="6" class="vide">
                {filtre === 'a_traiter'
                  ? `Aucune demande en attente. Elles arrivent ici dès que le médecin demande un examen ${type === 'labo' ? 'de laboratoire' : "d'imagerie"}.`
                  : 'Aucun bon dans cet état.'}
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  </section>
{/if}
