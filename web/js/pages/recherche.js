// Page principale : rechercher un son et le lancer.
// Sans recherche, on affiche les tendances par genre.

import * as api from "../api.js";
import { esc, nombreCourt, ICONE_PLAY } from "../outils.js";
import { listeTitres, brancherListe } from "../composants.js";
import { jouer } from "../lecteur.js";

let genresEnCache = null;
let genreChoisi = 0;

export function afficherRecherche(vue, texteInitial = "") {
  vue.innerHTML = `
    <section class="hero-recherche">
      <h1>Qu'est-ce qu'on <span class="degrade-texte">écoute</span> ?</h1>
      <p class="sous-titre">Cherche un titre, un artiste ou un album, puis lance l'extrait.</p>
      <form class="champ-recherche" role="search">
        <svg viewBox="0 0 24 24"><circle cx="11" cy="11" r="7"/><path d="m20 20-4-4"/></svg>
        <input type="search" id="q" placeholder="Daft Punk, Aya Nakamura, Bohemian Rhapsody…" autocomplete="off" aria-label="Rechercher" value="${esc(texteInitial)}">
      </form>
    </section>
    <div id="resultats"></div>`;

  const champ = vue.querySelector("#q");
  const zone = vue.querySelector("#resultats");
  let nettoyage = () => {};
  let numeroRequete = 0;
  let minuteur;

  // Affiche quelque chose dans la zone de résultats en débranchant l'ancien contenu.
  const remplacer = (html) => {
    nettoyage();
    nettoyage = () => {};
    zone.innerHTML = html;
  };

  async function lancer(texte) {
    const n = ++numeroRequete; // pour ignorer les réponses d'anciennes frappes
    history.replaceState(null, "", texte ? `#/recherche/${encodeURIComponent(texte)}` : "#/");
    if (!texte) return afficherTendances();

    remplacer(`<div class="chargement">Recherche de « ${esc(texte)} »…</div>`);
    try {
      const [artistes, titres] = await Promise.all([api.rechercherArtistes(texte), api.rechercherTitres(texte)]);
      if (n !== numeroRequete) return;
      remplacer(`
        ${artistes.length ? `<h2>Artistes</h2>
          <div class="artistes-ligne">${artistes.map((a) => `
            <a class="carte-artiste" href="#/artiste/${a.id}">
              <img src="${esc(a.photo)}" alt="" loading="lazy">
              <strong>${esc(a.nom)}</strong>
              <span>${nombreCourt(a.fans)} fans</span>
            </a>`).join("")}</div>` : ""}
        <h2>Titres</h2>
        <div id="liste"></div>`);
      const liste = zone.querySelector("#liste");
      liste.innerHTML = listeTitres(titres);
      nettoyage = brancherListe(liste, titres);
    } catch (err) {
      if (n === numeroRequete) remplacer(`<div class="erreur">${esc(err.message)}</div>`);
    }
  }

  async function afficherTendances() {
    const n = ++numeroRequete;
    remplacer(`<h2>Tendances</h2><div class="puces" id="genres"></div><div id="liste" style="margin-top:16px"><div class="chargement">Chargement des tendances…</div></div>`);
    try {
      genresEnCache ??= await api.genres();
      if (n !== numeroRequete) return;
      const puces = zone.querySelector("#genres");
      puces.innerHTML = genresEnCache
        .map((g) => `<button class="puce ${g.id === genreChoisi ? "active" : ""}" data-genre="${g.id}">${g.id === 0 ? "Tout" : esc(g.nom)}</button>`)
        .join("");
      puces.addEventListener("click", (e) => {
        const b = e.target.closest("[data-genre]");
        if (!b) return;
        genreChoisi = Number(b.dataset.genre);
        puces.querySelectorAll(".puce").forEach((p) => p.classList.toggle("active", p === b));
        chargerTop();
      });
      await chargerTop();
    } catch (err) {
      if (n === numeroRequete) remplacer(`<div class="erreur">${esc(err.message)}</div>`);
    }

    async function chargerTop() {
      const liste = zone.querySelector("#liste");
      liste.innerHTML = `<div class="chargement">Chargement…</div>`;
      const titres = await api.tendances(genreChoisi);
      if (n !== numeroRequete) return;
      nettoyage();
      liste.innerHTML = listeTitres(titres);
      nettoyage = brancherListe(liste, titres);
    }
  }

  champ.addEventListener("input", () => {
    clearTimeout(minuteur);
    minuteur = setTimeout(() => lancer(champ.value.trim()), 350);
  });
  vue.querySelector("form").addEventListener("submit", (e) => {
    e.preventDefault();
    clearTimeout(minuteur);
    lancer(champ.value.trim());
  });

  lancer(texteInitial.trim());
  if (!texteInitial) champ.focus();
  return () => { clearTimeout(minuteur); numeroRequete++; nettoyage(); };
}

// ------------------------------------------------------------ Page artiste

export async function afficherArtiste(vue, id) {
  vue.innerHTML = `<div class="chargement">Chargement de l'artiste…</div>`;
  let nettoyage = () => {};
  try {
    const a = await api.artiste(id);
    vue.innerHTML = `
      <a class="retour" href="javascript:history.back()">← Retour</a>
      <section class="entete-artiste">
        <img src="${esc(a.photoGrande || a.photo)}" alt="">
        <div>
          <p class="sous-titre">Artiste</p>
          <h1>${esc(a.nom)}</h1>
          <p class="sous-titre">${nombreCourt(a.fans)} fans · ${a.albums} albums</p>
          <button class="bouton" id="tout-jouer">${ICONE_PLAY} Écouter</button>
        </div>
      </section>
      <h2>Titres populaires</h2>
      <div id="liste"></div>`;
    const liste = vue.querySelector("#liste");
    liste.innerHTML = listeTitres(a.titres);
    nettoyage = brancherListe(liste, a.titres);
    vue.querySelector("#tout-jouer").addEventListener("click", () => jouer(a.titres, 0));
  } catch (err) {
    vue.innerHTML = `<div class="erreur">Artiste introuvable : ${esc(err.message)}</div>`;
  }
  return () => nettoyage();
}

// ------------------------------------------------------------ Page album

export async function afficherAlbum(vue, id) {
  vue.innerHTML = `<div class="chargement">Chargement de l'album…</div>`;
  let nettoyage = () => {};
  try {
    const a = await api.album(id);
    vue.innerHTML = `
      <a class="retour" href="javascript:history.back()">← Retour</a>
      <section class="entete-artiste">
        <img src="${esc(a.pochette)}" alt="" style="border-radius:14px">
        <div>
          <p class="sous-titre">Album${a.genre ? ` · ${esc(a.genre)}` : ""}</p>
          <h1>${esc(a.titre)}</h1>
          <p class="sous-titre"><a href="#/artiste/${a.artisteId}"><strong>${esc(a.artiste)}</strong></a> · ${esc((a.date || "").slice(0, 4))} · ${a.titres.length} titres</p>
          <button class="bouton" id="tout-jouer">${ICONE_PLAY} Écouter</button>
        </div>
      </section>
      <h2>Titres</h2>
      <div id="liste"></div>`;
    const liste = vue.querySelector("#liste");
    liste.innerHTML = listeTitres(a.titres);
    nettoyage = brancherListe(liste, a.titres);
    vue.querySelector("#tout-jouer").addEventListener("click", () => jouer(a.titres, 0));
  } catch (err) {
    vue.innerHTML = `<div class="erreur">Album introuvable : ${esc(err.message)}</div>`;
  }
  return () => nettoyage();
}
