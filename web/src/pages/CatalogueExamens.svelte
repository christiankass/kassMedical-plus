<script>
  import { onMount } from 'svelte';
  import { api, montant } from '../lib/api.js';

  // Catalogue des examens de la clinique : ce que le médecin peut
  // demander, le prix, et pour le laboratoire ce que l'on mesure avec les
  // valeurs normales.
  let { onErreur } = $props();

  let examens = $state(null);
  let monnaie = $state('');
  let type = $state('labo');
  let filtre = $state('');
  let voirInactifs = $state(false);
  let edite = $state(null); // examen en cours de modification
  let erreur = $state('');
  let message = $state('');
  let envoi = $state(false);

  onMount(charger);

  async function charger() {
    try {
      const r = await api.laboratoire.catalogue();
      examens = r.examens;
      monnaie = r.monnaie;
    } catch (e) {
      onErreur(e);
    }
  }

  const cle = (t) => t.normalize('NFD').replace(/[̀-ͯ]/g, '').toLowerCase();
  let familles = $derived.by(() => {
    if (!examens) return [];
    const f = cle(filtre.trim());
    const res = new Map();
    for (const e of examens) {
      if (e.type !== type || (!voirInactifs && !e.actif)) continue;
      if (f && !cle(`${e.code} ${e.libelle} ${e.famille}`).includes(f)) continue;
      if (!res.has(e.famille)) res.set(e.famille, []);
      res.get(e.famille).push(e);
    }
    return [...res];
  });
  let nomsFamilles = $derived([...new Set(examens?.filter((e) => e.type === type).map((e) => e.famille) ?? [])]);

  const nombre = (n) => (n == null ? '' : String(n).replace('.', ','));
  const lire = (s) => {
    s = String(s ?? '').trim().replace(/\s/g, '').replace(',', '.');
    return s === '' ? null : Number(s);
  };
  function normale(p) {
    if (p.choix.length) return p.normal ? `Normal : ${p.normal}` : p.choix.join(' / ');
    if (p.min != null && p.max != null) return `${nombre(p.min)} – ${nombre(p.max)} ${p.unite}`;
    if (p.max != null) return `< ${nombre(p.max)} ${p.unite}`;
    if (p.min != null) return `> ${nombre(p.min)} ${p.unite}`;
    return p.unite || 'Texte libre';
  }

  function ouvrir(e) {
    erreur = message = '';
    // Le formulaire écrit les nombres et les choix comme on les tape.
    edite = e
      ? {
          ...e,
          parametres: e.parametres.map((p) => ({ ...p, min: nombre(p.min), max: nombre(p.max), choix: p.choix.join(', ') })),
        }
      : { id: 0, type, code: '', libelle: '', famille: '', prix: 0, actif: true, parametres: [] };
  }

  const ajouterParametre = () => edite.parametres.push({ nom: '', unite: '', min: '', max: '', choix: '', normal: '' });
  function deplacer(i, d) {
    const l = edite.parametres;
    [l[i], l[i + d]] = [l[i + d], l[i]];
  }
  const choixDe = (p) => p.choix.split(',').map((c) => c.trim()).filter(Boolean);

  async function enregistrer(ev) {
    ev.preventDefault();
    erreur = '';
    const e = {
      ...edite,
      prix: Number(edite.prix) || 0,
      parametres: edite.parametres.map((p) => {
        const choix = choixDe(p);
        return { nom: p.nom, unite: p.unite, choix, normal: choix.includes(p.normal) ? p.normal : '', min: choix.length ? null : lire(p.min), max: choix.length ? null : lire(p.max) };
      }),
    };
    for (const p of e.parametres) {
      if (Number.isNaN(p.min) || Number.isNaN(p.max)) {
        erreur = `Pour « ${p.nom} », les valeurs normales doivent être des nombres (par exemple 0,70).`;
        return;
      }
    }
    envoi = true;
    try {
      const r = await api.laboratoire.enregistrerExamen(e);
      message = `${r.libelle} : enregistré.`;
      edite = null;
      await charger();
    } catch (err) {
      if (err.statut === 401) onErreur(err);
      else erreur = err.message;
    } finally {
      envoi = false;
    }
  }
</script>

{#if message}<p class="succes" role="status">{message}</p>{/if}

{#if edite}
  <form class="panneau" onsubmit={enregistrer}>
    <h2>{edite.id ? edite.libelle : 'Nouvel examen'}</h2>
    {#if erreur}<p class="alerte" role="alert" style="margin:0">{erreur}</p>{/if}
    <div class="grille-champs">
      <label class="champ">Code <input class="mono" bind:value={edite.code} required maxlength="20" placeholder="NFS" /></label>
      <label class="champ large">Nom de l'examen <input bind:value={edite.libelle} required maxlength="200" /></label>
      <label class="champ">
        Famille
        <input bind:value={edite.famille} list="familles-examens" maxlength="60" />
        <datalist id="familles-examens">{#each nomsFamilles as f (f)}<option value={f}></option>{/each}</datalist>
      </label>
      <label class="champ">Prix ({monnaie}) <input class="mono" type="number" min="0" bind:value={edite.prix} /></label>
      <label class="case" style="align-self:end"><input type="checkbox" bind:checked={edite.actif} /> Proposé aux médecins</label>
    </div>

    {#if edite.type === 'labo'}
      <div class="pile" style="gap:0.6rem">
        <div>
          <h3>Ce que l'on mesure</h3>
          <p class="petit" style="margin:0">
            Pour un chiffre, écrivez l'unité et les valeurs normales : une valeur en dehors sera signalée. Pour des réponses au choix,
            écrivez-les séparées par des virgules (Négatif, Positif) et indiquez la réponse normale. Sans rien, le résultat s'écrit librement.
          </p>
        </div>
        {#each edite.parametres as p, i (i)}
          <div class="ligne-parametre">
            <label class="champ">Paramètre <input bind:value={p.nom} required /></label>
            <label class="champ">Unité <input bind:value={p.unite} disabled={!!choixDe(p).length} /></label>
            <label class="champ">Normale min. <input class="mono" inputmode="decimal" bind:value={p.min} disabled={!!choixDe(p).length} /></label>
            <label class="champ">Normale max. <input class="mono" inputmode="decimal" bind:value={p.max} disabled={!!choixDe(p).length} /></label>
            <label class="champ">Réponses au choix <input bind:value={p.choix} placeholder="Négatif, Positif" /></label>
            <label class="champ">
              Réponse normale
              <select bind:value={p.normal} disabled={!choixDe(p).length}>
                <option value="">—</option>
                {#each choixDe(p) as c (c)}<option value={c}>{c}</option>{/each}
              </select>
            </label>
            <div class="rangee actions-parametre">
              <button type="button" class="discret petit-bouton" aria-label="Monter {p.nom}" disabled={i === 0} onclick={() => deplacer(i, -1)}>↑</button>
              <button type="button" class="discret petit-bouton" aria-label="Descendre {p.nom}" disabled={i === edite.parametres.length - 1} onclick={() => deplacer(i, 1)}>↓</button>
              <button type="button" class="discret petit-bouton" onclick={() => edite.parametres.splice(i, 1)}>Retirer</button>
            </div>
          </div>
        {:else}
          <p class="petit" style="margin:0">Aucun paramètre : le laboratoire écrira le résultat en texte libre.</p>
        {/each}
        <div><button type="button" class="secondaire petit-bouton" onclick={ajouterParametre}>Ajouter un paramètre</button></div>
      </div>
    {:else}
      <p class="petit" style="margin:0">Un examen d'imagerie se rend par un compte rendu écrit et des images.</p>
    {/if}

    <div class="rangee" style="justify-content:flex-end">
      <button type="button" class="discret" onclick={() => (edite = null)}>Annuler</button>
      <button type="submit" disabled={envoi}>{envoi ? 'Enregistrement…' : 'Enregistrer'}</button>
    </div>
  </form>
{:else if examens}
  <div class="rangee" style="justify-content:space-between">
    <div class="onglets" role="tablist" style="border:0">
      <button type="button" role="tab" aria-selected={type === 'labo'} class:actif={type === 'labo'} onclick={() => (type = 'labo')}>Laboratoire</button>
      <button type="button" role="tab" aria-selected={type === 'imagerie'} class:actif={type === 'imagerie'} onclick={() => (type = 'imagerie')}>Imagerie</button>
    </div>
    <button onclick={() => ouvrir(null)}>Nouvel examen</button>
  </div>
  <div class="rangee">
    <input type="search" style="flex:1;min-width:12rem" aria-label="Chercher un examen" placeholder="Chercher : NFS, glycémie, écho…" bind:value={filtre} />
    <label class="case"><input type="checkbox" bind:checked={voirInactifs} /> Voir aussi les examens retirés</label>
  </div>
  {#each familles as [famille, liste] (famille)}
    <section class="pile" style="gap:0.5rem">
      <h2 class="etiquette">{famille || 'Sans famille'}</h2>
      <div class="tableau">
        <table class="catalogue">
          <thead><tr><th>Code</th><th>Examen</th>{#if type === 'labo'}<th>Valeurs normales</th>{/if}<th class="nombre prix">Prix</th><th class="action"></th></tr></thead>
          <tbody>
            {#each liste as e (e.id)}
              <tr>
                <td class="mono">{e.code}</td>
                <td>{e.libelle} {#if !e.actif}<span class="puce inactif">Retiré</span>{/if}</td>
                {#if type === 'labo'}
                  <td class="petit">
                    {#each e.parametres.slice(0, 3) as p (p.nom)}<div>{p.nom} : {normale(p)}</div>{/each}
                    {#if e.parametres.length > 3}<div>et {e.parametres.length - 3} autres</div>{/if}
                    {#if !e.parametres.length}Texte libre{/if}
                  </td>
                {/if}
                <td class="nombre">{e.prix ? montant(e.prix, monnaie) : 'À fixer'}</td>
                <td><button class="secondaire petit-bouton" onclick={() => ouvrir(e)}>Modifier</button></td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    </section>
  {:else}
    <p class="petit">Aucun examen ne correspond.</p>
  {/each}
{:else}
  <p>Chargement…</p>
{/if}
