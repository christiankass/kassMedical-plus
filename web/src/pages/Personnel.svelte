<script>
  import { api } from '../lib/api.js';

  let { comptes, roles, moiId, codeClinique, onModifie, onErreur } = $props();

  let formulaire = $state(null); // nouveau compte ou modification
  let mdp = $state(null); // { id, nom, motDePasse }
  let erreur = $state('');
  let message = $state('');
  let envoi = $state(false);

  const libelle = (r) => roles.find((x) => x.id === r)?.libelle ?? r;
  const format = new Intl.DateTimeFormat('fr-FR', { dateStyle: 'medium' });

  function ouvrir(c) {
    erreur = message = '';
    mdp = null;
    formulaire = c
      ? { id: c.id, identifiant: c.identifiant, nomComplet: c.nomComplet, role: c.role, actif: c.actif }
      : { id: 0, identifiant: '', nomComplet: '', role: 'accueil', motDePasse: '', actif: true };
  }

  async function enregistrer(ev) {
    ev.preventDefault();
    erreur = '';
    envoi = true;
    try {
      if (formulaire.id) {
        await api.modifierCompte(formulaire.id, formulaire);
        message = `Compte de ${formulaire.nomComplet} enregistré.`;
      } else {
        await api.creerCompte(formulaire);
        message = `Compte créé. Donnez à ${formulaire.nomComplet} : code clinique ${codeClinique}, identifiant ${formulaire.identifiant}, et son mot de passe.`;
      }
      formulaire = null;
      await onModifie();
    } catch (e) {
      if (!onErreur(e)) erreur = e.message;
    } finally {
      envoi = false;
    }
  }

  async function basculer(c) {
    erreur = message = '';
    try {
      await api.modifierCompte(c.id, { nomComplet: c.nomComplet, role: c.role, actif: !c.actif });
      message = c.actif ? `${c.nomComplet} ne peut plus se connecter.` : `${c.nomComplet} peut de nouveau se connecter.`;
      await onModifie();
    } catch (e) {
      if (!onErreur(e)) erreur = e.message;
    }
  }

  async function changerMdp(ev) {
    ev.preventDefault();
    erreur = '';
    try {
      await api.motDePasse(mdp.id, mdp.motDePasse);
      message = `Nouveau mot de passe enregistré pour ${mdp.nom}. Ses sessions ouvertes ont été fermées.`;
      mdp = null;
    } catch (e) {
      if (!onErreur(e)) erreur = e.message;
    }
  }
</script>

<section class="pile">
  <div class="entete">
    <div class="pile">
      <h2>Comptes du personnel</h2>
      <p class="petit">Un compte par personne. Un compte désactivé ne peut plus se connecter, mais son historique est gardé.</p>
    </div>
    {#if !formulaire}<button class="secondaire" onclick={() => ouvrir(null)}>Ajouter un compte</button>{/if}
  </div>

  {#if message}<p class="succes" role="status">{message}</p>{/if}
  {#if erreur && !formulaire && !mdp}<p class="alerte" role="alert">{erreur}</p>{/if}

  {#if formulaire}
    <form class="panneau" onsubmit={enregistrer}>
      <h3>{formulaire.id ? `Modifier le compte ${formulaire.identifiant}` : 'Nouveau compte'}</h3>
      {#if erreur}<p class="alerte" role="alert">{erreur}</p>{/if}
      <div class="grille-champs">
        <label class="champ">Nom complet <input id="pe-nom" bind:value={formulaire.nomComplet} required /></label>
        {#if !formulaire.id}
          <label class="champ">
            Identifiant
            <input id="pe-identifiant" bind:value={formulaire.identifiant} autocomplete="off" required />
            <span class="aide">Sans espace ni accent, par exemple «&nbsp;mukendi.a&nbsp;».</span>
          </label>
        {/if}
        <label class="champ">
          Rôle
          <select id="pe-role" bind:value={formulaire.role} disabled={formulaire.id === moiId}>
            {#each roles as r (r.id)}<option value={r.id}>{r.libelle}</option>{/each}
          </select>
        </label>
        {#if !formulaire.id}
          <label class="champ">
            Mot de passe provisoire
            <input id="pe-mdp" bind:value={formulaire.motDePasse} autocomplete="off" required />
            <span class="aide">8 caractères au moins, dont un chiffre.</span>
          </label>
        {/if}
      </div>
      <div class="rangee">
        <button type="submit" disabled={envoi}>{envoi ? 'Enregistrement…' : 'Enregistrer'}</button>
        <button type="button" class="discret" onclick={() => (formulaire = null)}>Annuler</button>
      </div>
    </form>
  {/if}

  {#if mdp}
    <form class="panneau" onsubmit={changerMdp}>
      <h3>Nouveau mot de passe pour {mdp.nom}</h3>
      {#if erreur}<p class="alerte" role="alert">{erreur}</p>{/if}
      <label class="champ">
        Nouveau mot de passe
        <input id="pe-nouveau-mdp" bind:value={mdp.motDePasse} autocomplete="off" required />
        <span class="aide">8 caractères au moins, dont un chiffre. Donnez-le à la personne de vive voix.</span>
      </label>
      <div class="rangee">
        <button type="submit">Enregistrer</button>
        <button type="button" class="discret" onclick={() => (mdp = null)}>Annuler</button>
      </div>
    </form>
  {/if}

  <div class="tableau">
    <table>
      <thead>
        <tr><th>Nom</th><th>Identifiant</th><th>Rôle</th><th>Créé le</th><th>État</th><th></th></tr>
      </thead>
      <tbody>
        {#each comptes as c (c.id)}
          <tr class:inactive={!c.actif}>
            <td><strong>{c.nomComplet}</strong>{#if c.id === moiId} <span class="petit">(vous)</span>{/if}</td>
            <td class="mono">{c.identifiant}</td>
            <td>{libelle(c.role)}</td>
            <td>{format.format(new Date(c.creeLe))}</td>
            <td><span class="puce {c.actif ? 'actif' : 'inactif'}">{c.actif ? 'Actif' : 'Désactivé'}</span></td>
            <td class="actions">
              <button class="discret petit-bouton" onclick={() => ouvrir(c)}>Modifier</button>
              <button class="discret petit-bouton" onclick={() => { formulaire = null; erreur = ''; mdp = { id: c.id, nom: c.nomComplet, motDePasse: '' }; }}>Mot de passe</button>
              {#if c.id !== moiId}
                <button class="discret petit-bouton" onclick={() => basculer(c)}>{c.actif ? 'Désactiver' : 'Réactiver'}</button>
              {/if}
            </td>
          </tr>
        {/each}
      </tbody>
    </table>
  </div>
</section>
