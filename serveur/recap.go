package serveur

import (
	"fmt"
	"log"
	"math"
	"net/http"
	"sort"
	"strconv"
	"time"

	"datadex/bibliotheque"
	"datadex/spotify"
	"datadex/stockage"
)

// Semaine : les écoutes enregistrées entre un lundi 00:00 et le lundi suivant.
type Semaine struct {
	Debut, Fin time.Time
	Ecoutes    []stockage.Ecoute
}

// debutSemaine : lundi 00:00 (heure locale) de la semaine qui contient t.
func debutSemaine(t time.Time) time.Time {
	t = t.Local()
	jour := (int(t.Weekday()) + 6) % 7 // lundi = 0 ... dimanche = 6
	return time.Date(t.Year(), t.Month(), t.Day()-jour, 0, 0, 0, 0, time.Local)
}

// semaine renvoie la semaine actuelle (decalage 0), la précédente (-1)...
func (s *Serveur) semaine(decalage int) Semaine {
	debut := debutSemaine(time.Now()).AddDate(0, 0, 7*decalage)
	sem := Semaine{Debut: debut, Fin: debut.AddDate(0, 0, 7)}
	tout, err := s.stockage.Historique.Tout()
	if err != nil {
		log.Printf("historique : %v", err)
	}
	for _, e := range tout {
		if !e.EcouteLe.Before(sem.Debut) && e.EcouteLe.Before(sem.Fin) {
			sem.Ecoutes = append(sem.Ecoutes, e)
		}
	}
	return sem
}

func minutes(ecoutes []stockage.Ecoute) int {
	ms := 0
	for _, e := range ecoutes {
		ms += e.DureeMs
	}
	return (ms + 30000) / 60000
}

// Classement : une ligne d'un top (titre ou artiste).
type Classement struct {
	ID, Nom, Detail, Image string
	Titre                  bibliotheque.Titre
	Ecoutes                int
	Largeur                int // largeur de la barre, en % du premier
}

// Barre : une colonne d'un graphique en barres dessiné en CSS.
type Barre struct {
	Libelle string
	Valeur  int
	Hauteur int // en % de la plus grande
	Info    string
	Max     bool
}

// GET /recap?semaine=-1 — le recap « wrapped » d'une semaine.
func (s *Serveur) pageRecap(w http.ResponseWriter, r *http.Request) {
	if !s.spotify.Connecte() {
		s.erreurAPI(w, r, spotify.ErrNonConnecte)
		return
	}
	s.releverEcoutes() // on récupère les dernières écoutes avant de calculer

	decalage, err := strconv.Atoi(r.URL.Query().Get("semaine"))
	if err != nil || decalage > 0 {
		decalage = 0
	}
	if decalage < -520 {
		decalage = -520
	}

	sem := s.semaine(decalage)
	avant := s.semaine(decalage - 1)
	v := Vue{
		"Debut":       sem.Debut,
		"DernierJour": sem.Fin.AddDate(0, 0, -1),
		"Decalage":    decalage,
		"Precedente":  fmt.Sprintf("/recap?semaine=%d", decalage-1),
		"NbEcoutes":   len(sem.Ecoutes),
	}
	if decalage < 0 {
		v["Suivante"] = fmt.Sprintf("/recap?semaine=%d", decalage+1)
	}
	if tout, err := s.stockage.Historique.Tout(); err == nil && len(tout) > 0 {
		v["DepuisLe"] = tout[0].EcouteLe
	}

	// Le vrai top Spotify des 4 dernières semaines (sert aussi pour les photos d'artistes).
	photos := map[string]string{}
	if artistes, err := s.spotify.TopArtistes(spotify.PeriodeCourte, 50); err == nil {
		for _, a := range artistes {
			if len(a.Images) > 0 {
				photos[a.ID] = a.Images[len(a.Images)/2].URL
			}
		}
		if len(artistes) > 6 {
			artistes = artistes[:6]
		}
		v["TopArtistesMois"] = artistes
	}
	if pistes, err := s.spotify.TopTitres(spotify.PeriodeCourte, 5); err == nil {
		v["TopTitresMois"] = depuisPistes(pistes, "")
	}

	if len(sem.Ecoutes) == 0 {
		s.afficher(w, r, http.StatusOK, "recap", v)
		return
	}

	// --- Totaux --------------------------------------------------------------
	v["Minutes"] = minutes(sem.Ecoutes)
	if m := minutes(avant.Ecoutes); m > 0 {
		evolution := int(math.Round(float64(v["Minutes"].(int)-m) / float64(m) * 100))
		v["Evolution"] = evolution
		v["EvolutionPositive"] = evolution >= 0
	}

	// --- Tops de la semaine ----------------------------------------------------
	parTitre := map[string]*Classement{}
	parArtiste := map[string]*Classement{}
	for _, e := range sem.Ecoutes {
		if c, ok := parTitre[e.ID]; ok {
			c.Ecoutes++
		} else {
			parTitre[e.ID] = &Classement{ID: e.ID, Nom: e.Nom, Detail: e.ArtistesTexte(), Image: e.Image, Titre: e.Titre, Ecoutes: 1}
		}
		cle := e.ArtisteID
		if cle == "" {
			continue
		}
		if c, ok := parArtiste[cle]; ok {
			c.Ecoutes++
		} else {
			image := photos[cle]
			if image == "" {
				image = e.Image
			}
			nom := ""
			if len(e.Artistes) > 0 {
				nom = e.Artistes[0]
			}
			parArtiste[cle] = &Classement{ID: cle, Nom: nom, Image: image, Ecoutes: 1}
		}
	}
	topTitres := classer(parTitre, 10)
	topArtistes := classer(parArtiste, 5)
	v["TopTitres"], v["TopArtistes"] = topTitres, topArtistes
	v["SonDeLaSemaine"] = topTitres[0]
	v["NbTitres"], v["NbArtistes"] = len(parTitre), len(parArtiste)
	titresTop := make([]bibliotheque.Titre, len(topTitres))
	for i, c := range topTitres {
		titresTop[i] = c.Titre
	}
	v["TitresTop"] = titresTop

	// Artistes jamais écoutés avant cette semaine.
	connus := map[string]bool{}
	if tout, err := s.stockage.Historique.Tout(); err == nil {
		for _, e := range tout {
			if e.EcouteLe.Before(sem.Debut) {
				connus[e.ArtisteID] = true
			}
		}
	}
	nouveaux := 0
	for id := range parArtiste {
		if !connus[id] {
			nouveaux++
		}
	}
	v["Nouveaux"] = nouveaux

	// --- Écoutes par jour et par heure ----------------------------------------
	var parJour [7]int
	var parHeure [24]int
	for _, e := range sem.Ecoutes {
		t := e.EcouteLe.Local()
		parJour[(int(t.Weekday())+6)%7]++
		parHeure[t.Hour()]++
	}
	nomsJours := []string{"Lun", "Mar", "Mer", "Jeu", "Ven", "Sam", "Dim"}
	jours, jourMax := barres(parJour[:], func(i int) string { return nomsJours[i] },
		func(i, n int) string { return fmt.Sprintf("%s : %d écoute%s", joursLongs[(i+1)%7], n, pluriel(n)) })
	heures, heureMax := barres(parHeure[:], func(i int) string {
		if i%6 == 0 {
			return fmt.Sprintf("%dh", i)
		}
		return ""
	}, func(i, n int) string { return fmt.Sprintf("%dh–%dh : %d écoute%s", i, i+1, n, pluriel(n)) })
	v["Jours"], v["Heures"] = jours, heures
	v["JourMax"] = joursLongs[(jourMax+1)%7]
	v["JourMaxValeur"] = parJour[jourMax]
	v["HeureFavorite"] = heureMax
	v["Moment"] = momentJournee(heureMax)
	v["Personnalite"], v["PersonnaliteTexte"] = personnalite(len(sem.Ecoutes), len(parArtiste), topArtistes[0].Ecoutes, heureMax, nouveaux)

	s.afficher(w, r, http.StatusOK, "recap", v)
}

// classer trie un classement par nombre d'écoutes et garde les n premiers.
func classer(m map[string]*Classement, n int) []Classement {
	liste := make([]Classement, 0, len(m))
	for _, c := range m {
		liste = append(liste, *c)
	}
	sort.Slice(liste, func(i, j int) bool {
		if liste[i].Ecoutes != liste[j].Ecoutes {
			return liste[i].Ecoutes > liste[j].Ecoutes
		}
		return liste[i].Nom < liste[j].Nom
	})
	if len(liste) > n {
		liste = liste[:n]
	}
	for i := range liste {
		liste[i].Largeur = liste[i].Ecoutes * 100 / liste[0].Ecoutes
	}
	return liste
}

// barres prépare un graphique : hauteur de chaque barre en % de la plus haute.
func barres(valeurs []int, libelle func(int) string, info func(int, int) string) ([]Barre, int) {
	max, iMax := 0, 0
	for i, n := range valeurs {
		if n > max {
			max, iMax = n, i
		}
	}
	liste := make([]Barre, len(valeurs))
	for i, n := range valeurs {
		h := 0
		if max > 0 {
			h = n * 100 / max
		}
		liste[i] = Barre{Libelle: libelle(i), Valeur: n, Hauteur: h, Info: info(i, n), Max: i == iMax && n > 0}
	}
	return liste, iMax
}

func pluriel(n int) string {
	if n > 1 {
		return "s"
	}
	return ""
}

func momentJournee(h int) string {
	switch {
	case h < 5:
		return "Les nuits sont faites pour ça."
	case h < 12:
		return "Rien de tel pour bien commencer la journée."
	case h < 18:
		return "La bande-son de tes après-midis."
	default:
		return "Ta musique du soir."
	}
}

// personnalite donne un « profil » à la semaine, à partir de vraies statistiques.
func personnalite(ecoutes, artistes, ecoutesTopArtiste, heure, nouveaux int) (string, string) {
	partTop := float64(ecoutesTopArtiste) / float64(ecoutes)
	variete := float64(artistes) / float64(ecoutes)
	switch {
	case heure >= 22 || heure < 5:
		return "Oiseau de nuit", "Ta musique sort quand tout le monde dort."
	case partTop > 0.4:
		return "Fan inconditionnel", fmt.Sprintf("%d%% de tes écoutes pour un seul artiste.", int(partTop*100))
	case nouveaux >= 5:
		return "Explorateur", fmt.Sprintf("%d nouveaux artistes découverts cette semaine.", nouveaux)
	case variete > 0.6:
		return "Touche-à-tout", fmt.Sprintf("%d artistes différents en %d écoutes.", artistes, ecoutes)
	case heure < 10:
		return "Lève-tôt", "Ta journée commence en musique."
	default:
		return "Fidèle au groove", "Tu sais ce que tu aimes, et tu l'écoutes."
	}
}
