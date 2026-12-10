// store.js — la mémoire du site, rangée dans le navigateur (localStorage).
//   - l'historique d'écoute (sert au recap et à la communauté) ;
//   - les favoris ;
//   - le pseudo.
// Plus tard, ces données pourront être envoyées au serveur Go.

const CLE_HISTO = "dd_historique";
const CLE_FAVORIS = "dd_favoris";
const CLE_PSEUDO = "dd_pseudo";

const lire = (cle, defaut) => {
  try { return JSON.parse(localStorage.getItem(cle)) ?? defaut; } catch { return defaut; }
};
const ecrire = (cle, valeur) => localStorage.setItem(cle, JSON.stringify(valeur));

// ---------------------------------------------------------------- Historique

export function historique() {
  return lire(CLE_HISTO, []);
}

export function ajouterEcoute(titre, secondes, genre, date = new Date()) {
  const h = historique();
  h.push({
    id: titre.id, titre: titre.titre, artiste: titre.artiste, artisteId: titre.artisteId,
    artistePhoto: titre.artistePhoto || null, album: titre.album, albumId: titre.albumId,
    pochette: titre.pochette, pochetteGrande: titre.pochetteGrande, extrait: titre.extrait,
    duree: titre.duree, explicite: titre.explicite,
    genre: genre || "Autre", secondes: Math.round(secondes), date: date.toISOString(),
  });
  ecrire(CLE_HISTO, h.slice(-5000)); // on garde les 5000 dernières écoutes
  return h[h.length - 1].date; // sert d'identifiant pour mettre à jour la durée
}

// Met à jour la durée réellement écoutée d'une écoute déjà enregistrée.
export function majDureeEcoute(date, secondes) {
  const h = historique();
  const e = h.findLast((x) => x.date === date);
  if (!e || secondes <= e.secondes) return;
  e.secondes = Math.round(secondes);
  ecrire(CLE_HISTO, h);
}

export function remplacerHistorique(liste) {
  ecrire(CLE_HISTO, liste);
}

export function effacerHistorique() {
  localStorage.removeItem(CLE_HISTO);
}

// ---------------------------------------------------------------- Favoris

export function favoris() {
  return lire(CLE_FAVORIS, []);
}

export function estFavori(id) {
  return favoris().some((t) => t.id === id);
}

// Ajoute ou retire ; renvoie true si le titre est maintenant en favori.
export function basculerFavori(titre) {
  const f = favoris();
  const i = f.findIndex((t) => t.id === titre.id);
  if (i >= 0) f.splice(i, 1);
  else f.unshift(titre);
  ecrire(CLE_FAVORIS, f);
  return i < 0;
}

// ---------------------------------------------------------------- Pseudo

export function pseudo() {
  return localStorage.getItem(CLE_PSEUDO) || "Toi";
}
export function changerPseudo(nom) {
  localStorage.setItem(CLE_PSEUDO, nom.trim().slice(0, 24) || "Toi");
}

// ---------------------------------------------------------------- Semaines

// Lundi 00:00 de la semaine qui contient `date`.
export function debutSemaine(date = new Date()) {
  const d = new Date(date);
  d.setHours(0, 0, 0, 0);
  const jour = (d.getDay() + 6) % 7; // lundi = 0 … dimanche = 6
  d.setDate(d.getDate() - jour);
  return d;
}

// Écoutes de la semaine `decalage` (0 = cette semaine, -1 = la précédente…).
export function ecoutesSemaine(decalage = 0) {
  const debut = debutSemaine();
  debut.setDate(debut.getDate() + 7 * decalage);
  const fin = new Date(debut);
  fin.setDate(fin.getDate() + 7);
  const liste = historique().filter((e) => {
    const d = new Date(e.date);
    return d >= debut && d < fin;
  });
  return { debut, fin, liste };
}

// ---------------------------------------------------------------- Statistiques

function compter(liste, cle, garder) {
  const m = new Map();
  for (const e of liste) {
    const k = e[cle];
    if (k == null) continue;
    const actuel = m.get(k) || { ...garder(e), ecoutes: 0, secondes: 0 };
    actuel.ecoutes++;
    actuel.secondes += e.secondes || 0;
    m.set(k, actuel);
  }
  return [...m.values()].sort((a, b) => b.ecoutes - a.ecoutes || b.secondes - a.secondes);
}

export function statistiques(liste) {
  const parJour = Array(7).fill(0);
  const parHeure = Array(24).fill(0);
  for (const e of liste) {
    const d = new Date(e.date);
    parJour[(d.getDay() + 6) % 7]++;
    parHeure[d.getHours()]++;
  }
  const secondes = liste.reduce((s, e) => s + (e.secondes || 0), 0);
  return {
    ecoutes: liste.length,
    minutes: Math.round(secondes / 60),
    titres: compter(liste, "id", (e) => ({ ...e })),
    artistes: compter(liste, "artiste", (e) => ({ nom: e.artiste, id: e.artisteId, photo: e.artistePhoto, pochette: e.pochette })),
    genres: compter(liste, "genre", (e) => ({ nom: e.genre })),
    parJour,
    parHeure,
    heureFavorite: parHeure.indexOf(Math.max(...parHeure)),
  };
}

// Profil de goûts sur tout l'historique : sert à trouver des gens qui te ressemblent.
export function profilGouts() {
  const s = statistiques(historique());
  const total = s.ecoutes || 1;
  const genres = {};
  for (const g of s.genres) genres[g.nom] = g.ecoutes / total;
  return { genres, artistes: s.artistes.map((a) => a.nom), stats: s };
}
