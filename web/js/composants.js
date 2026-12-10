// composants.js — morceaux d'interface réutilisés par plusieurs pages.

import { esc, duree, ICONE_PLAY, ICONE_PAUSE, ICONE_COEUR, toast } from "./outils.js";
import { jouer, basculer, titreActuel, estEnLecture, surChangement } from "./lecteur.js";
import { estFavori, basculerFavori } from "./store.js";

// HTML d'une liste de titres.
export function listeTitres(titres) {
  if (!titres.length) return `<div class="vide"><strong>Aucun titre</strong>Essaie une autre recherche.</div>`;
  return `<div class="titres">${titres.map((t, i) => `
    <div class="titre ${t.extrait ? "" : "sans-extrait"}" data-i="${i}">
      <div class="num"><span>${i + 1}</span><button data-action="jouer" aria-label="Écouter ${esc(t.titre)}">${ICONE_PLAY}</button></div>
      <img src="${esc(t.pochette)}" alt="" loading="lazy">
      <div class="infos">
        <strong>${t.explicite ? '<span class="explicite" title="Paroles explicites">E</span>' : ""}${esc(t.titre)}</strong>
        <a href="#/artiste/${esc(t.artisteId)}">${esc(t.artiste)}</a>
      </div>
      <a class="album" href="#/album/${esc(t.albumId)}">${esc(t.album)}</a>
      <button class="btn-coeur ${estFavori(t.id) ? "aime" : ""}" data-action="favori" aria-label="Ajouter aux favoris">${ICONE_COEUR}</button>
      <span class="duree">${duree(t.duree)}</span>
      <button class="btn-play-petit" data-action="jouer" aria-label="Écouter ${esc(t.titre)}">${ICONE_PLAY}</button>
    </div>`).join("")}</div>`;
}

// Rend une liste cliquable : lecture, favoris, surbrillance du titre en cours.
// Renvoie une fonction de nettoyage (à appeler quand on quitte la page).
export function brancherListe(conteneur, titres) {
  conteneur.addEventListener("click", (e) => {
    const bouton = e.target.closest("button[data-action]");
    const ligne = e.target.closest(".titre");
    if (!ligne) return;
    const i = Number(ligne.dataset.i);
    const t = titres[i];

    if (bouton?.dataset.action === "favori") {
      const aime = basculerFavori(t);
      bouton.classList.toggle("aime", aime);
      toast(aime ? "Ajouté à tes favoris" : "Retiré de tes favoris");
      return;
    }
    // Clic sur un lien (artiste / album) : on laisse la navigation se faire.
    if (e.target.closest("a")) return;

    if (!t.extrait) { toast("Pas d'extrait disponible pour ce titre"); return; }
    if (titreActuel()?.id === t.id) basculer();
    else jouer(titres, i);
  });

  // Double-clic sur la ligne = lecture directe (comme une appli de musique).
  conteneur.addEventListener("dblclick", (e) => {
    const ligne = e.target.closest(".titre");
    if (ligne && !e.target.closest("a, button")) jouer(titres, Number(ligne.dataset.i));
  });

  const maj = (actuel, enLecture) => {
    conteneur.querySelectorAll(".titre").forEach((ligne) => {
      const t = titres[Number(ligne.dataset.i)];
      const enCours = actuel && t && t.id === actuel.id;
      ligne.classList.toggle("en-cours", !!enCours);
      ligne.querySelectorAll('[data-action="jouer"]').forEach((b) => {
        b.innerHTML = enCours && enLecture ? ICONE_PAUSE : ICONE_PLAY;
      });
    });
  };
  maj(titreActuel(), estEnLecture());
  return surChangement(maj);
}
