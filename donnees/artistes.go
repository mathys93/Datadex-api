// Package donnees charge la liste d'artistes du site (artistes.json).
// C'est notre "catalogue" : le site ne montre que ces artistes-là.
package donnees

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
)

// Artiste est une ligne de artistes.json.
type Artiste struct {
	Genre string `json:"genre"`
	Nom   string `json:"nom"`
	ID    string `json:"id"` // identifiant Spotify
}

// Genre regroupe les artistes d'un même genre, dans l'ordre du fichier.
type Genre struct {
	Nom      string
	Artistes []Artiste
}

// Catalogue contient tous les artistes, et les mêmes rangés par genre.
type Catalogue struct {
	Artistes []Artiste
	Genres   []Genre
}

// Charger lit le fichier JSON et prépare le catalogue.
func Charger(chemin string) (*Catalogue, error) {
	contenu, err := os.ReadFile(chemin)
	if err != nil {
		return nil, fmt.Errorf("lecture de %s : %w", chemin, err)
	}

	var artistes []Artiste
	if err := json.Unmarshal(contenu, &artistes); err != nil {
		return nil, fmt.Errorf("%s n'est pas un JSON valide : %w", chemin, err)
	}
	if len(artistes) == 0 {
		return nil, errors.New(chemin + " ne contient aucun artiste")
	}

	// On range les artistes par genre en gardant l'ordre d'apparition :
	// "position" retient où se trouve chaque genre dans la liste.
	cat := &Catalogue{Artistes: artistes}
	position := map[string]int{}
	for _, a := range artistes {
		i, existe := position[a.Genre]
		if !existe {
			i = len(cat.Genres)
			position[a.Genre] = i
			cat.Genres = append(cat.Genres, Genre{Nom: a.Genre})
		}
		cat.Genres[i].Artistes = append(cat.Genres[i].Artistes, a)
	}
	return cat, nil
}
