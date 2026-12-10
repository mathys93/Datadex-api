// Programme d'exploration de l'API Spotify.
//
// Il vérifie, avant d'intégrer Spotify au site :
//   - que les identifiants du fichier .env sont bons (on obtient un token) ;
//   - que le token se renouvelle bien ;
//   - que 4 endpoints répondent : /artists/{id}, /artists/{id}/albums,
//     /albums/{id} et /tracks/{id} ;
//   - qu'un id inexistant donne bien une erreur « introuvable ».
//
// Lancement, depuis la racine du projet (le fichier .env doit y être) :
//
//	go run ./exploration/spotify
package main

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"datadex/config"
	"datadex/spotify"
)

// Daft Punk sur Spotify (l'id est à la fin de l'adresse de la page artiste).
const idDaftPunk = "4tZwfgrHOc3mvqYlEYSvVi"

func main() {
	// --- 1. Lire les identifiants ------------------------------------------
	titreSection("1. Lecture du fichier .env")
	if err := config.ChargerEnv(".env"); err != nil {
		arreter("impossible de lire .env : %v\n  → crée le fichier .env à la racine du projet", err)
	}
	clientID := os.Getenv("SPOTIFY_CLIENT_ID")
	clientSecret := os.Getenv("SPOTIFY_CLIENT_SECRET")
	if clientID == "" || clientSecret == "" {
		arreter("SPOTIFY_CLIENT_ID ou SPOTIFY_CLIENT_SECRET est vide dans .env")
	}
	fmt.Println("  ✓ identifiants trouvés (Client ID :", masquer(clientID)+")")

	client := spotify.NouveauClient(clientID, clientSecret)

	// --- 2. Obtenir un token ------------------------------------------------
	titreSection("2. Demande d'un token")
	token, err := client.Tokens().Token()
	if err != nil {
		arreter("%v", err)
	}
	fmt.Println("  ✓ token :", masquer(token))
	fmt.Println("  ✓ valable jusqu'à :", client.Tokens().ExpireLe().Format("15:04:05"))

	// --- 3. Simuler une expiration ------------------------------------------
	// On ne va pas attendre 1 h : on « oublie » le token pour vérifier
	// que le programme en redemande bien un tout seul.
	titreSection("3. Simulation d'expiration")
	client.Tokens().Invalider()
	nouveau, err := client.Tokens().Token()
	if err != nil {
		arreter("%v", err)
	}
	fmt.Println("  ✓ nouveau token :", masquer(nouveau))

	// --- 4. Les endpoints ---------------------------------------------------
	titreSection("4. GET /artists/{id}")
	artiste, err := client.Artiste(idDaftPunk)
	if err != nil {
		arreter("%v", err)
	}
	fmt.Printf("  ✓ %s | popularité %d | %d abonnés | genres : %s\n",
		artiste.Nom, artiste.Popularite, artiste.Abonnes.Total, strings.Join(artiste.Genres, ", "))

	titreSection("5. GET /artists/{id}/albums")
	albums, err := client.AlbumsArtiste(idDaftPunk)
	if err != nil {
		arreter("%v", err)
	}
	fmt.Printf("  ✓ %d albums reçus :\n", len(albums))
	for _, a := range albums {
		fmt.Printf("    - %-40s | %-11s | %s\n", a.Nom, a.Type, a.DateSortie)
	}
	if len(albums) == 0 {
		arreter("aucun album : impossible de tester la suite")
	}

	titreSection("6. GET /albums/{id}")
	album, err := client.Album(albums[0].ID)
	if err != nil {
		arreter("%v", err)
	}
	fmt.Printf("  ✓ %s (%s) | label : %s | %d pistes\n", album.Nom, album.DateSortie, album.Label, album.NbPistes)
	if len(album.Pistes.Items) == 0 {
		arreter("album sans pistes : impossible de tester /tracks")
	}

	titreSection("7. GET /tracks/{id}")
	piste, err := client.Piste(album.Pistes.Items[0].ID)
	if err != nil {
		arreter("%v", err)
	}
	fmt.Printf("  ✓ %s | %s | explicite : %v | popularité %d\n",
		piste.Nom, duree(piste.DureeMs), piste.Explicite, piste.Popularite)

	// --- 5. Erreur volontaire -----------------------------------------------
	titreSection("8. Test d'erreur : artiste inexistant")
	_, err = client.Artiste("0000000000000000000000")
	if errors.Is(err, spotify.ErrIntrouvable) {
		fmt.Println("  ✓ erreur bien reconnue comme « introuvable » (future page 404)")
	} else {
		fmt.Println("  ✗ réponse inattendue :", err)
	}

	titreSection("Bilan")
	fmt.Println("  Token et endpoints Spotify fonctionnent.")
}

// ---------------------------------------------------------------------------

func titreSection(texte string) {
	fmt.Println()
	fmt.Println("== " + texte)
}

// arreter affiche l'erreur et quitte le programme avec un code d'échec.
func arreter(format string, args ...any) {
	fmt.Printf("  ✗ "+format+"\n", args...)
	os.Exit(1)
}

// masquer n'affiche que le début d'un secret : on ne l'écrit jamais en entier.
func masquer(secret string) string {
	if len(secret) <= 6 {
		return "******"
	}
	return secret[:6] + "…"
}

// duree transforme 337000 millisecondes en "5:37".
func duree(ms int) string {
	s := ms / 1000
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}
