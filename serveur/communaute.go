package serveur

import (
	"log"
	"math"
	"net/http"
	"sort"
	"time"

	"datadex/bibliotheque"
	"datadex/spotify"
	"datadex/stockage"
)

// Page communauté : trouver des gens qui écoutent la même musique.
// Chaque personne qui connecte son compte Spotify (« Ajouter un ami ») laisse
// son profil de goûts (top artistes et top titres) ; on le compare ensuite à
// celui du compte principal. Ce sont de vraies données Spotify.

const fraicheurProfil = 6 * time.Hour

// construireProfil lit les goûts d'un compte (6 derniers mois).
func construireProfil(c *spotify.Client, moi spotify.Utilisateur, proprietaire bool) (stockage.Profil, error) {
	p := stockage.Profil{ID: moi.ID, Nom: moi.Nom, Proprietaire: proprietaire, MisAJour: time.Now()}
	if p.Nom == "" {
		p.Nom = moi.ID
	}
	if len(moi.Images) > 0 {
		p.Image = moi.Images[0].URL
	}
	artistes, err := c.TopArtistes(spotify.PeriodeMoyenne, 50)
	if err != nil {
		return p, err
	}
	for _, a := range artistes {
		ap := stockage.ArtisteProfil{ID: a.ID, Nom: a.Nom}
		if len(a.Images) > 0 {
			ap.Image = a.Images[len(a.Images)/2].URL
		}
		p.Artistes = append(p.Artistes, ap)
	}
	pistes, err := c.TopTitres(spotify.PeriodeMoyenne, 50)
	if err != nil {
		return p, err
	}
	p.Titres = depuisPistes(pistes, "")
	return p, nil
}

// Compatibilite : un profil comparé au compte principal.
type Compatibilite struct {
	stockage.Profil
	Score           int
	ArtistesCommuns []stockage.ArtisteProfil
	TitresCommuns   []bibliotheque.Titre
}

func comparer(moi, autre stockage.Profil) Compatibilite {
	c := Compatibilite{Profil: autre}
	mesArtistes := map[string]bool{}
	for _, a := range moi.Artistes {
		mesArtistes[a.ID] = true
	}
	for _, a := range autre.Artistes {
		if mesArtistes[a.ID] {
			c.ArtistesCommuns = append(c.ArtistesCommuns, a)
		}
	}
	mesTitres := map[string]bool{}
	for _, t := range moi.Titres {
		mesTitres[t.ID] = true
	}
	for _, t := range autre.Titres {
		if mesTitres[t.ID] {
			c.TitresCommuns = append(c.TitresCommuns, t)
		}
	}
	// Part des artistes (et titres) en commun, rapportée à la plus petite liste.
	// La racine carrée rend visibles les petits recoupements : 10 artistes
	// communs sur 50, c'est déjà une vraie affinité.
	part := func(communs, a, b int) float64 {
		n := min(a, b)
		if n == 0 {
			return 0
		}
		return math.Sqrt(float64(communs) / float64(n))
	}
	score := 0.75*part(len(c.ArtistesCommuns), len(moi.Artistes), len(autre.Artistes)) +
		0.25*part(len(c.TitresCommuns), len(moi.Titres), len(autre.Titres))
	c.Score = int(math.Round(math.Min(1, score) * 100))
	return c
}

// GET /communaute
func (s *Serveur) pageCommunaute(w http.ResponseWriter, r *http.Request) {
	if !s.spotify.Connecte() {
		s.erreurAPI(w, r, spotify.ErrNonConnecte)
		return
	}
	session, _ := s.stockage.Session.Lire()
	profils, err := s.stockage.Profils.Tous()
	if err != nil {
		log.Printf("profils : %v", err)
	}

	// Le profil du compte principal est rafraîchi toutes les 6 heures.
	moi, ok := profils[session.UtilisateurID]
	if !ok || time.Since(moi.MisAJour) > fraicheurProfil {
		compte, err := s.spotify.Moi()
		if err != nil {
			s.erreurAPI(w, r, err)
			return
		}
		if moi, err = construireProfil(s.spotify, compte, true); err != nil {
			s.erreurAPI(w, r, err)
			return
		}
		s.stockage.Profils.Enregistrer(moi)
	}

	var autres []Compatibilite
	for id, p := range profils {
		if id != moi.ID {
			autres = append(autres, comparer(moi, p))
		}
	}
	sort.Slice(autres, func(i, j int) bool { return autres[i].Score > autres[j].Score })

	moiAffiche := moi
	if len(moiAffiche.Artistes) > 8 {
		moiAffiche.Artistes = moiAffiche.Artistes[:8]
	}
	s.afficher(w, r, http.StatusOK, "communaute", Vue{
		"Moi":    moiAffiche,
		"Autres": autres,
		"Ajoute": r.URL.Query().Get("ajoute"),
	})
}

// POST /communaute/supprimer : retire le profil d'un ami.
func (s *Serveur) supprimerProfil(w http.ResponseWriter, r *http.Request) {
	session, _ := s.stockage.Session.Lire()
	if id := r.FormValue("id"); id != "" && id != session.UtilisateurID {
		if err := s.stockage.Profils.Supprimer(id); err != nil {
			log.Printf("profils : %v", err)
		}
	}
	http.Redirect(w, r, "/communaute", http.StatusSeeOther)
}
