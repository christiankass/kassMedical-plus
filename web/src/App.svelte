<script>
  import { onMount } from 'svelte';
  import { api, dateHeure, initiales } from './lib/api.js';
  import Marque from './lib/Marque.svelte';
  import Connexion from './pages/Connexion.svelte';
  import Installation from './pages/Installation.svelte';
  import EspaceAdmin from './pages/EspaceAdmin.svelte';
  import Accueil from './pages/Accueil.svelte';
  import Module from './pages/Module.svelte';
  import ImpressionOrdonnance from './pages/ImpressionOrdonnance.svelte';
  import ImpressionCompteRendu from './pages/ImpressionCompteRendu.svelte';
  import ImpressionLabo from './pages/ImpressionLabo.svelte';
  import ImpressionCaisse from './pages/ImpressionCaisse.svelte';
  import ImpressionAccesPatient from './pages/ImpressionAccesPatient.svelte';
  import EspacePatient from './pages/EspacePatient.svelte';
  import Appel from './pages/Appel.svelte';
  import MiseAJour from './lib/MiseAJour.svelte';
  import Icone from './lib/Icone.svelte';

  let chargement = $state(true);
  let config = $state(null);
  let moi = $state(null);
  let message = $state('');
  let route = $state(lireRoute());

  // Adresses : #/ (tableau de bord), #/module/<id>[/<sous-page>], #/admin (espace administrateur)
  // et #/patient[/<code clinique>] (espace patient).
  function lireRoute() {
    const morceaux = location.hash.replace(/^#\/?/, '').split('/');
    if (morceaux[0] === 'admin') return { page: 'admin' };
    // Appel de téléconsultation (serveur en ligne) : #/appel/<invitation>.
    if (morceaux[0] === 'appel') return { page: 'appel', jeton: morceaux[1] ?? '' };
    if (morceaux[0] === 'patient') return { page: 'patient', code: (morceaux[1] ?? '').toLowerCase() };
    if (morceaux[0] === 'imprimer' && morceaux[1] === 'acces-patient') return { page: 'imprimer-acces', id: morceaux[2] };
    if (morceaux[0] === 'imprimer' && morceaux[1] === 'ordonnance') return { page: 'imprimer', id: morceaux[2] };
    if (morceaux[0] === 'imprimer' && morceaux[1] === 'compte-rendu') return { page: 'imprimer-cr', id: morceaux[2] };
    if (morceaux[0] === 'imprimer' && ['resultats', 'etiquettes'].includes(morceaux[1]))
      return { page: 'imprimer-labo', mode: morceaux[1], id: morceaux[2], type: morceaux[3] };
    if (morceaux[0] === 'imprimer' && morceaux[1] === 'facture')
      return { page: 'imprimer-caisse', quoi: 'facture', id: morceaux[2], format: morceaux[3], paiement: morceaux[4] ?? '' };
    if (morceaux[0] === 'imprimer' && morceaux[1] === 'releve')
      return { page: 'imprimer-caisse', quoi: 'releve', id: morceaux[2], mois: morceaux[3] };
    if (morceaux[0] === 'module' && morceaux[1]) return { page: 'module', id: morceaux[1], sous: morceaux[2] ?? '' };
    return { page: 'accueil' };
  }

  // Regroupement des modules dans le menu.
  const groupes = [
    { titre: 'Accueil', ids: ['patients', 'rendez-vous'] },
    { titre: 'Soins', ids: ['consultations', 'laboratoire', 'hospitalisation'] },
    { titre: 'Gestion', ids: ['pharmacie', 'caisse'] },
    { titre: 'Direction', ids: ['statistiques', 'parametres', 'application', 'journal'] },
  ];
  let menu = $derived(
    moi
      ? groupes
          .map((g) => ({ titre: g.titre, modules: moi.modules.filter((m) => g.ids.includes(m.id)) }))
          .filter((g) => g.modules.length)
      : [],
  );

  onMount(() => {
    const changer = () => (route = lireRoute());
    window.addEventListener('hashchange', changer);
    // 403 : clinique suspendue par kassMedical+, le message dit pourquoi.
    const lireMoi = () =>
      api.moi().catch((e) => {
        if (e.statut === 403) message = e.message;
        return null;
      });
    Promise.all([api.config().catch(() => null), lireMoi()])
      .then(([c, m]) => {
        config = c;
        moi = m;
      })
      .finally(() => (chargement = false));
    return () => window.removeEventListener('hashchange', changer);
  });

  function connecte(m) {
    moi = m;
    message = '';
  }

  // Appelé quand le serveur répond 401 (session expirée ou fermée).
  function sessionPerdue(texte) {
    moi = null;
    message = texte;
  }

  function installe() {
    config = { ...config, installation: false };
    location.hash = '#/admin';
  }

  async function deconnecter() {
    try {
      await api.deconnexion();
    } catch {}
    moi = null;
    message = 'Vous êtes déconnecté.';
    location.hash = '#/';
  }
</script>

{#if route.page === 'appel'}
  <!-- L'appel n'a besoin d'aucun compte : l'invitation suffit. -->
  <Appel jeton={route.jeton} />
{:else if chargement}
  <p class="centre">Chargement…</p>
{:else if config?.installation}
  <Installation {config} onInstalle={installe} />
{:else if route.page === 'patient'}
  <!-- L'espace patient a sa propre connexion, ici et sur le serveur en ligne. -->
  <EspacePatient codeClinique={route.code} {config} />
{:else if route.page === 'admin'}
  <EspaceAdmin enLigne={config?.enLigne} />
{:else if !moi}
  <Connexion {message} onConnecte={connecte} />
{:else if route.page === 'imprimer'}
  <ImpressionOrdonnance id={route.id} />
{:else if route.page === 'imprimer-acces'}
  <ImpressionAccesPatient id={route.id} />
{:else if route.page === 'imprimer-cr'}
  <ImpressionCompteRendu id={route.id} />
{:else if route.page === 'imprimer-labo'}
  <ImpressionLabo consultationId={route.id} type={route.type} mode={route.mode} />
{:else if route.page === 'imprimer-caisse'}
  <ImpressionCaisse quoi={route.quoi} id={route.id} format={route.format} paiementId={route.paiement} mois={route.mois} />
{:else}
  <div class="cadre">
    <nav class="menu" aria-label="Menu principal">
      <Marque />
      <p class="clinique">{moi.clinique.nom}</p>
      {#if !moi.distance?.medecin}
        <a class="lien" href="#/" class:actif={route.page === 'accueil'}><Icone nom="accueil" />Tableau de bord</a>
      {/if}
      {#each menu as g (g.titre)}
        <span class="groupe">{g.titre}</span>
        {#each g.modules as m (m.id)}
          <a class="lien" href="#/module/{m.id}" class:actif={route.page === 'module' && route.id === m.id}><Icone nom={m.id} />{m.titre}</a>
        {/each}
      {/each}
      {#if config?.version}<p class="version mono">Version n° {config.version}</p>{/if}
    </nav>
    <div class="principal">
      <header class="barre">
        <div class="qui">
          <span class="avatar" aria-hidden="true">{initiales(moi.utilisateur.nomComplet)}</span>
          <div><strong>{moi.utilisateur.nomComplet}</strong><span class="role">{moi.libelleRole}</span></div>
        </div>
        <button class="discret" onclick={deconnecter}>Se déconnecter</button>
      </header>
      <main>
        {#if moi.distance?.medecin}
          <p class="bandeau-distance" role="status">
            <Icone nom="internet" />
            <span><strong>Téléconsultation depuis chez vous.</strong>
              Vous ne voyez que vos téléconsultations. Ce que vous écrivez est enregistré directement à la clinique.</span>
          </p>
        {:else if moi.distance}
          <p class="bandeau-distance" role="status">
            <Icone nom="internet" />
            <span><strong>Consultation depuis internet, en lecture seule.</strong>
              {moi.distance.copieDu
                ? `Données envoyées par la clinique le ${dateHeure(moi.distance.copieDu)}.`
                : "La clinique n'a encore rien envoyé."}</span>
          </p>
        {:else if moi.utilisateur.role === 'directeur'}
          <MiseAJour charger={api.miseAJour} installer={api.installerMiseAJour} onSessionPerdue={sessionPerdue} />
        {/if}
        {#if route.page === 'module'}
          {#key route.id}
            <Module id={route.id} sous={route.sous} {moi} onSessionPerdue={sessionPerdue} />
          {/key}
        {:else if moi.distance?.medecin}
          <!-- Depuis chez lui, le médecin arrive sur ses téléconsultations. -->
          <Module id="consultations" {moi} onSessionPerdue={sessionPerdue} />
        {:else}
          <Accueil {moi} />
        {/if}
      </main>
    </div>
  </div>
{/if}
