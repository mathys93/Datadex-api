// api.js — tout ce qui va chercher de la musique sur Internet.
//
// Pour l'instant on parle directement à l'API Deezer depuis le navigateur.
// Deezer ne permet pas fetch() depuis un autre site (CORS), mais accepte le
// « JSONP » : on ajoute une balise <script> dont la réponse appelle une de nos
// fonctions. Quand le serveur Go aura ses routes /api/..., il suffira de
// changer la fonction deezer() ci-dessous : le reste du site ne bouge pas.

const BASE = "https://api.deezer.com";
let compteur = 0;

function deezer(chemin, params = {}) {
  return new Promise((resoudre, rejeter) => {
    const nomRappel = `__deezer_${Date.now()}_${compteur++}`;
    const url = new URL(BASE + chemin);
    for (const [cle, valeur] of Object.entries(params)) url.searchParams.set(cle, valeur);
    url.searchParams.set("output", "jsonp");
    url.searchParams.set("callback", nomRappel);

    const script = document.createElement("script");
    const nettoyer = () => {
      clearTimeout(minuteur);
      window[nomRappel] = () => {}; // une réponse tardive ne fera plus rien
      script.remove();
    };
    const minuteur = setTimeout(() => {
      nettoyer();
      rejeter(new Error("Deezer met trop de temps à répondre."));
    }, 10000);

    window[nomRappel] = (donnees) => {
      nettoyer();
      if (donnees && donnees.error) rejeter(new Error(donnees.error.message || "Erreur Deezer"));
      else resoudre(donnees);
    };
    script.onerror = () => {
      nettoyer();
      rejeter(new Error("Impossible de joindre Deezer. Vérifie ta connexion."));
    };
    script.src = url.toString();
    document.head.append(script);
  });
}

// On transforme le JSON de Deezer en objets simples, avec nos propres noms.
// `album` sert de secours quand la piste vient d'une page album (sans pochette).
function versTitre(t, album = null) {
  const alb = t.album || album || {};
  return {
    id: t.id,
    titre: t.title_short || t.title,
    artiste: t.artist?.name ?? "Artiste inconnu",
    artisteId: t.artist?.id,
    artistePhoto: t.artist?.picture_medium,
    album: alb.title ?? "",
    albumId: alb.id,
    pochette: alb.cover_medium || alb.cover || "",
    pochetteGrande: alb.cover_xl || alb.cover_big || alb.cover_medium || "",
    duree: t.duration || 0,
    extrait: t.preview || "",
    explicite: !!t.explicit_lyrics,
  };
}

function versArtiste(a) {
  return { id: a.id, nom: a.name, photo: a.picture_medium, photoGrande: a.picture_xl || a.picture_big, fans: a.nb_fan || 0, albums: a.nb_album || 0 };
}

export async function rechercherTitres(texte, limite = 30) {
  const r = await deezer("/search", { q: texte, limit: limite });
  return (r.data || []).map((t) => versTitre(t));
}

export async function rechercherArtistes(texte, limite = 6) {
  const r = await deezer("/search/artist", { q: texte, limit: limite });
  return (r.data || []).map(versArtiste);
}

export async function genres() {
  const r = await deezer("/genre");
  return (r.data || []).map((g) => ({ id: g.id, nom: g.name }));
}

// Le top du moment pour un genre (0 = tous les genres).
export async function tendances(genreId = 0, limite = 30) {
  const r = await deezer(`/chart/${genreId}/tracks`, { limit: limite });
  return (r.data || []).map((t) => versTitre(t));
}

export async function artiste(id) {
  const [a, top] = await Promise.all([deezer(`/artist/${id}`), deezer(`/artist/${id}/top`, { limit: 20 })]);
  return { ...versArtiste(a), titres: (top.data || []).map((t) => versTitre(t)) };
}

export async function album(id) {
  const a = await deezer(`/album/${id}`);
  const infos = { id: a.id, title: a.title, cover_medium: a.cover_medium, cover_xl: a.cover_xl };
  return {
    id: a.id,
    titre: a.title,
    artiste: a.artist?.name,
    artisteId: a.artist?.id,
    pochette: a.cover_xl || a.cover_big,
    date: a.release_date,
    genre: a.genres?.data?.[0]?.name ?? null,
    titres: (a.tracks?.data || []).map((t) => versTitre(t, infos)),
  };
}

// Le genre d'un titre n'est donné que par son album. On le garde en mémoire
// dans le navigateur pour ne jamais demander deux fois le même album.
export async function genreAlbum(albumId) {
  if (!albumId) return null;
  const cache = JSON.parse(localStorage.getItem("dd_genres_albums") || "{}");
  if (albumId in cache) return cache[albumId];
  try {
    const a = await deezer(`/album/${albumId}`);
    const nom = a.genres?.data?.[0]?.name ?? null;
    cache[albumId] = nom;
    localStorage.setItem("dd_genres_albums", JSON.stringify(cache));
    return nom;
  } catch {
    return null;
  }
}
