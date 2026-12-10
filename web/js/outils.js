// outils.js — petites fonctions utilisées partout.

// Échappe le texte venant de l'API avant de le mettre dans du HTML :
// un titre comme "<script>" ne doit jamais être interprété comme du code.
export function esc(texte) {
  return String(texte ?? "").replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[c]);
}

// 217 -> "3:37"
export function duree(secondes) {
  const s = Math.max(0, Math.floor(secondes || 0));
  return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, "0")}`;
}

// 5254336 -> "5,3 M"
export function nombreCourt(n) {
  if (n >= 1e6) return `${(n / 1e6).toLocaleString("fr-FR", { maximumFractionDigits: 1 })} M`;
  if (n >= 1e3) return `${(n / 1e3).toLocaleString("fr-FR", { maximumFractionDigits: 1 })} k`;
  return String(n);
}

export function toast(message) {
  const el = document.getElementById("toast");
  el.textContent = message;
  el.hidden = false;
  clearTimeout(toast.minuteur);
  toast.minuteur = setTimeout(() => (el.hidden = true), 2600);
}

// Infobulle commune à tous les graphiques : on survole un élément qui porte
// data-info="<texte>" et la bulle s'affiche au-dessus.
export function activerInfobulles(conteneur) {
  const bulle = document.getElementById("infobulle");
  conteneur.addEventListener("pointerover", (e) => {
    const cible = e.target.closest("[data-info]");
    if (!cible) return;
    bulle.innerHTML = cible.dataset.info;
    bulle.hidden = false;
    const r = cible.getBoundingClientRect();
    bulle.style.left = `${r.left + r.width / 2}px`;
    bulle.style.top = `${r.top}px`;
  });
  conteneur.addEventListener("pointerout", (e) => {
    if (e.target.closest("[data-info]")) bulle.hidden = true;
  });
}

// Couleur d'avatar stable à partir d'un nom.
export function degradeAvatar(nom) {
  let h = 0;
  for (const c of nom) h = (h * 31 + c.charCodeAt(0)) % 360;
  return `linear-gradient(135deg, hsl(${h} 75% 58%), hsl(${(h + 50) % 360} 70% 45%))`;
}

export function initiales(nom) {
  return nom.split(/\s+/).map((m) => m[0]).join("").slice(0, 2).toUpperCase();
}

export const ICONE_PLAY = `<svg viewBox="0 0 24 24"><path d="M7 4.5v15L19.5 12Z"/></svg>`;
export const ICONE_PAUSE = `<svg viewBox="0 0 24 24"><path d="M7 4.5h3.5v15H7zM13.5 4.5H17v15h-3.5z"/></svg>`;
export const ICONE_COEUR = `<svg viewBox="0 0 24 24"><path d="M12 20s-7.5-4.6-7.5-10.2A4.3 4.3 0 0 1 12 7.2a4.3 4.3 0 0 1 7.5 2.6C19.5 15.4 12 20 12 20Z"/></svg>`;
