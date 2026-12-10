// Package config lit la configuration du projet (clés d'API...).
package config

import (
	"bufio"
	"os"
	"strings"
)

// ChargerEnv lit un fichier .env (une ligne CLE=valeur par réglage)
// et range chaque valeur dans les variables d'environnement du programme.
// On la récupère ensuite avec os.Getenv("CLE").
//
// Exemple de fichier .env :
//
//	# commentaire
//	SPOTIFY_CLIENT_ID=abc123
//	SPOTIFY_CLIENT_SECRET=def456
//
// Une variable déjà définie dans le système n'est pas écrasée.
func ChargerEnv(chemin string) error {
	fichier, err := os.Open(chemin)
	if err != nil {
		return err // ex. : le fichier .env n'existe pas
	}
	defer fichier.Close()

	scanner := bufio.NewScanner(fichier) // lit le fichier ligne par ligne
	for scanner.Scan() {
		// TrimPrefix retire le « BOM » invisible que certains éditeurs
		// (Bloc-notes, PowerShell) ajoutent au début du fichier.
		ligne := strings.TrimSpace(strings.TrimPrefix(scanner.Text(), "\uFEFF"))

		// On ignore les lignes vides et les commentaires.
		if ligne == "" || strings.HasPrefix(ligne, "#") {
			continue
		}

		// "CLE=valeur" -> cle = "CLE", valeur = "valeur"
		cle, valeur, trouve := strings.Cut(ligne, "=")
		if !trouve {
			continue // ligne sans "=" : on l'ignore
		}
		cle = strings.TrimSpace(cle)
		valeur = strings.Trim(strings.TrimSpace(valeur), `"'`) // retire les guillemets éventuels

		if _, existe := os.LookupEnv(cle); !existe {
			os.Setenv(cle, valeur)
		}
	}
	return scanner.Err()
}
