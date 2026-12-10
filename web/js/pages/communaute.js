// Page Communauté : trouver des gens qui écoutent la même musique.
//
// Il n'y a pas encore de comptes sur le serveur : les profils ci-dessous sont
// des profils de démonstration. Le calcul de compatibilité, lui, est le vrai :
// il suffira de remplacer PROFILS par la liste envoyée par le serveur Go.

import * as api from "../api.js";
import { esc, degradeAvatar, initiales, ICONE_PLAY, toast } from "../outils.js";
import { profilGouts, pseudo, changerPseudo } from "../store.js";
import { jouer } from "../lecteur.js";

const PROFILS = [
  { nom: "Inès", ville: "Lyon", genres: { "Rap/Hip Hop": .55, "R&B": .3, "Pop": .15 }, artistes: ["Tiakola", "Aya Nakamura", "SDM", "Ninho", "Tayc"], son: "Tiakola Mélo" },
  { nom: "Hugo", ville: "Nantes", genres: { "Electro": .5, "Dance": .3, "Alternative": .2 }, artistes: ["Daft Punk", "Justice", "Fred again..", "Kavinsky", "Polo & Pan"], son: "Justice Genesis" },
  { nom: "Maya", ville: "Marseille", genres: { "Pop": .5, "Dance": .25, "R&B": .25 }, artistes: ["Dua Lipa", "Taylor Swift", "The Weeknd", "Angèle", "Doja Cat"], son: "Dua Lipa Houdini" },
  { nom: "Théo", ville: "Lille", genres: { "Rock": .6, "Metal": .25, "Alternative": .15 }, artistes: ["Arctic Monkeys", "Gojira", "Nirvana", "Queen", "Muse"], son: "Arctic Monkeys Do I Wanna Know" },
  { nom: "Awa", ville: "Paris", genres: { "Musique africaine": .45, "Rap/Hip Hop": .3, "Dance": .25 }, artistes: ["Burna Boy", "Wizkid", "Fally Ipupa", "Tems", "Asake"], son: "Burna Boy Last Last" },
  { nom: "Lucas", ville: "Bordeaux", genres: { "Rap/Hip Hop": .7, "Electro": .15, "Pop": .15 }, artistes: ["PNL", "Jul", "Gazo", "Damso", "Travis Scott"], son: "PNL Au DD" },
  { nom: "Chloé", ville: "Toulouse", genres: { "Chanson française": .5, "Pop": .3, "Alternative": .2 }, artistes: ["Stromae", "Angèle", "Zaho de Sagazan", "Clara Luciani", "Orelsan"], son: "Zaho de Sagazan La symphonie des éclairs" },
  { nom: "Yanis", ville: "Strasbourg", genres: { "Jazz": .4, "Soul & Funk": .35, "R&B": .25 }, artistes: ["Kendrick Lamar", "Anderson .Paak", "Erykah Badu", "Thundercat", "Daft Punk"], son: "Anderson .Paak Come Down" },
  { nom: "Sofia", ville: "Nice", genres: { "Latino": .55, "Pop": .25, "Dance": .2 }, artistes: ["Bad Bunny", "Rosalía", "Karol G", "Shakira", "Dua Lipa"], son: "Rosalía Despechá" },
];

// Similarité cosinus entre deux profils de genres (0 = rien en commun, 1 = identiques).
function similariteGenres(a, b) {
  let produit = 0, na = 0, nb = 0;
  for (const k of new Set([...Object.keys(a), ...Object.keys(b)])) {
    const x = a[k] || 0, y = b[k] || 0;
    produit += x * y; na += x * x; nb += y * y;
  }
  return na && nb ? produit / Math.sqrt(na * nb) : 0;
}

function compatibilite(moi, autre) {
  const mesArtistes = new Set(moi.artistes.slice(0, 30).map((n) => n.toLowerCase()));
  const communs = autre.artistes.filter((n) => mesArtistes.has(n.toLowerCase()));
  const genresCommuns = Object.keys(autre.genres).filter((g) => moi.genres[g]);
  const score = 0.65 * similariteGenres(moi.genres, autre.genres) + 0.35 * Math.min(1, communs.length / 3);
  return { score: Math.round(score * 100), communs, genresCommuns };
}

export function afficherCommunaute(vue) {
  const moi = profilGouts();
  const aDesEcoutes = moi.stats.ecoutes > 0;
  let tri = "compat";

  vue.innerHTML = `
    <h1>Ta <span class="degrade-texte">tribu</span> musicale</h1>
    <p class="sous-titre">Des gens qui écoutent la même musique que toi, classés par compatibilité.</p>

    <section class="bandeau-profil">
      <div class="avatar" style="background:${degradeAvatar(pseudo())}">${esc(initiales(pseudo()))}</div>
      <div class="ton-style">
        <strong>Ton style</strong>
        ${aDesEcoutes
          ? `<p>D'après tes ${moi.stats.ecoutes} écoutes</p>
             <div class="etiquettes">${moi.stats.genres.slice(0, 4).map((g) => `<span class="etiquette commun">${esc(g.nom)}</span>`).join("")}
             ${moi.stats.artistes.slice(0, 3).map((a) => `<span class="etiquette">${esc(a.nom)}</span>`).join("")}</div>`
          : `<p>Écoute quelques sons pour qu'on découvre ton style. En attendant, voici toute la communauté.</p>`}
      </div>
      <form class="champ-pseudo">
        <input id="pseudo" value="${esc(pseudo())}" aria-label="Ton pseudo" maxlength="24">
        <button class="bouton secondaire">Changer</button>
      </form>
    </section>

    <div class="puces" style="margin-top:24px" id="tris">
      <button class="puce active" data-tri="compat">Les plus compatibles</button>
      <button class="puce" data-tri="artistes">Mêmes artistes</button>
      <button class="puce" data-tri="style">Même style</button>
    </div>
    <p class="note-demo">Profils de démonstration — ils seront remplacés par les vrais membres quand le serveur gérera les comptes.</p>
    <h2 id="titre-liste">Compatibles avec toi</h2>
    <div class="grille-profils" id="profils"></div>`;

  const grille = vue.querySelector("#profils");

  function dessiner() {
    let liste = PROFILS.map((p) => ({ ...p, ...compatibilite(moi, p) }));
    if (tri === "artistes") liste = liste.filter((p) => p.communs.length).sort((a, b) => b.communs.length - a.communs.length || b.score - a.score);
    else if (tri === "style") liste = liste.filter((p) => p.genresCommuns.length).sort((a, b) => similariteGenres(moi.genres, b.genres) - similariteGenres(moi.genres, a.genres));
    else liste.sort((a, b) => b.score - a.score);

    vue.querySelector("#titre-liste").textContent =
      { compat: "Compatibles avec toi", artistes: "Ils écoutent les mêmes artistes", style: "Ils ont le même style" }[tri];

    if (!liste.length) {
      grille.innerHTML = `<div class="vide" style="grid-column:1/-1"><strong>Personne pour l'instant</strong>${aDesEcoutes ? "Écoute d'autres artistes pour élargir ta tribu." : "Lance quelques sons depuis la recherche !"}</div>`;
      return;
    }

    grille.innerHTML = liste.map((p, i) => `
      <article class="carte-profil">
        <div class="haut">
          <div class="avatar" style="background:${degradeAvatar(p.nom)}">${esc(initiales(p.nom))}</div>
          <div><strong>${esc(p.nom)}</strong><div class="ville">${esc(p.ville)}</div></div>
          ${aDesEcoutes ? `<div class="compat"><strong>${p.score}%</strong><span>compatible</span></div>` : ""}
        </div>
        ${aDesEcoutes ? `<div class="jauge" role="img" aria-label="${p.score}% de compatibilité"><div style="width:${p.score}%"></div></div>` : ""}
        <div>
          <h4>${p.communs.length ? "Artistes en commun" : "Écoute surtout"}</h4>
          <div class="etiquettes">${(p.communs.length ? p.communs : p.artistes.slice(0, 3)).map((a) => `<span class="etiquette ${p.communs.length ? "commun" : ""}">${esc(a)}</span>`).join("")}</div>
        </div>
        <div>
          <h4>Style</h4>
          <div class="etiquettes">${Object.keys(p.genres).map((g) => `<span class="etiquette ${moi.genres[g] ? "commun" : ""}">${esc(g)}</span>`).join("")}</div>
        </div>
        <button class="son-du-moment" data-i="${i}">
          <span class="btn-play-petit">${ICONE_PLAY}</span>
          <span>Son du moment de ${esc(p.nom)}</span>
        </button>
      </article>`).join("");

    grille.querySelectorAll(".son-du-moment").forEach((b) => {
      b.addEventListener("click", async () => {
        const p = liste[Number(b.dataset.i)];
        try {
          const titres = await api.rechercherTitres(p.son, 5);
          if (!jouer(titres, 0)) toast("Aucun extrait trouvé");
        } catch (err) {
          toast(err.message);
        }
      });
    });
  }

  vue.querySelector("#tris").addEventListener("click", (e) => {
    const b = e.target.closest("[data-tri]");
    if (!b) return;
    tri = b.dataset.tri;
    vue.querySelectorAll("#tris .puce").forEach((p) => p.classList.toggle("active", p === b));
    dessiner();
  });

  vue.querySelector(".champ-pseudo").addEventListener("submit", (e) => {
    e.preventDefault();
    changerPseudo(vue.querySelector("#pseudo").value);
    const av = vue.querySelector(".bandeau-profil .avatar");
    av.textContent = initiales(pseudo());
    av.style.background = degradeAvatar(pseudo());
    toast(`C'est noté, ${pseudo()} !`);
  });

  dessiner();
}
