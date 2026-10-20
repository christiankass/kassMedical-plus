<script>
  import { onMount } from 'svelte';
  import { api } from './lib/api.js';
  import Connexion from './pages/Connexion.svelte';
  import Accueil from './pages/Accueil.svelte';
  import Module from './pages/Module.svelte';

  let chargement = $state(true);
  let moi = $state(null);
  let message = $state('');
  let route = $state(lireRoute());

  // Adresses : #/ (accueil) et #/module/<id>.
  function lireRoute() {
    const morceaux = location.hash.replace(/^#\/?/, '').split('/');
    if (morceaux[0] === 'module' && morceaux[1]) return { page: 'module', id: morceaux[1] };
    return { page: 'accueil' };
  }

  onMount(() => {
    const changer = () => (route = lireRoute());
    window.addEventListener('hashchange', changer);
    api.moi()
      .then((m) => (moi = m))
      .catch(() => (moi = null))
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
{:else if !moi}
  <Connexion {message} onConnecte={connecte} />
{:else}
  <div class="cadre">
    <aside class="menu">
      <a class="logo" href="#/">kassMedical<span>+</span></a>
      <p class="clinique">{moi.clinique.nom}</p>
      <nav>
        <a href="#/" class:actif={route.page === 'accueil'}>Accueil</a>
        {#each moi.modules as m (m.id)}
          <a href="#/module/{m.id}" class:actif={route.page === 'module' && route.id === m.id}>{m.titre}</a>
        {/each}
      </nav>
    </aside>
    <div class="principal">
      <header class="barre">
        <div>
          <strong>{moi.utilisateur.nomComplet}</strong>
          <span class="role">{moi.libelleRole}</span>
        </div>
        <button class="secondaire" onclick={deconnecter}>Se déconnecter</button>
      </header>
      <main>
        {#if route.page === 'module'}
          {#key route.id}
            <Module id={route.id} onSessionPerdue={sessionPerdue} />
          {/key}
        {:else}
          <Accueil {moi} />
        {/if}
      </main>
    </div>
  </div>
{/if}
