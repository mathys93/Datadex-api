// Datadex : un site qui affiche tes vraies écoutes Spotify.
//
// Lancement, depuis la racine du projet :
//
//	go run .
//
// puis ouvrir http://127.0.0.1:8080
package main

import (
	"context"
	"embed"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"datadex/config"
	"datadex/serveur"
)

// Les templates et le CSS sont inclus dans l'exécutable : il fonctionne
// même lancé depuis un autre dossier.
//
//go:embed templates static
var site embed.FS

func main() {
	if err := config.ChargerEnv(".env"); err != nil {
		log.Printf("fichier .env non lu (%v) : on utilise les variables d'environnement", err)
	}
	cfg := serveur.Config{
		ClientID:     os.Getenv("SPOTIFY_CLIENT_ID"),
		ClientSecret: os.Getenv("SPOTIFY_CLIENT_SECRET"),
		RedirectURI:  valeur("SPOTIFY_REDIRECT_URI", "http://127.0.0.1:8080/callback"),
	}
	if cfg.ClientID == "" || cfg.ClientSecret == "" {
		log.Fatal("SPOTIFY_CLIENT_ID et SPOTIFY_CLIENT_SECRET doivent être remplis dans le fichier .env (voir README)")
	}
	adresse := valeur("ADRESSE", "127.0.0.1:8080")

	// ctx est annulé par Ctrl+C : les tâches de fond (renouvellement des
	// tokens, collecte des écoutes) s'arrêtent proprement.
	ctx, arreter := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer arreter()

	s, err := serveur.Nouveau(ctx, cfg, site, "data")
	if err != nil {
		log.Fatal(err)
	}

	srv := &http.Server{
		Addr:              adresse,
		Handler:           s.Routes(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		log.Printf("Datadex démarré : http://%s", adresse)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatal(err)
		}
	}()

	<-ctx.Done()
	log.Println("arrêt du serveur…")
	fin, annuler := context.WithTimeout(context.Background(), 5*time.Second)
	defer annuler()
	srv.Shutdown(fin)
}

func valeur(cle, defaut string) string {
	if v := os.Getenv(cle); v != "" {
		return v
	}
	return defaut
}
