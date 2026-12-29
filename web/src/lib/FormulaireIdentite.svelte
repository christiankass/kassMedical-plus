<script>
  // Champs en majuscules (class uppercase) : les anciens dossiers saisis en
  // minuscules s'affichent aussi en majuscules ici ; ils seront enregistrés
  // ainsi à la prochaine modification. Le texte d'exemple reste normal.
  import { majuscules } from './majuscules.js';
  // Champs de l'identité d'un patient, pour la création et la modification.
  // Les champs principaux d'abord ; le reste est replié pour aller vite à
  // l'accueil.
  let { identite = $bindable(), etatsCivils, prefixe = 'pat', ouvert = false } = $props();

  const aujourdhui = new Date().toISOString().slice(0, 10);
</script>

<div class="pile">
  <div class="grille-champs">
    <label class="champ">Nom <input id="{prefixe}-nom" use:majuscules class="uppercase placeholder:normal-case" bind:value={identite.nom} required autocomplete="off" /></label>
    <label class="champ">Post-nom <input id="{prefixe}-postnom" use:majuscules class="uppercase placeholder:normal-case" bind:value={identite.postNom} autocomplete="off" /></label>
    <label class="champ">Prénom <input id="{prefixe}-prenom" use:majuscules class="uppercase placeholder:normal-case" bind:value={identite.prenom} autocomplete="off" /></label>
  </div>
  <div class="grille-champs">
    <fieldset class="champ choix-sexe">
      <legend>Sexe</legend>
      <div class="rangee">
        <label class="case"><input type="radio" name="{prefixe}-sexe" value="F" bind:group={identite.sexe} required /> Féminin</label>
        <label class="case"><input type="radio" name="{prefixe}-sexe" value="M" bind:group={identite.sexe} /> Masculin</label>
      </div>
    </fieldset>
    <label class="champ">
      Date de naissance
      <input id="{prefixe}-naissance" type="date" max={aujourdhui} bind:value={identite.dateNaissance} />
      <span class="aide">Laissez vide si elle est inconnue.</span>
    </label>
    <label class="champ">Téléphone <input id="{prefixe}-tel1" type="tel" bind:value={identite.telephone1} placeholder="+243 81 …" /></label>
  </div>

  <details class="plus-de-champs" open={ouvert}>
    <summary>Autres informations (adresse, profession, personne à prévenir…)</summary>
    <div class="pile" style="padding-top:0.9rem">
      <div class="grille-champs">
        <label class="champ">Lieu de naissance <input id="{prefixe}-lieu" use:majuscules class="uppercase placeholder:normal-case" bind:value={identite.lieuNaissance} /></label>
        <label class="champ">Nationalité <input id="{prefixe}-nationalite" use:majuscules class="uppercase placeholder:normal-case" bind:value={identite.nationalite} /></label>
        <label class="champ">
          État civil
          <select id="{prefixe}-etatcivil" bind:value={identite.etatCivil}>
            <option value="">—</option>
            {#each etatsCivils as e (e)}<option value={e}>{e}</option>{/each}
          </select>
        </label>
        <label class="champ">Profession <input id="{prefixe}-profession" use:majuscules class="uppercase placeholder:normal-case" bind:value={identite.profession} /></label>
      </div>
      <div class="grille-champs">
        <label class="champ">Deuxième téléphone <input id="{prefixe}-tel2" type="tel" bind:value={identite.telephone2} /></label>
        <label class="champ">Troisième téléphone <input id="{prefixe}-tel3" type="tel" bind:value={identite.telephone3} /></label>
        <label class="champ">E-mail <input id="{prefixe}-email" type="email" bind:value={identite.email} /></label>
      </div>
      <div class="grille-champs">
        <label class="champ">Ville <input id="{prefixe}-ville" use:majuscules class="uppercase placeholder:normal-case" bind:value={identite.ville} /></label>
        <label class="champ">Commune <input id="{prefixe}-commune" use:majuscules class="uppercase placeholder:normal-case" bind:value={identite.commune} /></label>
        <label class="champ">Adresse <input id="{prefixe}-adresse" use:majuscules class="uppercase placeholder:normal-case" bind:value={identite.adresse} placeholder="Avenue, numéro, quartier" /></label>
      </div>
      <div class="grille-champs">
        <label class="champ">Personne à prévenir <input id="{prefixe}-contact" use:majuscules class="uppercase placeholder:normal-case" bind:value={identite.contactNom} /></label>
        <label class="champ">Son téléphone <input id="{prefixe}-contacttel" type="tel" bind:value={identite.contactTelephone} /></label>
        <label class="champ">
          Autre n° de dossier
          <input id="{prefixe}-fosa" use:majuscules class="uppercase placeholder:normal-case" bind:value={identite.numeroFosa} />
          <span class="aide">Son numéro de dossier dans un autre registre (cahier, autre logiciel, autre centre), s'il en a un. On peut le taper dans la recherche.</span>
        </label>
      </div>
    </div>
  </details>
</div>
