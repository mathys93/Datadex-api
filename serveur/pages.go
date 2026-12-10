package serveur

import (
	"log"
	"net/http"
	"regexp"
	"strings"
	"time"

	"datadex/bibliotheque"
	"datadex/spotify"
)

// Un identifiant Spotify : 22 caractères (lettres et chiffres).
var idValide = regexp.MustCompile(`^[A-Za-z0-9]{22}$`)

// ---------------------------------------------------------------------------
// GET / — accueil
// ---------------------------------------------------------------------------

func (s *Serveur) pageAccueil(w http.ResponseWriter, r *http.Request) {
	if !s.spotify.Connecte() {
		s.afficher(w, r, http.StatusOK, "accueil", Vue{"RedirectURI": s.config.RedirectURI})
		return
	}

	moi, err := s.spotify.Moi()
	if err != nil {
		s.erreurAPI(w, r, err)
		return
	}
	v := Vue{"Moi": moi}
	if len(moi.Images) > 0 {
		v["Avatar"] = moi.Images[0].URL
	}

	// Les sections sont indépendantes : si l'une échoue, les autres s'affichent.
	if recentes, err := s.spotify.EcoutesRecentes(); err == nil {
		vus := map[string]bool{}
		var titres []bibliotheque.Titre
		for _, e := range recentes {
			if !vus[e.Piste.ID] && len(titres) < 12 {
				vus[e.Piste.ID] = true
				titres = append(titres, bibliotheque.DepuisPiste(e.Piste))
			}
		}
		v["Recents"] = titres
		if len(recentes) > 0 {
			v["DerniereEcoute"] = recentes[0].EcouteLe
		}
	} else {
		log.Printf("accueil, écoutes récentes : %v", err)
	}
	if artistes, err := s.spotify.TopArtistes(spotify.PeriodeCourte, 12); err == nil {
		v["TopArtistes"] = artistes
	}
	if pistes, err := s.spotify.TopTitres(spotify.PeriodeCourte, 8); err == nil {
		v["TopTitres"] = depuisPistes(pistes, "")
	}
	if liste, err := s.collection(); err == nil {
		aimes := 0
		for _, t := range liste {
			if t.A(bibliotheque.SourceAime) {
				aimes++
			}
		}
		v["NbCollection"], v["NbAimes"] = len(liste), aimes
	}
	semaine := s.semaine(0)
	v["EcoutesSemaine"], v["MinutesSemaine"] = len(semaine.Ecoutes), minutes(semaine.Ecoutes)

	s.afficher(w, r, http.StatusOK, "accueil", v)
}

// ---------------------------------------------------------------------------
// GET /bibliotheque — la collection, avec recherche, filtres et pagination
// ---------------------------------------------------------------------------

func (s *Serveur) pageBibliotheque(w http.ResponseWriter, r *http.Request) {
	liste, err := s.collection()
	if err != nil {
		s.erreurAPI(w, r, err)
		return
	}
	q := r.URL.Query()
	f := bibliotheque.LireFiltres(q)
	resultats := bibliotheque.Appliquer(liste, f)

	s.afficher(w, r, http.StatusOK, "bibliotheque", Vue{
		"Filtres":    f,
		"Decennies":  bibliotheque.Decennies(liste),
		"Total":      len(liste),
		"Pagination": bibliotheque.Paginer(resultats, q, "/bibliotheque"),
	})
}

// ---------------------------------------------------------------------------
// GET /recherche?q=... — résultats d'une recherche (titre, artiste, album)
// ---------------------------------------------------------------------------

func (s *Serveur) pageRecherche(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	texte := strings.TrimSpace(q.Get("q"))
	v := Vue{"Recherche": texte}
	if texte != "" {
		liste, err := s.collection()
		if err != nil {
			s.erreurAPI(w, r, err)
			return
		}
		resultats := bibliotheque.Rechercher(liste, texte)
		v["Pagination"] = bibliotheque.Paginer(resultats, q, "/recherche")

		// Les artistes trouvés, pour les afficher en haut des résultats.
		artistes := map[string]bool{}
		var trouves []bibliotheque.Titre
		for _, t := range resultats {
			if t.ArtisteID != "" && !artistes[t.ArtisteID] && bibliotheque.Correspond(bibliotheque.Titre{Artistes: t.Artistes[:1]}, bibliotheque.Mots(texte)) {
				artistes[t.ArtisteID] = true
				trouves = append(trouves, t)
			}
		}
		if len(trouves) > 6 {
			trouves = trouves[:6]
		}
		v["Artistes"] = trouves
	}
	s.afficher(w, r, http.StatusOK, "recherche", v)
}

// ---------------------------------------------------------------------------
// GET /titre/{id} — détails d'un titre
// ---------------------------------------------------------------------------

func (s *Serveur) pageTitre(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !idValide.MatchString(id) {
		s.erreur(w, r, http.StatusNotFound, "Titre introuvable", "Cet identifiant de titre n'est pas valide.")
		return
	}
	piste, err := s.spotify.Piste(id)
	if err != nil {
		s.erreurAPI(w, r, err)
		return
	}
	titre := bibliotheque.DepuisPiste(piste)
	v := Vue{"Titre": titre, "Piste": piste}

	// Infos tirées de la bibliothèque et de l'historique du compte.
	if s.spotify.Connecte() {
		if liste, err := s.collection(); err == nil {
			for _, t := range liste {
				if t.ID == id {
					v["DansBibliotheque"] = t
				}
			}
		}
		if historique, err := s.stockage.Historique.Tout(); err == nil {
			nb := 0
			var derniere time.Time
			for _, e := range historique {
				if e.ID == id {
					nb++
					derniere = e.EcouteLe
				}
			}
			v["NbEcoutes"], v["DerniereEcoute"] = nb, derniere
		}
	}
	s.afficher(w, r, http.StatusOK, "titre", v)
}

// ---------------------------------------------------------------------------
// GET /album/{id}
// ---------------------------------------------------------------------------

func (s *Serveur) pageAlbum(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !idValide.MatchString(id) {
		s.erreur(w, r, http.StatusNotFound, "Album introuvable", "Cet identifiant d'album n'est pas valide.")
		return
	}
	album, err := s.spotify.Album(id)
	if err != nil {
		s.erreurAPI(w, r, err)
		return
	}
	// Les pistes d'un album ne contiennent pas l'album : on le recopie.
	titres := make([]bibliotheque.Titre, 0, len(album.Pistes.Items))
	dureeTotale := 0
	for _, p := range album.Pistes.Items {
		p.Album = album.AlbumResume
		titres = append(titres, bibliotheque.DepuisPiste(p))
		dureeTotale += p.DureeMs
	}
	var image string
	if len(album.Images) > 0 {
		image = album.Images[0].URL
	}
	s.afficher(w, r, http.StatusOK, "album", Vue{
		"Album": album, "Titres": titres, "Image": image,
		"DureeTotale": (dureeTotale + 30000) / 60000,
	})
}

// ---------------------------------------------------------------------------
// GET /artiste/{id}
// ---------------------------------------------------------------------------

func (s *Serveur) pageArtiste(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !idValide.MatchString(id) {
		s.erreur(w, r, http.StatusNotFound, "Artiste introuvable", "Cet identifiant d'artiste n'est pas valide.")
		return
	}
	artiste, err := s.spotify.Artiste(id)
	if err != nil {
		s.erreurAPI(w, r, err)
		return
	}
	v := Vue{"Artiste": artiste}
	if len(artiste.Images) > 0 {
		v["Image"] = artiste.Images[0].URL
	}
	if albums, err := s.spotify.AlbumsArtiste(id); err == nil {
		v["Albums"] = albums
	} else {
		log.Printf("albums de l'artiste : %v", err)
	}

	// Les titres de cet artiste présents dans la bibliothèque du compte.
	if s.spotify.Connecte() {
		if liste, err := s.collection(); err == nil {
			var siens []bibliotheque.Titre
			for _, t := range liste {
				if t.ArtisteID == id || contient(t.Artistes, artiste.Nom) {
					siens = append(siens, t)
				}
			}
			v["MesTitres"] = siens
		}
	}
	s.afficher(w, r, http.StatusOK, "artiste", v)
}

func contient(liste []string, v string) bool {
	for _, x := range liste {
		if x == v {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------------------
// Favoris (FT4) : liste commune, enregistrée dans data/favoris.json
// ---------------------------------------------------------------------------

func (s *Serveur) pageFavoris(w http.ResponseWriter, r *http.Request) {
	liste, err := s.stockage.Favoris.Liste()
	if err != nil {
		log.Printf("favoris : %v", err)
		s.erreur(w, r, http.StatusInternalServerError, "Favoris illisibles", "Le fichier des favoris n'a pas pu être lu.")
		return
	}
	s.afficher(w, r, http.StatusOK, "favoris", Vue{
		"Pagination": bibliotheque.Paginer(liste, r.URL.Query(), "/favoris"),
	})
}

func (s *Serveur) ajouterFavori(w http.ResponseWriter, r *http.Request) {
	id := r.FormValue("id")
	retour := adresseRetour(r.FormValue("retour"), "/favoris")
	if !idValide.MatchString(id) {
		s.erreur(w, r, http.StatusBadRequest, "Favori invalide", "Ce titre n'existe pas.")
		return
	}
	titre, err := s.trouverTitre(id)
	if err != nil {
		s.erreurAPI(w, r, err)
		return
	}
	if err := s.stockage.Favoris.Ajouter(titre); err != nil {
		log.Printf("favoris : %v", err)
		s.erreur(w, r, http.StatusInternalServerError, "Favori non enregistré", "Le fichier des favoris n'a pas pu être modifié.")
		return
	}
	http.Redirect(w, r, retour, http.StatusSeeOther)
}

func (s *Serveur) supprimerFavori(w http.ResponseWriter, r *http.Request) {
	retour := adresseRetour(r.FormValue("retour"), "/favoris")
	if err := s.stockage.Favoris.Supprimer(r.FormValue("id")); err != nil {
		log.Printf("favoris : %v", err)
		s.erreur(w, r, http.StatusInternalServerError, "Favori non supprimé", "Le fichier des favoris n'a pas pu être modifié.")
		return
	}
	http.Redirect(w, r, retour, http.StatusSeeOther)
}

// ---------------------------------------------------------------------------
// GET /a-propos
// ---------------------------------------------------------------------------

func (s *Serveur) pageAPropos(w http.ResponseWriter, r *http.Request) {
	s.afficher(w, r, http.StatusOK, "a-propos", nil)
}
