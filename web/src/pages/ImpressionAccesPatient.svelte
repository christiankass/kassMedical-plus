<script>
  import { onMount } from 'svelte';
  import { api } from '../lib/api.js';
  import CodeQR from '../lib/CodeQR.svelte';

  // Fiche d'accès à l'espace patient, à remettre au patient. C'est cette
  // page qui demande le code au serveur : il n'est montré qu'ici, une
  // fois. La boîte de dialogue d'impression s'ouvre toute seule.
  let { id } = $props();

  let d = $state(null);
  let erreur = $state('');

  onMount(async () => {
    try {
      d = await api.patients.donnerCode(id);
      setTimeout(() => window.print(), 300);
    } catch (e) {
      erreur = e.message;
    }
  });

  let k = $derived(d?.clinique);
  let enLigne = $derived(d?.adresseEnLigne ? `${d.adresseEnLigne}/#/patient/${d.codeClinique}` : '');
  let local = $derived(`${d?.adresseLocale || location.origin}/#/patient`);
</script>

<svelte:head><title>Accès à l'espace patient</title></svelte:head>

{#if erreur}
  <p class="alerte" style="margin:2rem">{erreur}</p>
{:else if d}
  <div class="rangee ne-pas-imprimer" style="justify-content:center;padding:1rem">
    <button onclick={() => window.print()}>Imprimer</button>
    <button class="discret" onclick={() => window.close()}>Fermer</button>
  </div>
  <article class="impression fiche-acces">
    <header class="entete-clinique">
      {#if k.logo}<img src="/api/logo/{k.code}" alt="" />{/if}
      <div>
        <strong style="font-size:1.15rem">{k.nom}</strong>
        {#if k.adresse}<div>{k.adresse}</div>{/if}
        {#if k.telephone}<div>Tél. {k.telephone}</div>{/if}
      </div>
    </header>

    <div>
      <h1>Votre espace patient</h1>
      <p>
        {d.patient.sexe === 'F' ? 'Madame' : 'Monsieur'} <strong>{d.patient.nomComplet}</strong>, sur votre téléphone,
        vous retrouvez vos rendez-vous, vos résultats d'examens, vos ordonnances et vos factures.
      </p>
    </div>

    <div class="identifiants">
      <div><span class="etiquette">Code de la clinique</span><span class="valeur mono">{d.codeClinique}</span></div>
      <div><span class="etiquette">Numéro de dossier</span><span class="valeur mono">{d.patient.numero}</span></div>
      <div class="code"><span class="etiquette">Code d'accès</span><span class="valeur mono">{d.code}</span></div>
    </div>

    <div class="adresses">
      <div class="adresse">
        <CodeQR texte={enLigne || local} titre="Code QR de l'adresse de l'espace patient" />
        <div class="pile" style="gap:0.5rem">
          <p style="margin:0">Photographiez ce code avec votre téléphone, ou tapez l'adresse :</p>
          {#if enLigne}
            <div><span class="etiquette">Partout, avec internet</span><span class="mono lien-fiche">{enLigne}</span></div>
            <div><span class="etiquette">Dans la clinique, sur son Wi-Fi</span><span class="mono lien-fiche">{local}</span></div>
          {:else}
            <div><span class="etiquette">Dans la clinique, sur son Wi-Fi</span><span class="mono lien-fiche">{local}</span></div>
          {/if}
        </div>
      </div>
    </div>

    <ul class="consignes">
      <li>Gardez ce code pour vous : il ouvre votre dossier.</li>
      <li>Code perdu ? Demandez un nouveau code à l'accueil. L'ancien ne marchera plus.</li>
      {#if enLigne}<li>Sur internet, vos informations sont mises à jour quand la clinique est connectée.</li>{/if}
    </ul>
  </article>
{/if}
