<script>
  import { onMount } from 'svelte';
  import { api, initiales } from './lib/api.js';
  import Marque from './lib/Marque.svelte';
  import Connexion from './pages/Connexion.svelte';
  import Installation from './pages/Installation.svelte';
  import EspaceAdmin from './pages/EspaceAdmin.svelte';
  import Accueil from './pages/Accueil.svelte';
  import Module from './pages/Module.svelte';
  import ImpressionOrdonnance from './pages/ImpressionOrdonnance.svelte';
  import MiseAJour from './lib/MiseAJour.svelte';
  import MonMotDePasse from './lib/MonMotDePasse.svelte';

  let chargement = $state(true);
  let config = $state(null);
  let moi = $state(null);
  let message = $state('');
  let route = $state(lireRoute());

  // Adresses : #/ (tableau de bord), #/module/<id>[/<sous-page>], #/mot-de-passe et #/admin (espace administrateur).
  function lireRoute() {
    const morceaux = location.hash.replace(/^#\/?/, '').split('/');
    if (morceaux[0] === 'admin') return { page: 'admin' };
    if (morceaux[0] === 'mot-de-passe') return { page: 'motdepasse' };
    if (morceaux[0] === 'imprimer' && morceaux[1] === 'ordonnance') return { page: 'imprimer', id: morceaux[2] };
    if (morceaux[0] === 'module' && morceaux[1]) return { page: 'module', id: morceaux[1], sous: morceaux[2] ?? '' };
    return { page: 'accueil' };
  }

  // Regroupement des modules dans le menu.
  const groupes = [
    { titre: 'Accueil', ids: ['patients', 'rendez-vous'] },
    { titre: 'Soins', ids: ['consultations', 'laboratoire', 'hospitalisation'] },
    { titre: 'Gestion', ids: ['pharmacie', 'caisse'] },
    { titre: 'Direction', ids: ['statistiques', 'parametres', 'journal'] },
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

{#if chargement}
  <p class="centre">Chargement…</p>
{:else if config?.installation}
  <Installation {config} onInstalle={installe} />
{:else if route.page === 'admin' || config?.enLigne}
  <!-- Le serveur en ligne n'a pas de connexion pour le personnel des cliniques. -->
  <EspaceAdmin enLigne={config?.enLigne} />
{:else if !moi}
  <Connexion {message} onConnecte={connecte} />
{:else if route.page === 'imprimer'}
  <ImpressionOrdonnance id={route.id} />
{:else}
  <div class="cadre">
    <nav class="menu" aria-label="Menu principal">
      <Marque />
      <p class="clinique">{moi.clinique.nom}</p>
      <a class="lien" href="#/" class:actif={route.page === 'accueil'}>Tableau de bord</a>
      {#each menu as g (g.titre)}
        <span class="groupe">{g.titre}</span>
        {#each g.modules as m (m.id)}
          <a class="lien" href="#/module/{m.id}" class:actif={route.page === 'module' && route.id === m.id}>{m.titre}</a>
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
        <div class="rangee" style="gap:0.25rem">
          <a class="bouton discret" href="#/mot-de-passe">Mon mot de passe</a>
          <button class="discret" onclick={deconnecter}>Se déconnecter</button>
        </div>
      </header>
      <main>
        {#if moi.utilisateur.role === 'directeur'}
          <MiseAJour charger={api.miseAJour} installer={api.installerMiseAJour} />
        {/if}
        {#if route.page === 'module'}
          {#key route.id}
            <Module id={route.id} sous={route.sous} {moi} onSessionPerdue={sessionPerdue} />
          {/key}
        {:else if route.page === 'motdepasse'}
          <MonMotDePasse changer={api.monMotDePasse} onSessionPerdue={sessionPerdue} />
        {:else}
          <Accueil {moi} />
        {/if}
      </main>
    </div>
  </div>
{/if}
