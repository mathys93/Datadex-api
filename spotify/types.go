package spotify

import "time"

// Les structs qui reçoivent le JSON de Spotify.
// Même principe que pour Deezer : le tag `json:"..."` donne le nom de la clé.

// Image : Spotify donne plusieurs tailles de la même image (640, 300, 64 px).
type Image struct {
	URL     string `json:"url"`
	Largeur int    `json:"width"`
	Hauteur int    `json:"height"`
}

// ArtisteResume : la version courte d'un artiste, dans un album ou une piste.
type ArtisteResume struct {
	ID  string `json:"id"`
	Nom string `json:"name"`
}

// Artiste : GET /artists/{id}
type Artiste struct {
	ID         string   `json:"id"`
	Nom        string   `json:"name"`
	Genres     []string `json:"genres"`
	Popularite int      `json:"popularity"` // de 0 à 100
	Abonnes    struct {
		Total int `json:"total"`
	} `json:"followers"`
	Images []Image `json:"images"`
}

// AlbumResume : la version courte d'un album (dans une liste ou une piste).
type AlbumResume struct {
	ID         string          `json:"id"`
	Nom        string          `json:"name"`
	Type       string          `json:"album_type"`   // album, single, compilation
	DateSortie string          `json:"release_date"` // "2013-05-20" ou juste "2013"
	NbPistes   int             `json:"total_tracks"`
	Images     []Image         `json:"images"`
	Artistes   []ArtisteResume `json:"artists"`
}

// Album : GET /albums/{id}, l'album complet avec ses pistes.
type Album struct {
	AlbumResume             // « embarque » tous les champs d'AlbumResume
	Label       string      `json:"label"`
	Popularite  int         `json:"popularity"`
	Pistes      Page[Piste] `json:"tracks"`
}

// Piste : GET /tracks/{id}
type Piste struct {
	ID          string          `json:"id"`
	Nom         string          `json:"name"`
	DureeMs     int             `json:"duration_ms"` // en MILLIsecondes (Deezer : secondes)
	Explicite   bool            `json:"explicit"`
	NumeroPiste int             `json:"track_number"`
	Popularite  int             `json:"popularity"`
	Artistes    []ArtisteResume `json:"artists"`
	Album       AlbumResume     `json:"album"`
}

// Page : Spotify range ses listes dans { "items": [...], "total": 42, "next": "..." }.
// [T any] veut dire « une Page de n'importe quel type » : Page[Piste], Page[AlbumResume]...
type Page[T any] struct {
	Items    []T    `json:"items"`
	Total    int    `json:"total"`
	Suivante string `json:"next"` // adresse de la page suivante ("" ou null à la fin)
}

// Utilisateur : GET /me
type Utilisateur struct {
	ID     string  `json:"id"`
	Nom    string  `json:"display_name"`
	Images []Image `json:"images"`
	Pays   string  `json:"country"`
}

// TitreAime : un élément de GET /me/tracks
type TitreAime struct {
	AjouteLe time.Time `json:"added_at"`
	Piste    Piste     `json:"track"`
}

// EcouteRecente : un élément de GET /me/player/recently-played
type EcouteRecente struct {
	EcouteLe time.Time `json:"played_at"`
	Piste    Piste     `json:"track"`
}
