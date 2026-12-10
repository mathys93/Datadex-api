# Datadex — fetch & show

Datadex est un site web écrit en Go qui se connecte à un compte **Spotify** et transforme ses vraies données d'écoute en site :

- une **bibliothèque** (titres likés, tops et écoutes récentes) avec recherche, filtres cumulables et pagination ;
- un **recap de la semaine** façon « wrapped » : minutes d'écoute, son de la semaine, top artistes, écoutes par jour et par heure ;
- une page **communauté** qui compare les goûts de plusieurs comptes Spotify et calcule leur compatibilité ;
- une liste de **favoris** commune à tous les visiteurs, enregistrée côté serveur.

Projet réalisé dans le cadre du sujet « DataDex : fetch & show ». Seuls Go (bibliothèque standard), HTML et CSS sont utilisés : la recherche, les filtres, la pagination et les favoris sont entièrement gérés en Go, sans JavaScript.

## Fonctionnalités

| Fonctionnalité | Où | Détail |
|---|---|---|
| FT1 – Recherche | `/recherche`, `/bibliotheque` | Sur le **titre**, les **artistes** et l'**album**. Tous les mots doivent être trouvés ; accents et majuscules ignorés. |
| FT2 – Filtres cumulables | `/bibliotheque` | **Décennie** de sortie, **durée** (< 3 min, 3–5 min, > 5 min), **type de sortie** (album, single, compilation), **paroles explicites**, **provenance** (likés, tops, récents). Plus un tri. |
| FT3 – Pagination | `/bibliotheque`, `/recherche`, `/favoris` | 10, 20, 30 ou 50 éléments par page, au choix du visiteur. |
| FT4 – Favoris | `/favoris` | Ajout et suppression depuis n'importe quelle liste ; stockés dans `data/favoris.json`. |
| Bonus – Token | `spotify/token.go` | Token d'application et token du compte renouvelés automatiquement avant expiration (goroutine), et redemandés en cas de réponse 401. |
| Bonus – Recap | `/recap` | Historique d'écoute collecté toutes les 15 minutes dans `data/historique.json`. |
| Bonus – Communauté | `/communaute` | Compatibilité calculée à partir des tops Spotify de chaque compte connecté. |

## Prérequis

- Go **1.22** ou plus récent.
- Un compte Spotify et une application créée sur le [dashboard Spotify for Developers](https://developer.spotify.com/dashboard).

## Installation et lancement

1. Cloner le dépôt :
   ```bash
   git clone https://github.com/mathys93/Datadex-api.git
   cd Datadex-api
   ```
2. Sur le dashboard Spotify, dans les réglages de l'application :
   - ajouter `http://127.0.0.1:8080/callback` dans **Redirect URIs** ;
   - cocher **Web API** ;
   - (mode développement) ajouter dans **User Management** l'adresse e-mail de chaque compte Spotify qui se connectera.
3. Créer un fichier `.env` à la racine (il est ignoré par Git) :
   ```
   SPOTIFY_CLIENT_ID=ton_client_id
   SPOTIFY_CLIENT_SECRET=ton_client_secret
   # facultatif :
   # SPOTIFY_REDIRECT_URI=http://127.0.0.1:8080/callback
   # ADRESSE=127.0.0.1:8080
   ```
4. Lancer le serveur :
   ```bash
   go run .
   ```
5. Ouvrir **http://127.0.0.1:8080** (et pas `localhost` : Spotify exige l'adresse 127.0.0.1), puis cliquer sur **Connecter Spotify**.

Le compte reste connecté entre deux lancements : le refresh token est enregistré dans `data/session.json` (ignoré par Git).

Pour lancer les tests : `go test ./...`

## Arborescence

```
main.go              démarrage du serveur, lecture du .env
config/              lecture du fichier .env
spotify/             client de l'API Spotify (tokens, OAuth, endpoints, types)
bibliotheque/        recherche, filtres, tri et pagination (+ tests)
stockage/            fichiers JSON : favoris, historique, profils, session
serveur/             routes, pages, recap, communauté, gestion des erreurs
templates/           templates HTML (header et footer communs dans base.html)
static/              CSS et favicon
exploration/spotify/ programme de test des endpoints (go run ./exploration/spotify)
data/                créé au lancement, ignoré par Git
```

## Routes

| Méthode | Route | Description |
|---|---|---|
| GET | `/` | Accueil : présentation, ou résumé du compte connecté (écoutes récentes, artistes et titres du moment). |
| GET | `/bibliotheque` | Collection : recherche, filtres (`decennie`, `duree`, `type`, `explicite`, `source`), tri (`tri`), pagination (`page`, `par`). |
| GET | `/recherche?q=` | Résultats d'une recherche dans la bibliothèque, paginés. |
| GET | `/titre/{id}` | Détails d'un titre, avec lecteur Spotify intégré. |
| GET | `/album/{id}` | Détails d'un album et de ses pistes. |
| GET | `/artiste/{id}` | Détails d'un artiste, sa discographie et ses titres présents dans la bibliothèque. |
| GET | `/favoris` | Liste des favoris (paginée). |
| POST | `/favoris/ajouter` | Ajoute un titre (`id`) aux favoris. |
| POST | `/favoris/supprimer` | Retire un titre (`id`) des favoris. |
| GET | `/recap?semaine=` | Recap d'une semaine (`0` = cette semaine, `-1` = la précédente…). |
| GET | `/communaute` | Profils connectés et compatibilité musicale. |
| POST | `/communaute/supprimer` | Retire le profil d'un ami. |
| GET | `/a-propos` | Présentation du projet et FAQ. |
| GET | `/connexion` | Connexion OAuth du compte principal (`?mode=ami` pour ajouter un ami). |
| GET | `/callback` | Retour de Spotify après la connexion. |
| POST | `/deconnexion` | Déconnecte le compte. |
| GET | `/static/…` | CSS et images. |

Toute autre adresse renvoie une page **404**. Les erreurs de l'API donnent une page **404** (élément introuvable), **401** (compte non connecté ou session expirée) ou **503** (Spotify indisponible) : le site ne plante jamais.

## API utilisée : Spotify Web API

API REST, réponses en JSON, accès par token OAuth 2.0 (`https://api.spotify.com/v1`).

| Endpoint | Utilisation |
|---|---|
| `POST https://accounts.spotify.com/api/token` | Obtenir et renouveler les tokens (client credentials, authorization code, refresh token). |
| `GET /me` | Profil du compte connecté. |
| `GET /me/tracks` | Titres likés : base de la bibliothèque (lus 50 par 50 en suivant `next`). |
| `GET /me/top/tracks` | Titres les plus écoutés (4 semaines, 6 mois, 1 an). |
| `GET /me/top/artists` | Artistes les plus écoutés (accueil, recap, communauté). |
| `GET /me/player/recently-played` | 50 dernières écoutes, relevées toutes les 15 min pour l'historique. |
| `GET /tracks/{id}` | Détails d'un titre. |
| `GET /albums/{id}` | Détails d'un album et de ses pistes. |
| `GET /artists/{id}` | Détails d'un artiste. |
| `GET /artists/{id}/albums` | Discographie d'un artiste. |

Les fonctions de recherche et de filtre de l'API ne sont pas utilisées : la collection est récupérée puis parcourue en Go.

> En mode développement, Spotify ne renvoie plus certains champs (popularité, genres, nombre d'abonnés). Les filtres portent donc sur des propriétés toujours disponibles : date de sortie, durée, type de sortie, contenu explicite.
