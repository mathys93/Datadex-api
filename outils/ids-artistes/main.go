// Outil de développement : trouve l'id Spotify de chaque artiste de la liste
// ci-dessous et écrit le fichier artistes.json à la racine du projet.
//
// On ne le lance qu'une fois (ou quand on change la liste) :
//
//	go run ./outils/ids-artistes
//
// IMPORTANT : cet outil utilise l'endpoint /search de Spotify, uniquement pour
// éviter de copier 40 ids à la main. Le site, lui, n'utilise JAMAIS la
// recherche de l'API : il lit artistes.json, puis fait sa propre recherche en Go.
package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"datadex/config"
	"datadex/spotify"
)

// La liste à modifier : genre -> noms d'artistes.
// L'ordre des genres est celui qu'on verra dans le filtre du site.
var liste = []struct {
	Genre    string
	Artistes []string
}{
	{"Rap US", []string{"Kendrick Lamar", "J. Cole", "Travis Scott", "Drake", "Nicki Minaj", "21 Savage", "Tyler, The Creator", "Megan Thee Stallion", "Doja Cat", "Lil Baby"}},
	{"Rap FR", []string{"Jul", "Ninho", "PNL", "Damso", "SCH", "Orelsan", "Booba", "Nekfeu"}},
	{"Pop", []string{"Taylor Swift", "The Weeknd", "Dua Lipa", "Billie Eilish", "Ariana Grande", "Harry Styles"}},
	{"R&B", []string{"SZA", "Frank Ocean", "Beyoncé", "Rihanna", "Usher"}},
	{"Rock", []string{"Arctic Monkeys", "Queen", "Nirvana", "Red Hot Chili Peppers", "The Strokes", "Linkin Park"}},
	{"Electro", []string{"Daft Punk", "Justice", "David Guetta", "Calvin Harris", "Avicii", "Kavinsky"}},
}

// Une ligne du fichier artistes.json.
type ArtisteListe struct {
	Genre string `json:"genre"`
	Nom   string `json:"nom"`
	ID    string `json:"id"`
}

// Réponse de /search?type=artist : { "artists": { "items": [ {...} ] } }
type reponseRecherche struct {
	Artists struct {
		Items []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"items"`
	} `json:"artists"`
}

func main() {
	if err := config.ChargerEnv(".env"); err != nil {
		fmt.Println("✗ impossible de lire .env :", err)
		os.Exit(1)
	}
	client := spotify.NouveauClient(os.Getenv("SPOTIFY_CLIENT_ID"), os.Getenv("SPOTIFY_CLIENT_SECRET"))
	h := &http.Client{Timeout: 10 * time.Second}

	var resultat []ArtisteListe
	aVerifier := 0

	for _, groupe := range liste {
		fmt.Println("\n==", groupe.Genre)
		for _, nom := range groupe.Artistes {
			id, nomSpotify, err := chercher(client, h, nom)
			switch {
			case err != nil:
				fmt.Printf("  ✗ %-22s erreur : %v\n", nom, err)
				aVerifier++
				continue
			case !strings.EqualFold(nomSpotify, nom):
				// Spotify a renvoyé un nom différent : à vérifier à la main.
				fmt.Printf("  ? %-22s → %s (%s)  ← nom différent, à vérifier\n", nom, nomSpotify, id)
				aVerifier++
			default:
				fmt.Printf("  ✓ %-22s → %s\n", nom, id)
			}
			resultat = append(resultat, ArtisteListe{Genre: groupe.Genre, Nom: nomSpotify, ID: id})
		}
	}

	// On écrit le fichier joliment indenté (lisible et facile à modifier).
	donnees, err := json.MarshalIndent(resultat, "", "  ")
	if err != nil {
		fmt.Println("✗", err)
		os.Exit(1)
	}
	if err := os.WriteFile("artistes.json", append(donnees, '\n'), 0o644); err != nil {
		fmt.Println("✗ écriture impossible :", err)
		os.Exit(1)
	}
	fmt.Printf("\n%d artistes écrits dans artistes.json (%d à vérifier).\n", len(resultat), aVerifier)
}

// chercher renvoie l'id et le nom exact du premier artiste trouvé.
// Si un des 5 premiers résultats a exactement le bon nom, on prend celui-là.
func chercher(client *spotify.Client, h *http.Client, nom string) (string, string, error) {
	token, err := client.Tokens().Token()
	if err != nil {
		return "", "", err
	}
	adresse := "https://api.spotify.com/v1/search?type=artist&limit=5&q=" + url.QueryEscape(nom)

	for essai := 0; essai < 3; essai++ {
		req, _ := http.NewRequest(http.MethodGet, adresse, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rep, err := h.Do(req)
		if err != nil {
			return "", "", err
		}

		if rep.StatusCode == http.StatusTooManyRequests {
			// Trop de requêtes : on attend le temps demandé par Spotify.
			attente, _ := strconv.Atoi(rep.Header.Get("Retry-After"))
			rep.Body.Close()
			if attente < 1 {
				attente = 2
			}
			time.Sleep(time.Duration(attente) * time.Second)
			continue
		}
		if rep.StatusCode != http.StatusOK {
			rep.Body.Close()
			return "", "", fmt.Errorf("HTTP %d", rep.StatusCode)
		}

		var r reponseRecherche
		err = json.NewDecoder(rep.Body).Decode(&r)
		rep.Body.Close()
		if err != nil {
			return "", "", err
		}
		if len(r.Artists.Items) == 0 {
			return "", "", fmt.Errorf("aucun résultat")
		}
		for _, a := range r.Artists.Items {
			if strings.EqualFold(a.Name, nom) {
				return a.ID, a.Name, nil
			}
		}
		return r.Artists.Items[0].ID, r.Artists.Items[0].Name, nil
	}
	return "", "", fmt.Errorf("trop de requêtes, réessaie plus tard")
}
