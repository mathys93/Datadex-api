// lecteur.js — le lecteur audio en bas de l'écran.
// Il garde une file d'attente, joue les extraits de 30 s et enregistre
// chaque écoute dans l'historique (après 10 s de lecture).

import { ajouterEcoute, majDureeEcoute } from "./store.js";
import { genreAlbum } from "./api.js";
import { duree } from "./outils.js";

const SEUIL_ECOUTE = 10; // secondes jouées pour compter une écoute

const audio = new Audio();
audio.volume = Number(localStorage.getItem("dd_volume") ?? 0.8);

let file = [];
let index = -1;
let secondesJouees = 0;
let dejaCompte = false;
let derniereMesure = 0;
let ecouteEnCours = null; // date de l'écoute enregistrée pour le titre en cours
const abonnes = new Set();

const $ = (id) => document.getElementById(id);

export function titreActuel() {
  return file[index] || null;
}
export function estEnLecture() {
  return !audio.paused;
}

// Les pages s'abonnent pour mettre en surbrillance le titre en cours.
export function surChangement(fn) {
  abonnes.add(fn);
  return () => abonnes.delete(fn);
}
function prevenir() {
  for (const fn of abonnes) fn(titreActuel(), estEnLecture());
}

// Joue la liste `titres` à partir de la position `depart`.
export function jouer(titres, depart = 0) {
  file = titres.filter((t) => t.extrait);
  if (!file.length) return false;
  const cible = titres[depart];
  index = Math.max(0, file.findIndex((t) => t.id === cible?.id));
  charger();
  return true;
}

// Bouton lecture/pause, ou relancer un titre déjà chargé.
export function basculer() {
  if (!titreActuel()) return;
  audio.paused ? audio.play().catch(() => {}) : audio.pause();
}

export function suivant() {
  if (!file.length) return;
  index = (index + 1) % file.length;
  charger();
}

export function precedent() {
  if (!file.length) return;
  if (audio.currentTime > 3) { audio.currentTime = 0; return; }
  index = (index - 1 + file.length) % file.length;
  charger();
}

// Enregistre le temps réellement écouté du titre qu'on quitte.
function finaliserEcoute() {
  if (ecouteEnCours) majDureeEcoute(ecouteEnCours, secondesJouees);
  ecouteEnCours = null;
}

function charger() {
  finaliserEcoute();
  const t = titreActuel();
  secondesJouees = 0;
  dejaCompte = false;
  derniereMesure = 0;
  audio.src = t.extrait;
  audio.play().catch(() => {});

  $("lecteur").hidden = false;
  $("lecteur-pochette").src = t.pochette;
  $("lecteur-nom").textContent = t.titre;
  $("lecteur-artiste").textContent = t.artiste;
  $("lecteur-artiste").href = t.artisteId ? `#/artiste/${t.artisteId}` : "#/";
  document.title = `${t.titre} · ${t.artiste} — Datadex`;
  prevenir();
}

async function compterEcoute() {
  if (dejaCompte) return;
  dejaCompte = true;
  const t = titreActuel();
  const genre = await genreAlbum(t.albumId);
  ecouteEnCours = ajouterEcoute(t, secondesJouees, genre);
}

function remplir(input) {
  const max = Number(input.max) || 1;
  input.style.setProperty("--rempli", `${(Number(input.value) / max) * 100}%`);
}

// ------------------------------------------------------------ Branchements

export function initialiserLecteur() {
  const progression = $("progression");
  const volume = $("volume");
  volume.value = audio.volume;
  remplir(volume);

  $("btn-lecture").addEventListener("click", basculer);
  $("btn-suiv").addEventListener("click", suivant);
  $("btn-prec").addEventListener("click", precedent);

  progression.addEventListener("input", () => {
    audio.currentTime = Number(progression.value);
    remplir(progression);
  });
  volume.addEventListener("input", () => {
    audio.volume = Number(volume.value);
    localStorage.setItem("dd_volume", volume.value);
    remplir(volume);
  });

  audio.addEventListener("timeupdate", () => {
    // On additionne le temps réellement écouté (sans compter les sauts).
    const ecart = audio.currentTime - derniereMesure;
    if (ecart > 0 && ecart < 1.5) secondesJouees += ecart;
    derniereMesure = audio.currentTime;
    if (secondesJouees >= SEUIL_ECOUTE) compterEcoute();

    progression.max = audio.duration || 30;
    progression.value = audio.currentTime;
    remplir(progression);
    $("temps-actuel").textContent = duree(audio.currentTime);
    $("temps-total").textContent = duree(audio.duration || 30);
  });

  const majBouton = () => {
    $("btn-lecture").classList.toggle("lecture-en-cours", !audio.paused);
    $("btn-lecture").setAttribute("aria-label", audio.paused ? "Lecture" : "Pause");
    prevenir();
  };
  audio.addEventListener("play", majBouton);
  audio.addEventListener("pause", majBouton);
  audio.addEventListener("pause", () => { if (ecouteEnCours) majDureeEcoute(ecouteEnCours, secondesJouees); });
  window.addEventListener("pagehide", finaliserEcoute);
  audio.addEventListener("ended", async () => {
    await compterEcoute();
    suivant();
  });

  // Barre d'espace = lecture / pause (sauf quand on écrit dans un champ).
  document.addEventListener("keydown", (e) => {
    if (e.code === "Space" && !["INPUT", "TEXTAREA", "BUTTON"].includes(document.activeElement.tagName)) {
      e.preventDefault();
      basculer();
    }
  });
}
