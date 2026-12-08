// Programme d'exploration de l'API Deezer (étape 1 du guide).
//
// But : vérifier depuis Go ce qu'on a testé dans Postman :
//   - l'API répond bien en JSON ;
//   - les 4 endpoints qu'on veut utiliser fonctionnent ;
//   - les ressources ont assez de propriétés pour la recherche et les filtres ;
//   - on sait reconnaître une erreur de l'API.
//
// Lancement, depuis la racine du projet :
//
//	go run ./exploration
//
// Ce n'est pas encore le site : juste un petit outil pour découvrir les données.
package main

import (
	"encoding/json" // décoder le JSON dans des structs Go
	"fmt"
	"io"
	"net/http" // faire les requêtes HTTP vers l'API
	"os"
	"time"
)

// Adresse de base de l'API : tous les endpoints commencent par là.
const baseURL = "https://api.deezer.com"

// ---------------------------------------------------------------------------
// 1. Les structs : le « moule » Go de chaque ressource JSON
// ---------------------------------------------------------------------------
//
// Le tag `json:"title"` dit à Go : « remplis ce champ avec la clé "title" du JSON ».
// On ne met que les champs qui nous intéressent : les autres sont ignorés.

// Genre correspond à un élément de /genre.
type Genre struct {
	ID  int    `json:"id"`
	Nom string `json:"name"`
}

// Artiste correspond à /artist/{id} (et au bloc "artist" dans un titre).
type Artiste struct {
	ID       int    `json:"id"`
	Nom      string `json:"name"`
	NbAlbums int    `json:"nb_album"`
	NbFans   int    `json:"nb_fan"`
	Photo    string `json:"picture_medium"`
}

// Album correspond au bloc "album" dans un titre.
type Album struct {
	ID       int    `json:"id"`
	Titre    string `json:"title"`
	Pochette string `json:"cover_medium"`
}

// Titre correspond à un morceau (dans /chart/.../tracks ou /track/{id}).
type Titre struct {
	ID         int     `json:"id"`
	Titre      string  `json:"title"`
	Duree      int     `json:"duration"`        // en secondes
	Rang       int     `json:"rank"`            // popularité
	Explicite  bool    `json:"explicit_lyrics"` // paroles explicites ?
	DateSortie string  `json:"release_date"`    // seulement dans /track/{id}
	BPM        float64 `json:"bpm"`             // seulement dans /track/{id}
	Extrait    string  `json:"preview"`         // mp3 de 30 secondes
	Artiste    Artiste `json:"artist"`
	Album      Album   `json:"album"`
}

// Les listes de Deezer sont rangées dans une clé "data" :
//
//	{ "data": [ {...}, {...} ], "total": 100 }
//
// On utilise donc une struct « enveloppe » pour les récupérer.
type listeGenres struct {
	Data []Genre `json:"data"`
}

type listeTitres struct {
	Data  []Titre `json:"data"`
	Total int     `json:"total"`
}

// Quand quelque chose ne va pas, Deezer répond souvent avec le code HTTP 200
// MAIS avec ce JSON :  { "error": { "type": "...", "message": "...", "code": 800 } }
// Il faut donc regarder le contenu, pas seulement le code HTTP.
type erreurDeezer struct {
	Error *struct {
		Type    string `json:"type"`
		Message string `json:"message"`
		Code    int    `json:"code"`
	} `json:"error"`
}

// ---------------------------------------------------------------------------
// 2. Une fonction unique pour appeler l'API
// ---------------------------------------------------------------------------

// Un client HTTP avec un délai maximum : si l'API ne répond pas en 10 secondes,
// on abandonne au lieu d'attendre indéfiniment.
var client = &http.Client{Timeout: 10 * time.Second}

// appeler fait un GET sur baseURL+chemin et décode la réponse dans dest.
// dest doit être un pointeur (ex. &genres) pour que Go puisse le remplir.
func appeler(chemin string, dest any) error {
	reponse, err := client.Get(baseURL + chemin)
	if err != nil {
		// Pas d'Internet, DNS en panne, délai dépassé... : l'API est injoignable.
		return fmt.Errorf("API injoignable : %w", err)
	}
	// Toujours fermer le corps de la réponse quand on a fini.
	defer reponse.Body.Close()

	if reponse.StatusCode != http.StatusOK {
		return fmt.Errorf("l'API a répondu avec le code HTTP %d", reponse.StatusCode)
	}

	// On lit tout le corps pour pouvoir le décoder deux fois (erreur puis données).
	corps, err := io.ReadAll(reponse.Body)
	if err != nil {
		return fmt.Errorf("lecture de la réponse impossible : %w", err)
	}

	// Étape A : est-ce une erreur déguisée en 200 ?
	var e erreurDeezer
	if json.Unmarshal(corps, &e) == nil && e.Error != nil {
		return fmt.Errorf("erreur Deezer %d (%s) : %s", e.Error.Code, e.Error.Type, e.Error.Message)
	}

	// Étape B : on décode les vraies données dans la struct demandée.
	if err := json.Unmarshal(corps, dest); err != nil {
		return fmt.Errorf("JSON illisible : %w", err)
	}
	return nil
}

// ---------------------------------------------------------------------------
// 3. Le programme : on teste chaque endpoint l'un après l'autre
// ---------------------------------------------------------------------------

func main() {
	echecs := 0

	// --- Endpoint 1 : /genre -------------------------------------------------
	titreSection("Endpoint 1 : GET /genre (liste des genres)")
	var genres listeGenres
	if err := appeler("/genre", &genres); err != nil {
		fmt.Println("  ✗", err)
		echecs++
	} else {
		fmt.Printf("  ✓ %d genres reçus\n", len(genres.Data))
		for _, g := range genres.Data {
			fmt.Printf("    - %3d  %s\n", g.ID, g.Nom)
		}
	}

	// --- Endpoint 2 : /chart/{genre}/tracks ----------------------------------
	// 116 = Rap/Hip Hop. limit=100 demande 100 titres au lieu de 10 par défaut.
	// Ce sera notre future COLLECTION (un top 100 par genre).
	titreSection("Endpoint 2 : GET /chart/116/tracks?limit=100 (top Rap/Hip Hop)")
	var top listeTitres
	if err := appeler("/chart/116/tracks?limit=100", &top); err != nil {
		fmt.Println("  ✗", err)
		echecs++
	} else {
		fmt.Printf("  ✓ %d titres reçus. Les 5 premiers :\n", len(top.Data))
		for i, t := range top.Data {
			if i == 5 {
				break
			}
			fmt.Printf("    %d. %-35s | %-20s | %s | explicite : %v\n",
				i+1, couper(t.Titre, 35), couper(t.Artiste.Nom, 20), duree(t.Duree), t.Explicite)
		}
	}

	// --- Endpoint 3 : /track/{id} --------------------------------------------
	titreSection("Endpoint 3 : GET /track/67238732 (détail d'un titre)")
	var titre Titre
	if err := appeler("/track/67238732", &titre); err != nil {
		fmt.Println("  ✗", err)
		echecs++
	} else {
		fmt.Println("  ✓ Titre reçu :")
		fmt.Println("    Titre       :", titre.Titre)
		fmt.Println("    Artiste     :", titre.Artiste.Nom)
		fmt.Println("    Album       :", titre.Album.Titre)
		fmt.Println("    Durée       :", duree(titre.Duree))
		fmt.Println("    Sortie      :", titre.DateSortie)
		fmt.Println("    BPM         :", titre.BPM)
		fmt.Println("    Popularité  :", titre.Rang)
		fmt.Println("    Explicite   :", titre.Explicite)
		fmt.Println("    Extrait mp3 :", titre.Extrait != "")
	}

	// --- Endpoint 4 : /artist/{id} -------------------------------------------
	titreSection("Endpoint 4 : GET /artist/27 (un artiste)")
	var artiste Artiste
	if err := appeler("/artist/27", &artiste); err != nil {
		fmt.Println("  ✗", err)
		echecs++
	} else {
		fmt.Printf("  ✓ %s : %d albums, %d fans\n", artiste.Nom, artiste.NbAlbums, artiste.NbFans)
	}

	// --- Test d'erreur : une ressource qui n'existe pas ----------------------
	// Ici on VEUT une erreur : c'est ce que le site devra transformer en page 404.
	titreSection("Test d'erreur : GET /track/999999999999 (titre inexistant)")
	var inexistant Titre
	if err := appeler("/track/999999999999", &inexistant); err != nil {
		fmt.Println("  ✓ Erreur bien détectée :", err)
	} else {
		fmt.Println("  ✗ Aucune erreur détectée : à vérifier")
		echecs++
	}

	// --- Bilan ---------------------------------------------------------------
	titreSection("Bilan")
	if echecs > 0 {
		fmt.Printf("  %d test(s) en échec.\n", echecs)
		os.Exit(1)
	}
	fmt.Println("  Tous les endpoints répondent.")
	fmt.Println("  Propriétés utilisables :")
	fmt.Println("    Recherche : title (titre), artist.name (artiste), album.title (album)")
	fmt.Println("    Filtres   : genre (via /chart/{genre}), duration (durée), explicit_lyrics (explicite)")
}

// ---------------------------------------------------------------------------
// Petites fonctions d'affichage
// ---------------------------------------------------------------------------

func titreSection(texte string) {
	fmt.Println()
	fmt.Println("== " + texte)
}

// duree transforme 223 secondes en "3:43".
func duree(secondes int) string {
	return fmt.Sprintf("%d:%02d", secondes/60, secondes%60)
}

// couper raccourcit un texte trop long pour garder un affichage aligné.
func couper(texte string, max int) string {
	r := []rune(texte) // []rune pour ne pas couper un caractère accentué en deux
	if len(r) <= max {
		return texte
	}
	return string(r[:max-1]) + "…"
}
