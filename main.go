// DataDex : point d'entrée du site.
// Lancer depuis la racine du projet :  go run .
package main

import (
	"log"
	"net/http"
	"os"
	"time"

	"datadex/config"
	"datadex/donnees"
	"datadex/site"
)

func main() {
	// Les clés (Spotify, Ticketmaster) viennent du fichier .env.
	// Il ne sert pas encore aux pages, mais on le charge déjà.
	if err := config.ChargerEnv(".env"); err != nil {
		log.Printf("pas de fichier .env lu : %v", err)
	}

	catalogue, err := donnees.Charger("artistes.json")
	if err != nil {
		log.Fatal(err) // sans catalogue, le site n'a rien à montrer : on s'arrête
	}

	srv, err := site.Nouveau(catalogue, "templates")
	if err != nil {
		log.Fatal("templates : ", err)
	}

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	serveur := &http.Server{
		Addr:              ":" + port,
		Handler:           srv.Routes(),
		ReadHeaderTimeout: 5 * time.Second, // évite qu'un client lent bloque le serveur
	}
	log.Printf("DataDex : %d artistes chargés, site sur http://localhost:%s", len(catalogue.Artistes), port)
	log.Fatal(serveur.ListenAndServe())
}
