// Package bibliotheque manipule la collection de titres du compte Spotify :
// recherche, filtres, tri et pagination. Tout est fait « à la main » en Go,
// sans utiliser la recherche ni les filtres de l'API (exigence du sujet).
package bibliotheque

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"datadex/spotify"
)

// Sources possibles d'un titre dans la bibliothèque.
const (
	SourceAime   = "aime"   // dans les titres likés
	SourceTop    = "top"    // dans les tops du compte
	SourceRecent = "recent" // écouté récemment
)

// Titre : la version « à plat » d'une piste Spotify, plus simple à afficher,
// à filtrer et à enregistrer dans un fichier JSON.
type Titre struct {
	ID          string    `json:"id"`
	Nom         string    `json:"nom"`
	Artistes    []string  `json:"artistes"`
	ArtisteID   string    `json:"artiste_id"` // le premier artiste
	Album       string    `json:"album"`
	AlbumID     string    `json:"album_id"`
	TypeAlbum   string    `json:"type_album"` // album, single, compilation
	DateSortie  string    `json:"date_sortie"`
	DureeMs     int       `json:"duree_ms"`
	Explicite   bool      `json:"explicite"`
	Image       string    `json:"image"`        // pochette ~300 px
	ImageGrande string    `json:"image_grande"` // pochette ~640 px
	Sources     []string  `json:"sources,omitempty"`
	AjouteLe    time.Time `json:"ajoute_le,omitempty"` // date du like
}

// DepuisPiste convertit une piste de l'API en Titre.
func DepuisPiste(p spotify.Piste) Titre {
	t := Titre{
		ID:         p.ID,
		Nom:        p.Nom,
		Album:      p.Album.Nom,
		AlbumID:    p.Album.ID,
		TypeAlbum:  p.Album.Type,
		DateSortie: p.Album.DateSortie,
		DureeMs:    p.DureeMs,
		Explicite:  p.Explicite,
	}
	for i, a := range p.Artistes {
		t.Artistes = append(t.Artistes, a.Nom)
		if i == 0 {
			t.ArtisteID = a.ID
		}
	}
	// Spotify donne les images de la plus grande à la plus petite.
	if n := len(p.Album.Images); n > 0 {
		t.ImageGrande = p.Album.Images[0].URL
		t.Image = p.Album.Images[0].URL
		if n > 1 {
			t.Image = p.Album.Images[1].URL
		}
	}
	return t
}

// ArtistesTexte : "Daft Punk, Pharrell Williams"
func (t Titre) ArtistesTexte() string {
	return strings.Join(t.Artistes, ", ")
}

// Duree : 337000 ms -> "5:37"
func (t Titre) Duree() string {
	s := t.DureeMs / 1000
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

// Annee : "2013-05-20" -> 2013 (0 si inconnue).
func (t Titre) Annee() int {
	if len(t.DateSortie) < 4 {
		return 0
	}
	a, _ := strconv.Atoi(t.DateSortie[:4])
	return a
}

// A indique si le titre vient de la source donnée.
func (t Titre) A(source string) bool {
	for _, s := range t.Sources {
		if s == source {
			return true
		}
	}
	return false
}

// Fusionner assemble plusieurs listes en une seule, sans doublon (même ID).
// Quand un titre apparaît plusieurs fois, ses sources sont cumulées.
func Fusionner(listes ...[]Titre) []Titre {
	position := map[string]int{}
	var resultat []Titre
	for _, liste := range listes {
		for _, t := range liste {
			if t.ID == "" {
				continue // piste locale ou indisponible
			}
			if i, deja := position[t.ID]; deja {
				for _, s := range t.Sources {
					if !resultat[i].A(s) {
						resultat[i].Sources = append(resultat[i].Sources, s)
					}
				}
				if resultat[i].AjouteLe.IsZero() {
					resultat[i].AjouteLe = t.AjouteLe
				}
				continue
			}
			position[t.ID] = len(resultat)
			t.Sources = append([]string(nil), t.Sources...) // copie : on ne modifie pas la liste d'origine
			resultat = append(resultat, t)
		}
	}
	return resultat
}
