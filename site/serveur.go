// Package site contient le serveur web : les routes, les pages et les erreurs.
package site

import (
	"bytes"
	"html/template"
	"log"
	"net/http"
	"path/filepath"

	"datadex/donnees"
)

// Serveur regroupe ce dont les pages ont besoin.
type Serveur struct {
	catalogue *donnees.Catalogue
	pages     map[string]*template.Template // une entrée par page : "accueil", "a-propos"...
}

// Page est ce qu'on donne à chaque template.
type Page struct {
	Titre   string // titre de l'onglet
	Menu    string // lien du menu à mettre en surbrillance
	Donnees any    // contenu propre à la page
}

// Erreur est le contenu de la page d'erreur.
type Erreur struct {
	Code    int
	Titre   string
	Message string
}

// listePages : chaque page = base.html (en-tête + pied) + son propre fichier.
var listePages = []string{"accueil", "a-propos", "erreur"}

// Nouveau lit tous les templates au démarrage.
// S'il y a une faute dans un template, on le sait tout de suite, pas pendant une visite.
func Nouveau(cat *donnees.Catalogue, dossier string) (*Serveur, error) {
	s := &Serveur{catalogue: cat, pages: map[string]*template.Template{}}
	for _, nom := range listePages {
		t, err := template.New("base.html").Funcs(fonctions).ParseFiles(
			filepath.Join(dossier, "base.html"),
			filepath.Join(dossier, nom+".html"),
		)
		if err != nil {
			return nil, err
		}
		s.pages[nom] = t
	}
	return s, nil
}

// Routes associe chaque adresse à sa fonction.
// Depuis Go 1.22, on peut écrire la méthode (GET) directement dans le motif.
func (s *Serveur) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.Dir("static"))))
	mux.HandleFunc("GET /{$}", s.accueil) // {$} = exactement "/", pas "/nimportequoi"
	mux.HandleFunc("GET /a-propos", s.aPropos)
	mux.HandleFunc("/", s.nonTrouvee) // tout le reste : 404
	return s.recuperer(mux)
}

func (s *Serveur) accueil(w http.ResponseWriter, r *http.Request) {
	s.afficher(w, http.StatusOK, "accueil", Page{Titre: "Accueil", Menu: "accueil", Donnees: s.catalogue})
}

func (s *Serveur) aPropos(w http.ResponseWriter, r *http.Request) {
	s.afficher(w, http.StatusOK, "a-propos", Page{Titre: "À propos", Menu: "a-propos", Donnees: s.catalogue})
}

func (s *Serveur) nonTrouvee(w http.ResponseWriter, r *http.Request) {
	s.erreur(w, http.StatusNotFound, "Cette page n'existe pas",
		"L'adresse est peut-être mal tapée, ou cet album n'est pas dans la collection.")
}

// erreur affiche la page d'erreur avec le bon code HTTP (404, 500, 503...).
func (s *Serveur) erreur(w http.ResponseWriter, code int, titre, message string) {
	s.afficher(w, code, "erreur", Page{
		Titre:   titre,
		Donnees: Erreur{Code: code, Titre: titre, Message: message},
	})
}

// afficher remplit un template et l'envoie au navigateur.
// On écrit d'abord dans un tampon (buf) : si le template plante à mi-chemin,
// le visiteur reçoit une vraie page d'erreur et pas une moitié de page.
func (s *Serveur) afficher(w http.ResponseWriter, code int, nom string, p Page) {
	var buf bytes.Buffer
	if err := s.pages[nom].ExecuteTemplate(&buf, "base", p); err != nil {
		log.Printf("template %s : %v", nom, err)
		if nom != "erreur" {
			s.erreur(w, http.StatusInternalServerError, "Petit souci de notre côté",
				"La page n'a pas pu être affichée. Réessaie dans un instant.")
			return
		}
		http.Error(w, "Erreur interne du serveur", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(code)
	buf.WriteTo(w)
}

// recuperer est un "filet de sécurité" placé devant toutes les routes :
// si une fonction panique, le serveur ne s'arrête pas, il renvoie une page 500.
func (s *Serveur) recuperer(suivant http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if p := recover(); p != nil {
				log.Printf("panique sur %s : %v", r.URL.Path, p)
				s.erreur(w, http.StatusInternalServerError, "Petit souci de notre côté",
					"Une erreur inattendue s'est produite. Réessaie dans un instant.")
			}
		}()
		suivant.ServeHTTP(w, r)
	})
}
