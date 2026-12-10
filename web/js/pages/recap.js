// Page Recap : le « wrapped » de la semaine, calculé à partir de l'historique.

import * as api from "../api.js";
import { esc, toast, activerInfobulles, ICONE_PLAY } from "../outils.js";
import { ecoutesSemaine, statistiques, historique, remplacerHistorique, effacerHistorique } from "../store.js";
import { listeTitres, brancherListe } from "../composants.js";
import { jouer } from "../lecteur.js";

const JOURS = ["Lun", "Mar", "Mer", "Jeu", "Ven", "Sam", "Dim"];
const JOURS_LONGS = ["lundi", "mardi", "mercredi", "jeudi", "vendredi", "samedi", "dimanche"];
const fmtDate = (d) => d.toLocaleDateString("fr-FR", { day: "numeric", month: "long" });

let decalage = 0; // 0 = cette semaine, -1 = la semaine dernière…

export function afficherRecap(vue) {
  let nettoyage = () => {};

  function dessiner() {
    nettoyage();
    nettoyage = () => {};
    const { debut, fin, liste } = ecoutesSemaine(decalage);
    const avant = ecoutesSemaine(decalage - 1).liste;
    const dernierJour = new Date(fin - 1);

    vue.innerHTML = `
      <h1>Ton <span class="degrade-texte">recap</span> de la semaine</h1>
      <p class="sous-titre">Chaque lundi, une nouvelle semaine commence. Voici ce que tu as écouté.</p>
      <div class="semaine-nav">
        <button class="bouton secondaire" id="sem-prec" aria-label="Semaine précédente">←</button>
        <strong>${fmtDate(debut)} – ${fmtDate(dernierJour)}</strong>
        <button class="bouton secondaire" id="sem-suiv" aria-label="Semaine suivante" ${decalage >= 0 ? "disabled" : ""}>→</button>
      </div>
      <div id="contenu"></div>`;

    vue.querySelector("#sem-prec").addEventListener("click", () => { decalage--; dessiner(); });
    vue.querySelector("#sem-suiv").addEventListener("click", () => { if (decalage < 0) { decalage++; dessiner(); } });

    const contenu = vue.querySelector("#contenu");
    if (!liste.length) {
      const rien = historique().length === 0;
      contenu.innerHTML = `
        <div class="vide" style="margin-top:24px">
          <strong>${rien ? "Pas encore d'écoutes" : "Rien d'écouté cette semaine-là"}</strong>
          ${rien ? "Lance quelques sons (10 secondes suffisent pour qu'une écoute compte)." : "Change de semaine avec les flèches."}
          <br>
          <a class="bouton" href="#/">${ICONE_PLAY} Écouter de la musique</a>
          ${rien ? `<button class="bouton secondaire" id="demo" style="margin-left:8px">Générer des écoutes de démo</button>` : ""}
        </div>`;
      contenu.querySelector("#demo")?.addEventListener("click", (e) => genererDemo(e.currentTarget, dessiner));
      return;
    }

    const s = statistiques(liste);
    const sAvant = statistiques(avant);
    const top = s.titres[0];
    const maxJour = Math.max(...s.parJour);
    const jourMax = s.parJour.indexOf(maxJour);
    const maxGenre = s.genres[0]?.ecoutes || 1;
    const dejaConnus = new Set(historique().filter((e) => new Date(e.date) < debut).map((e) => e.artiste));
    const decouverts = s.artistes.filter((a) => !dejaConnus.has(a.nom)).length;
    const evolution = sAvant.minutes ? Math.round(((s.minutes - sAvant.minutes) / sAvant.minutes) * 100) : null;

    contenu.innerHTML = `
      <div class="recap-grille">
        <section class="diapo vibrante large" style="--i:0">
          <div class="surtitre">Temps d'écoute</div>
          <div class="enorme">${s.minutes.toLocaleString("fr-FR")}</div>
          <p>minutes de musique, en ${s.ecoutes} écoute${s.ecoutes > 1 ? "s" : ""}.
          ${evolution === null ? "" : evolution >= 0 ? `C'est <strong>+${evolution}%</strong> par rapport à la semaine d'avant.` : `C'est <strong>${evolution}%</strong> par rapport à la semaine d'avant.`}</p>
        </section>

        <section class="diapo sombre-violet petit" style="--i:1">
          <div class="surtitre">Ta personnalité</div>
          <div class="moyen-chiffre" style="font-size:30px">${personnalite(s)}</div>
          <p>${s.artistes.length} artistes, ${s.titres.length} titres différents${decouverts ? `, dont ${decouverts} artiste${decouverts > 1 ? "s" : ""} découvert${decouverts > 1 ? "s" : ""}` : ""}.</p>
        </section>

        <section class="diapo plein sombre-rose" style="--i:2">
          <div class="surtitre">Ton son de la semaine</div>
          <div class="top-titre">
            <img src="${esc(top.pochetteGrande || top.pochette)}" alt="">
            <div>
              <h3>${esc(top.titre)}</h3>
              <p>${esc(top.artiste)} · écouté ${top.ecoutes} fois</p>
              <button class="bouton" id="jouer-top">${ICONE_PLAY} Le réécouter</button>
            </div>
          </div>
        </section>

        <section class="diapo moyen" style="--i:3">
          <div class="surtitre">Top artistes</div>
          <ol class="classement">${s.artistes.slice(0, 5).map((a, i) => `
            <li>
              <span class="rang">${i + 1}</span>
              <img src="${esc(a.photo || a.pochette)}" alt="" loading="lazy">
              <a class="nom" href="#/artiste/${esc(a.id)}">${esc(a.nom)}</a>
              <span class="compte">${a.ecoutes} écoute${a.ecoutes > 1 ? "s" : ""}</span>
            </li>`).join("")}</ol>
        </section>

        <section class="diapo moyen" style="--i:4">
          <div class="surtitre">Top genres</div>
          <div class="barres-h">${s.genres.slice(0, 5).map((g) => {
            const part = Math.round((g.ecoutes / s.ecoutes) * 100);
            return `
            <div class="barre-h" data-info="<strong>${esc(g.nom)}</strong> · ${g.ecoutes} écoute${g.ecoutes > 1 ? "s" : ""} (${part}%)">
              <span class="lib">${esc(g.nom)}</span>
              <div class="piste"><div class="rempli" style="width:${(g.ecoutes / maxGenre) * 100}%"></div></div>
              <span class="val">${part}%</span>
            </div>`;
          }).join("")}</div>
        </section>

        <section class="diapo large" style="--i:5">
          <div class="surtitre">Écoutes par jour</div>
          <p style="margin-top:6px">Ton grand jour : <strong style="color:var(--texte)">${JOURS_LONGS[jourMax]}</strong>, avec ${maxJour} écoute${maxJour > 1 ? "s" : ""}.</p>
          <div class="colonnes" role="img" aria-label="Écoutes par jour : ${s.parJour.map((n, i) => `${JOURS_LONGS[i]} ${n}`).join(", ")}">
            ${s.parJour.map((n, i) => `
              <div class="colonne" data-info="<strong>${JOURS_LONGS[i]}</strong> · ${n} écoute${n > 1 ? "s" : ""}">
                ${i === jourMax ? `<span class="etiquette-max" style="bottom:${(n / maxJour) * 100}%">${n}</span>` : ""}
                <div class="rempli ${n ? "" : "zero"}" style="height:${(n / maxJour) * 100}%"></div>
              </div>`).join("")}
          </div>
          <div class="jours">${JOURS.map((j) => `<span>${j}</span>`).join("")}</div>
          <details class="tableau">
            <summary>Voir en tableau</summary>
            <table><thead><tr><th>Jour</th><th>Écoutes</th></tr></thead>
            <tbody>${s.parJour.map((n, i) => `<tr><td>${JOURS_LONGS[i]}</td><td>${n}</td></tr>`).join("")}</tbody></table>
          </details>
        </section>

        <section class="diapo petit" style="--i:6">
          <div class="surtitre">Ton heure</div>
          <div class="moyen-chiffre">${s.heureFavorite}h</div>
          <p>C'est l'heure où tu écoutes le plus de musique. ${momentJournee(s.heureFavorite)}</p>
        </section>
      </div>

      <h2>Tes 10 titres de la semaine</h2>
      <div id="top-titres"></div>

      <div class="actions-recap">
        <button class="bouton secondaire" id="demo">Remplacer par des écoutes de démo</button>
        <button class="bouton secondaire" id="effacer">Effacer mon historique</button>
      </div>`;

    const top10 = s.titres.slice(0, 10);
    const zoneTop = contenu.querySelector("#top-titres");
    zoneTop.innerHTML = listeTitres(top10);
    nettoyage = brancherListe(zoneTop, top10);
    activerInfobulles(contenu);

    contenu.querySelector("#jouer-top").addEventListener("click", () => jouer(top10, 0));
    contenu.querySelector("#demo").addEventListener("click", (e) => genererDemo(e.currentTarget, dessiner));
    contenu.querySelector("#effacer").addEventListener("click", () => {
      effacerHistorique();
      decalage = 0;
      toast("Historique effacé");
      dessiner();
    });
  }

  dessiner();
  return () => {
    nettoyage();
    document.getElementById("infobulle").hidden = true;
  };
}

function personnalite(s) {
  const partTopArtiste = (s.artistes[0]?.ecoutes || 0) / s.ecoutes;
  const variete = s.artistes.length / s.ecoutes;
  const h = s.heureFavorite;
  if (h >= 22 || h < 5) return "Oiseau de nuit 🦉";
  if (partTopArtiste > 0.4) return "Fan inconditionnel 💖";
  if (variete > 0.6) return "Explorateur 🧭";
  if (s.genres.length >= 4) return "Touche-à-tout 🎛️";
  if (h >= 5 && h < 10) return "Lève-tôt ☀️";
  return "Fidèle au groove 🎧";
}

function momentJournee(h) {
  if (h < 5) return "Les nuits sont faites pour ça.";
  if (h < 12) return "Rien de tel pour bien commencer la journée.";
  if (h < 18) return "La bande-son de tes après-midis.";
  return "Ta musique du soir.";
}

// ------------------------------------------------------------ Démo
// Crée de fausses écoutes (avec de vrais titres Deezer) sur les 3 dernières
// semaines, pour voir le recap et la communauté sans tout écouter soi-même.

const GENRES_DEMO = [
  { id: 116, nom: "Rap/Hip Hop", poids: 5 },
  { id: 106, nom: "Electro", poids: 3 },
  { id: 132, nom: "Pop", poids: 3 },
  { id: 165, nom: "R&B", poids: 2 },
  { id: 152, nom: "Rock", poids: 1 },
];

async function genererDemo(bouton, ensuite) {
  bouton.disabled = true;
  bouton.textContent = "Préparation…";
  try {
    const listes = await Promise.all(GENRES_DEMO.map((g) => api.tendances(g.id, 25)));
    const sac = []; // chaque genre apparaît autant de fois que son poids
    GENRES_DEMO.forEach((g, i) => {
      const titres = listes[i].slice(0, 12); // peu de titres → des favoris qui reviennent
      for (let p = 0; p < g.poids; p++) sac.push({ genre: g.nom, titres });
    });

    const maintenant = Date.now();
    const debut = ecoutesSemaine(-2).debut.getTime();
    const ecoutes = [];
    for (let n = 0; n < 170; n++) {
      const { genre, titres } = sac[Math.floor(Math.random() * sac.length)];
      // Les premiers titres du top sont plus souvent choisis.
      const t = titres[Math.floor(Math.random() ** 2 * titres.length)];
      const date = new Date(debut + Math.random() * (maintenant - debut));
      const heures = [8, 12, 17, 18, 19, 20, 21, 21, 22, 23];
      date.setHours(heures[Math.floor(Math.random() * heures.length)], Math.floor(Math.random() * 60));
      if (date.getTime() > maintenant) date.setTime(maintenant - Math.random() * 3600e3);
      ecoutes.push({ ...t, genre, secondes: 30, date: date.toISOString() });
    }
    ecoutes.sort((a, b) => a.date.localeCompare(b.date));
    remplacerHistorique(ecoutes);
    toast("170 écoutes de démo ajoutées");
    ensuite();
  } catch (err) {
    toast(err.message);
    bouton.disabled = false;
    bouton.textContent = "Générer des écoutes de démo";
  }
}
