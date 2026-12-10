// Package serveur contient le site web : les routes, les pages et la gestion
// des erreurs. Les pages sont des templates HTML (html/template) remplis côté
// Go : aucune donnée n'est manipulée en JavaScript.
package serveur

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"log"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"datadex/bibliotheque"
	"datadex/spotify"
	"datadex/stockage"
)

// Config : les réglages lus dans le fichier .env.
type Config struct {
	ClientID     string
	ClientSecret string
	RedirectURI  string // doit être déclarée dans le dashboard Spotify
}

// Serveur regroupe tout ce dont les pages ont besoin.
type Serveur struct {
	config   Config
	spotify  *spotify.Client
	stockage *stockage.Stockage
	pages    map[string]*template.Template
	statique fs.FS

	// Renouvellement automatique du token du compte : on garde de quoi
	// l'arrêter à la déconnexion.
	muCompte      sync.Mutex
	arreterCompte context.CancelFunc
	ctx           context.Context

	// La bibliothèque est gardée en mémoire quelques minutes, pour ne pas
	// redemander des centaines de titres à Spotify à chaque clic.
	muCache   sync.Mutex
	cache     []bibliotheque.Titre
	cacheDate time.Time
}

// Nouveau prépare le serveur : lit les templates et reconnecte le compte
// Spotify enregistré lors d'un lancement précédent.
func Nouveau(ctx context.Context, cfg Config, site fs.FS, dossierDonnees string) (*Serveur, error) {
	s := &Serveur{
		config:   cfg,
		spotify:  spotify.NouveauClient(cfg.ClientID, cfg.ClientSecret),
		stockage: stockage.Ouvrir(dossierDonnees),
		ctx:      ctx,
	}
	var err error
	if s.pages, err = chargerTemplates(site); err != nil {
		return nil, err
	}
	if s.statique, err = fs.Sub(site, "static"); err != nil {
		return nil, err
	}

	// Token « application » : renouvelé automatiquement toutes les ~59 min.
	s.spotify.Tokens().DemarrerRenouvellementAuto(ctx)

	// Compte déjà connecté lors d'un lancement précédent ?
	if session, err := s.stockage.Session.Lire(); err == nil && session.RefreshToken != "" {
		s.brancherCompte(spotify.TokensUtilisateur{Rafraichissement: session.RefreshToken})
		log.Printf("compte Spotify « %s » reconnecté", session.Nom)
	}

	go s.collecterEcoutes(ctx)
	return s, nil
}

// Routes : la liste de toutes les adresses du site.
func (s *Serveur) Routes() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /{$}", s.pageAccueil)
	mux.HandleFunc("GET /bibliotheque", s.pageBibliotheque)
	mux.HandleFunc("GET /recherche", s.pageRecherche)
	mux.HandleFunc("GET /titre/{id}", s.pageTitre)
	mux.HandleFunc("GET /album/{id}", s.pageAlbum)
	mux.HandleFunc("GET /artiste/{id}", s.pageArtiste)
	mux.HandleFunc("GET /favoris", s.pageFavoris)
	mux.HandleFunc("POST /favoris/ajouter", s.ajouterFavori)
	mux.HandleFunc("POST /favoris/supprimer", s.supprimerFavori)
	mux.HandleFunc("GET /recap", s.pageRecap)
	mux.HandleFunc("GET /communaute", s.pageCommunaute)
	mux.HandleFunc("POST /communaute/supprimer", s.supprimerProfil)
	mux.HandleFunc("GET /a-propos", s.pageAPropos)

	mux.HandleFunc("GET /connexion", s.connexion)
	mux.HandleFunc("GET /callback", s.callback)
	mux.HandleFunc("POST /deconnexion", s.deconnexion)

	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServerFS(s.statique)))

	// Toute autre adresse : page 404.
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		s.erreur(w, r, http.StatusNotFound, "Page introuvable", "Cette adresse n'existe pas sur Datadex.")
	})

	return s.journal(s.recuperer(mux))
}

// ---------------------------------------------------------------------------
// Middlewares
// ---------------------------------------------------------------------------

// recuperer attrape une panique dans une page : le visiteur voit une page
// d'erreur 500 et le serveur, lui, continue de tourner.
func (s *Serveur) recuperer(suivant http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if p := recover(); p != nil {
				log.Printf("PANIQUE sur %s : %v", r.URL.Path, p)
				s.erreur(w, r, http.StatusInternalServerError, "Oups", "Une erreur inattendue s'est produite. Réessaie dans un instant.")
			}
		}()
		suivant.ServeHTTP(w, r)
	})
}

// journal affiche chaque requête dans le terminal.
func (s *Serveur) journal(suivant http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		debut := time.Now()
		suivant.ServeHTTP(w, r)
		if !strings.HasPrefix(r.URL.Path, "/static/") {
			log.Printf("%s %s (%s)", r.Method, r.URL.RequestURI(), time.Since(debut).Round(time.Millisecond))
		}
	})
}

// ---------------------------------------------------------------------------
// Affichage
// ---------------------------------------------------------------------------

// Vue : les données envoyées à un template.
type Vue map[string]any

// afficher remplit le template de la page. On écrit d'abord dans un tampon :
// si le template plante à mi-chemin, le visiteur reçoit une vraie page
// d'erreur au lieu d'une page coupée en deux.
func (s *Serveur) afficher(w http.ResponseWriter, r *http.Request, statut int, page string, v Vue) {
	t, ok := s.pages[page]
	if !ok {
		log.Printf("template inconnu : %s", page)
		http.Error(w, "Erreur interne", http.StatusInternalServerError)
		return
	}
	if v == nil {
		v = Vue{}
	}
	v["Page"] = page
	v["Connecte"] = s.spotify.Connecte()
	v["URL"] = r.URL.RequestURI()
	v["Requete"] = r.URL.Query()
	v["RechercheEnTete"] = ""
	if page == "recherche" {
		v["RechercheEnTete"] = r.URL.Query().Get("q")
	}
	if session, err := s.stockage.Session.Lire(); err == nil {
		v["NomCompte"] = session.Nom
	}
	if _, ok := v["Favoris"]; !ok {
		v["Favoris"] = s.stockage.Favoris.IDs()
	}
	v["AnneeActuelle"] = time.Now().Year()

	var tampon bytes.Buffer
	if err := t.ExecuteTemplate(&tampon, "base", v); err != nil {
		log.Printf("template %s : %v", page, err)
		if page != "erreur" {
			s.erreur(w, r, http.StatusInternalServerError, "Oups", "La page n'a pas pu être affichée.")
		} else {
			http.Error(w, "Erreur interne", http.StatusInternalServerError)
		}
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(statut)
	tampon.WriteTo(w)
}

// erreur affiche la page d'erreur avec le bon code HTTP.
func (s *Serveur) erreur(w http.ResponseWriter, r *http.Request, statut int, titre, message string) {
	s.afficher(w, r, statut, "erreur", Vue{
		"Titre": titre, "Code": statut, "Message": message,
		"ProposerConnexion": statut == http.StatusUnauthorized,
	})
}

// erreurAPI choisit la bonne page selon l'erreur renvoyée par le client Spotify.
func (s *Serveur) erreurAPI(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, spotify.ErrIntrouvable):
		s.erreur(w, r, http.StatusNotFound, "Introuvable", "Spotify ne connaît pas cet élément. Le lien est peut-être faux.")
	case errors.Is(err, spotify.ErrNonConnecte):
		s.erreur(w, r, http.StatusUnauthorized, "Connecte ton compte Spotify",
			"Cette page affiche tes vraies données d'écoute : connecte d'abord ton compte Spotify.")
	case errors.Is(err, spotify.ErrSessionExpiree):
		s.debrancherCompte()
		s.erreur(w, r, http.StatusUnauthorized, "Session Spotify expirée",
			"Spotify a refusé l'accès au compte (accès retiré ou mot de passe changé). Reconnecte-le.")
	default:
		log.Printf("API Spotify : %v", err)
		s.erreur(w, r, http.StatusServiceUnavailable, "Spotify ne répond pas",
			"Le service Spotify est indisponible pour le moment. Réessaie dans quelques instants.")
	}
}

// ---------------------------------------------------------------------------
// Templates
// ---------------------------------------------------------------------------

var nomsPages = []string{
	"accueil", "bibliotheque", "recherche", "titre", "album", "artiste",
	"favoris", "recap", "communaute", "a-propos", "erreur",
}

func chargerTemplates(site fs.FS) (map[string]*template.Template, error) {
	pages := map[string]*template.Template{}
	for _, nom := range nomsPages {
		t, err := template.New(nom).Funcs(fonctions).ParseFS(site,
			"templates/base.html", "templates/partiels.html", "templates/"+nom+".html")
		if err != nil {
			return nil, fmt.Errorf("template %s : %w", nom, err)
		}
		pages[nom] = t
	}
	return pages, nil
}

var moisCourts = []string{"janv.", "févr.", "mars", "avr.", "mai", "juin", "juil.", "août", "sept.", "oct.", "nov.", "déc."}
var joursLongs = []string{"dimanche", "lundi", "mardi", "mercredi", "jeudi", "vendredi", "samedi"}

// dateFr : 7 déc. 2026
func dateFr(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return fmt.Sprintf("%d %s %d", t.Day(), moisCourts[t.Month()-1], t.Year())
}

// Fonctions utilisables dans les templates.
var fonctions = template.FuncMap{
	"date":  dateFr,
	"plus":  func(a, b int) int { return a + b },
	"moins": func(a, b int) int { return a - b },
	"heure": func(t time.Time) string { return t.Local().Format("15:04") },
	"jour": func(t time.Time) string {
		t = t.Local()
		return fmt.Sprintf("%s %d %s", joursLongs[t.Weekday()], t.Day(), moisCourts[t.Month()-1])
	},
	"premiereLettre": func(s string) string {
		for _, r := range s {
			return strings.ToUpper(string(r))
		}
		return "?"
	},
	// dict permet de passer plusieurs valeurs à un sous-template :
	// {{template "favori" dict "Titre" . "Favoris" $.Favoris}}
	"dict": func(paires ...any) (map[string]any, error) {
		if len(paires)%2 != 0 {
			return nil, errors.New("dict : nombre d'arguments impair")
		}
		m := make(map[string]any, len(paires)/2)
		for i := 0; i < len(paires); i += 2 {
			cle, ok := paires[i].(string)
			if !ok {
				return nil, errors.New("dict : clé non textuelle")
			}
			m[cle] = paires[i+1]
		}
		return m, nil
	},
	"pathEscape": url.PathEscape,
	// annee : "2013-05-20" -> "2013"
	"annee": func(date string) string {
		if len(date) < 4 {
			return date
		}
		return date[:4]
	},
}

// adresseRetour vérifie qu'une adresse de retour reste sur notre site
// (sinon un lien piégé pourrait rediriger le visiteur ailleurs).
func adresseRetour(v, defaut string) string {
	if strings.HasPrefix(v, "/") && !strings.HasPrefix(v, "//") && !strings.HasPrefix(v, "/\\") {
		return v
	}
	return defaut
}
