<script>
  import { onMount } from 'svelte';
  import { api, montant } from '../lib/api.js';
  import BarresJour from '../lib/BarresJour.svelte';

  // Tableau de bord du directeur : les chiffres d'un mois, sans aucun nom
  // de patient. Le mois en cours montre aussi la journée.
  let { onSessionPerdue } = $props();

  let t = $state(null);
  let groupe = $state(null); // chiffres des sites du groupe (multi-sites)
  let erreur = $state('');
  let chargement = $state(false);

  const ceMois = () => {
    const d = new Date();
    return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}`;
  };
  const nombre = new Intl.NumberFormat('fr-FR');
  const compact = new Intl.NumberFormat('fr-FR', { notation: 'compact', maximumFractionDigits: 1 });

  async function charger(mois = '') {
    chargement = true;
    erreur = '';
    try {
      const [tableau, g] = await Promise.all([
        api.statistiques(mois),
        // Sans groupe (ou serveur plus ancien), la section ne s'affiche pas.
        api.statistiquesGroupe(mois).catch(() => null),
      ]);
      t = tableau;
      groupe = g?.groupe ? g : null;
    } catch (e) {
      if (e.statut === 401) onSessionPerdue(e.message);
      else erreur = e.message;
    } finally {
      chargement = false;
    }
  }
  onMount(() => charger());

  function decaler(n) {
    const [a, m] = t.mois.split('-').map(Number);
    const d = new Date(a, m - 1 + n, 1);
    charger(`${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}`);
  }

  let libelleMois = $derived(
    t ? new Date(t.mois + '-15T12:00:00').toLocaleDateString('fr-FR', { month: 'long', year: 'numeric' }) : '',
  );
  let joursDuMois = $derived.by(() => {
    if (!t) return 31;
    const [a, m] = t.mois.split('-').map(Number);
    return new Date(a, m, 0).getDate();
  });
  let argent = $derived((n) => montant(n, t?.monnaie));
  let maxDiag = $derived(Math.max(1, ...(t?.diagnostics ?? []).map((d) => d.nombre)));
  let maxMedecin = $derived(Math.max(1, ...(t?.consultations.parMedecin ?? []).map((d) => d.nombre)));
  let maxSource = $derived(Math.max(1, ...(t?.recettes.parSource ?? []).map((s) => s.montant)));

  // Date de la dernière copie reçue d'un autre site.
  function copieDu(s) {
    if (!s.copieDu) return '—';
    const d = new Date(s.copieDu);
    return d.toLocaleDateString('fr-FR', { day: 'numeric', month: 'short' }) + ' ' +
      d.toLocaleTimeString('fr-FR', { hour: '2-digit', minute: '2-digit' });
  }
  const argentDe = (n, monnaie) => (monnaie ? montant(n, monnaie) : '—');

  // Écart avec le mois précédent, en mots.
  function ecart(n, avant, unite = (v) => nombre.format(v)) {
    if (!avant) return n ? 'Rien le mois précédent' : '';
    return `${unite(avant)} le mois précédent`;
  }
</script>

{#if erreur}
  <p class="alerte">{erreur}</p>
{/if}

{#if t}
  <div class="barre-mois">
    <button class="discret fleche" onclick={() => decaler(-1)} aria-label="Mois précédent">‹</button>
    <h2 class="mois">{libelleMois}</h2>
    <button class="discret fleche" onclick={() => decaler(1)} disabled={t.enCours} aria-label="Mois suivant">›</button>
    {#if !t.enCours}<button class="discret petit-bouton" onclick={() => charger(ceMois())}>Ce mois-ci</button>{/if}
    {#if chargement}<span class="petit">Chargement…</span>{/if}
  </div>

  {#if groupe}
    <section class="carte pile" aria-labelledby="titre-groupe">
      <h2 id="titre-groupe">Les sites du groupe {groupe.groupe}</h2>
      <p class="petit sous-titre">
        Chiffres de {libelleMois} pour chaque site, sans aucun nom de patient. Les autres sites sont vus tels
        qu'à leur dernière copie reçue par le serveur en ligne.
      </p>
      <div class="tableau">
        <table class="groupe">
          <thead>
            <tr>
              <th>Site</th>
              <th class="nombre">Consultations</th>
              <th class="nombre">Patients reçus</th>
              <th class="nombre">Nouvelles fiches</th>
              <th class="nombre">Occupation</th>
              <th class="nombre">Encaissé</th>
              <th class="nombre">Reste à payer</th>
            </tr>
          </thead>
          <tbody>
            {#each groupe.sites as s (s.code)}
              {@const c = s.chiffres}
              <tr class:ici={s.ici}>
                <td>
                  {s.nom}{#if s.marque}&nbsp;<span class="puce mono">{s.marque}</span>{/if}
                  <span class="petit date-copie">{s.ici ? 'Ce site, chiffres du moment' : s.copieDu ? `Copie du ${copieDu(s)}` : 'Aucune copie reçue'}</span>
                </td>
                {#if c}
                  <td class="nombre mono">{nombre.format(c.consultations)}</td>
                  <td class="nombre mono">{nombre.format(c.passages)}</td>
                  <td class="nombre mono">{nombre.format(c.nouveaux)}</td>
                  <td class="nombre mono">{c.litsActifs ? `${c.tauxLits} %` : '—'}</td>
                  <td class="nombre mono">{argentDe(c.encaisse, c.monnaie)}</td>
                  <td class="nombre mono">{argentDe(c.resteAPayer, c.monnaie)}</td>
                {:else}
                  <td colspan="6" class="petit">Pas encore reçus pour ce mois</td>
                {/if}
              </tr>
            {/each}
          </tbody>
          <tfoot>
            <tr>
              <th scope="row">Total du groupe</th>
              <td class="nombre mono">{nombre.format(groupe.total.consultations)}</td>
              <td class="nombre mono">{nombre.format(groupe.total.passages)}</td>
              <td class="nombre mono">{nombre.format(groupe.total.nouveaux)}</td>
              <td class="nombre mono">{groupe.total.litsActifs ? `${groupe.total.tauxLits} %` : '—'}</td>
              <td class="nombre mono">{argentDe(groupe.total.encaisse, groupe.total.monnaie)}</td>
              <td class="nombre mono">{argentDe(groupe.total.resteAPayer, groupe.total.monnaie)}</td>
            </tr>
          </tfoot>
        </table>
      </div>
      {#if !groupe.total.monnaie && groupe.sites.some((s) => s.chiffres)}
        <p class="petit">Les sites ne comptent pas dans la même monnaie : les montants ne sont pas additionnés.</p>
      {/if}
    </section>
  {/if}

  {#if t.enCours}
    <section class="pile stat-section" aria-labelledby="titre-jour">
      <h2 id="titre-jour">Aujourd'hui</h2>
      <div class="compteurs">
        <div class="compteur vif vif-consultations"><span class="titre">Consultations</span><span class="chiffre">{t.aujourdhui.consultations}</span></div>
        <div class="compteur vif vif-patients"><span class="titre">Patients reçus à l'accueil</span><span class="chiffre">{t.aujourdhui.patients}</span></div>
        <div class="compteur vif vif-encaisse"><span class="titre">Encaissé</span><span class="chiffre montant-stat">{argent(t.aujourdhui.encaisse)}</span></div>
        <div class="compteur vif vif-lits">
          <span class="titre">Lits occupés</span>
          <span class="chiffre">{t.lits.occupes} <small>/ {t.lits.actifs}</small></span>
          <span class="petit">{t.lits.actifs ? `${t.lits.taux} % d'occupation` : 'Aucun lit paramétré'}</span>
        </div>
      </div>
    </section>
  {/if}

  <section class="pile stat-section" aria-labelledby="titre-activite">
    <h2 id="titre-activite">Activité du mois</h2>
    <div class="compteurs">
      <div class="compteur vif vif-consultations">
        <span class="titre">Consultations</span><span class="chiffre">{nombre.format(t.consultations.total)}</span>
        <span class="petit">{ecart(t.consultations.total, t.consultations.moisPrecedent)}</span>
      </div>
      <div class="compteur vif vif-patients">
        <span class="titre">Patients reçus</span><span class="chiffre">{nombre.format(t.patients.passages)}</span>
        <span class="petit">dont {nombre.format(t.patients.nouveaux)} nouvelle{t.patients.nouveaux > 1 ? 's' : ''} fiche{t.patients.nouveaux > 1 ? 's' : ''}</span>
      </div>
      <div class="compteur vif vif-encaisse">
        <span class="titre">Encaissé</span><span class="chiffre montant-stat">{argent(t.recettes.encaisse)}</span>
        <span class="petit">{ecart(t.recettes.encaisse, t.recettes.moisPrecedent, argent)}</span>
      </div>
      <div class="compteur vif vif-lits">
        <span class="titre">Occupation des lits</span><span class="chiffre">{t.lits.tauxMois} %</span>
        <span class="petit">en moyenne sur le mois</span>
      </div>
    </div>

    <div class="deux-graphes">
      <div class="carte pile graphe">
        <h3>Consultations par jour</h3>
        <BarresJour points={t.consultations.parJour} titre="Consultations par jour" {joursDuMois} />
      </div>
      <div class="carte pile graphe">
        <h3>Encaissé par jour</h3>
        <BarresJour points={t.recettes.parJour} titre="Encaissé par jour" formater={argent} axe={(v) => compact.format(v)} {joursDuMois} />
      </div>
    </div>
  </section>

  <div class="deux-graphes">
    <section class="carte pile" aria-labelledby="titre-diag">
      <h2 id="titre-diag">Principaux diagnostics</h2>
      <p class="petit sous-titre">Diagnostic principal des consultations du mois.</p>
      {#if t.diagnostics.length}
        <ol class="classement">
          {#each t.diagnostics as d (d.code + d.libelle)}
            <li>
              <span class="libelle">{#if d.code}<span class="code-cim mono">{d.code}</span>{/if}{d.libelle}</span>
              <span class="jauge"><span style="width:{(d.nombre / maxDiag) * 100}%"></span></span>
              <span class="nombre mono">{d.nombre}</span>
            </li>
          {/each}
        </ol>
      {:else}
        <p class="vide">Aucun diagnostic ce mois-ci.</p>
      {/if}
    </section>

    <section class="carte pile" aria-labelledby="titre-medecins">
      <h2 id="titre-medecins">Consultations par médecin</h2>
      {#if t.consultations.parMedecin.length}
        <ol class="classement">
          {#each t.consultations.parMedecin as m (m.libelle)}
            <li>
              <span class="libelle">{m.libelle}</span>
              <span class="jauge"><span style="width:{(m.nombre / maxMedecin) * 100}%"></span></span>
              <span class="nombre mono">{m.nombre}</span>
            </li>
          {/each}
        </ol>
      {:else}
        <p class="vide">Aucune consultation ce mois-ci.</p>
      {/if}
    </section>
  </div>

  <div class="deux-graphes">
    <section class="carte pile" aria-labelledby="titre-recettes">
      <h2 id="titre-recettes">Facturation du mois</h2>
      {#if t.recettes.parSource.length}
        <ol class="classement">
          {#each t.recettes.parSource as s (s.source)}
            <li>
              <span class="libelle">{s.libelle}</span>
              <span class="jauge"><span style="width:{(s.montant / maxSource) * 100}%"></span></span>
              <span class="nombre mono">{argent(s.montant)}</span>
            </li>
          {/each}
        </ol>
      {:else}
        <p class="vide">Aucune facture ce mois-ci.</p>
      {/if}
      <dl class="totaux-stat">
        <div><dt>Remises accordées</dt><dd class="mono">{argent(t.recettes.remises)}</dd></div>
        <div><dt>Total facturé, remises déduites</dt><dd class="mono">{argent(t.recettes.facture)}</dd></div>
        <div><dt>Dont part des organismes</dt><dd class="mono">{argent(t.recettes.partOrganismes)}</dd></div>
        <div class="reste"><dt>Reste à payer par les patients <span class="petit">(toutes factures ouvertes)</span></dt><dd class="mono">{argent(t.recettes.resteAPayer)}</dd></div>
      </dl>
    </section>

    <section class="carte pile" aria-labelledby="titre-lits">
      <h2 id="titre-lits">Hospitalisation</h2>
      <dl class="totaux-stat">
        <div><dt>Admissions du mois</dt><dd class="mono">{t.lits.admissions}</dd></div>
        <div><dt>Sorties du mois</dt><dd class="mono">{t.lits.sorties}</dd></div>
        <div>
          <dt>Durée moyenne d'un séjour</dt>
          <dd class="mono">{t.lits.sorties ? `${String(t.lits.dureeMoyenne).replace('.', ',')} j` : '—'}</dd>
        </div>
      </dl>
      {#if t.lits.parService.length}
        <h3>Lits occupés aujourd'hui</h3>
        <ol class="classement">
          {#each t.lits.parService as s (s.nom)}
            <li>
              <span class="libelle">{s.nom}</span>
              <span class="jauge"><span style="width:{s.lits ? (s.occupes / s.lits) * 100 : 0}%"></span></span>
              <span class="nombre mono">{s.occupes} / {s.lits}</span>
            </li>
          {/each}
        </ol>
      {:else}
        <p class="vide">Aucun lit n'est paramétré.</p>
      {/if}
    </section>
  </div>

  <section class="carte pile" aria-labelledby="titre-stock">
    <h2 id="titre-stock">Médicaments à commander</h2>
    <p class="petit sous-titre">État du stock aujourd'hui, quel que soit le mois choisi.</p>
    {#if t.stock.ruptures.length}
      <div class="tableau">
        <table>
          <thead><tr><th>Médicament</th><th class="nombre">En stock</th><th class="nombre">Stock de sécurité</th><th>État</th></tr></thead>
          <tbody>
            {#each t.stock.ruptures as a (a.produitId)}
              <tr>
                <td>{a.produit}</td>
                <td class="nombre">{nombre.format(a.stock)} {a.unite}</td>
                <td class="nombre">{nombre.format(a.seuil)}</td>
                <td>
                  {#if a.type === 'rupture'}<span class="puce etat-rupture">Rupture</span>{:else}<span class="puce etat-bas">Stock bas</span>{/if}
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    {:else}
      <p class="succes">Aucun médicament en rupture ni sous son stock de sécurité.</p>
    {/if}
    {#if t.stock.perimes || t.stock.peremptionProche}
      <p class="info">
        {#if t.stock.perimes}{t.stock.perimes} lot{t.stock.perimes > 1 ? 's' : ''} périmé{t.stock.perimes > 1 ? 's' : ''} à retirer.{/if}
        {#if t.stock.peremptionProche}{t.stock.peremptionProche} lot{t.stock.peremptionProche > 1 ? 's' : ''} périme{t.stock.peremptionProche > 1 ? 'nt' : ''} dans les 90 jours.{/if}
        Le pharmacien les voit dans son module.
      </p>
    {/if}
  </section>
{:else if !erreur}
  <p>Chargement…</p>
{/if}

<style>
  .groupe tr.ici td { background: var(--surface, #f5f8fa); }
  .groupe tfoot th,
  .groupe tfoot td { border-top: 2px solid var(--trait, #cbd8e0); font-weight: 500; }
  .groupe td:first-child { white-space: nowrap; }
  .date-copie { display: block; }
</style>
