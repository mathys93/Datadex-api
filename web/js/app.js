// app.js — point d'entrée : choisit la page à afficher selon l'adresse (#/...).
//
//   #/                    → recherche + tendances
//   #/recherche/<texte>   → résultats d'une recherche
//   #/artiste/<id>        → page d'un artiste
//   #/album/<id>          → page d'un album
//   #/communaute          → trouver des gens qui ont les mêmes goûts
//   #/recap               → le recap de la semaine
//   #/favoris             → les titres aimés
//
// On reste toujours sur la même page HTML : c'est ce qui permet à la musique
// de continuer pendant qu'on navigue.

import { initialiserLecteur } from "./lecteur.js";
import { afficherRecherche, afficherArtiste, afficherAlbum } from "./pages/recherche.js";
import { afficherCommunaute } from "./pages/communaute.js";
import { afficherRecap } from "./pages/recap.js";
import { listeTitres, brancherListe } from "./composants.js";
import { favoris } from "./store.js";
import { ICONE_PLAY } from "./outils.js";
import { jouer } from "./lecteur.js";

const vue = document.getElementById("vue");
let nettoyerPage = () => {};

function afficherFavoris(conteneur) {
  const titres = favoris();
  conteneur.innerHTML = `
    <h1>Tes <span class="degrade-texte">favoris</span></h1>
    <p class="sous-titre">${titres.length} titre${titres.length > 1 ? "s" : ""} aimé${titres.length > 1 ? "s" : ""}.</p>
    ${titres.length ? `<p style="margin-top:18px"><button class="bouton" id="tout-jouer">${ICONE_PLAY} Tout écouter</button></p>` : ""}
    <h2></h2>
    <div id="liste"></div>`;
  const liste = conteneur.querySelector("#liste");
  if (!titres.length) {
    liste.innerHTML = `<div class="vide"><strong>Aucun favori</strong>Clique sur le cœur à côté d'un titre pour le retrouver ici.<br><a class="bouton" href="#/">Rechercher un son</a></div>`;
    return;
  }
  liste.innerHTML = listeTitres(titres);
  conteneur.querySelector("#tout-jouer").addEventListener("click", () => jouer(titres, 0));
  return brancherListe(liste, titres);
}

async function router() {
  nettoyerPage();
  nettoyerPage = () => {};

  const [, page = "", param = ""] = location.hash.replace(/^#/, "").split("/");
  const valeur = decodeURIComponent(param);

  // Chaque page dessine dans son propre conteneur : si l'on change de page
  // avant la fin d'un chargement, l'ancienne page écrit dans un conteneur
  // retiré de l'écran et ne gêne pas la nouvelle.
  const conteneur = document.createElement("div");
  vue.replaceChildren(conteneur);

  const route = { "": "recherche", recherche: "recherche", artiste: "recherche", album: "recherche" }[page] ?? page;
  document.querySelectorAll(".nav-lien").forEach((a) => a.classList.toggle("actif", a.dataset.route === route));
  window.scrollTo(0, 0);

  let nettoyage;
  switch (page) {
    case "":
    case "recherche": nettoyage = afficherRecherche(conteneur, valeur); break;
    case "artiste": nettoyage = afficherArtiste(conteneur, valeur); break;
    case "album": nettoyage = afficherAlbum(conteneur, valeur); break;
    case "communaute": nettoyage = afficherCommunaute(conteneur); break;
    case "recap": nettoyage = afficherRecap(conteneur); break;
    case "favoris": nettoyage = afficherFavoris(conteneur); break;
    default:
      conteneur.innerHTML = `<div class="vide"><strong>Page introuvable</strong><a class="bouton" href="#/">Retour à l'accueil</a></div>`;
  }

  // Les pages qui chargent des données renvoient une promesse.
  const estActuelle = () => conteneur.isConnected;
  if (nettoyage instanceof Promise) {
    nettoyerPage = () => {};
    const fn = await nettoyage;
    if (estActuelle()) nettoyerPage = fn || (() => {});
    else fn?.();
  } else {
    nettoyerPage = nettoyage || (() => {});
  }
}

initialiserLecteur();
window.addEventListener("hashchange", router);
router();
