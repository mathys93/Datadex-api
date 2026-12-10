package stockage

import (
	"path/filepath"
	"slices"
	"sort"
	"time"

	"datadex/bibliotheque"
)

// ---------------------------------------------------------------- Favoris

// Favoris : la liste commune à tous les visiteurs (FT4).
type Favoris struct {
	f *Fichier[[]bibliotheque.Titre]
}

func (fv Favoris) Liste() ([]bibliotheque.Titre, error) { return fv.f.Lire() }

// IDs : ensemble des identifiants en favori, pour afficher les cœurs pleins.
func (fv Favoris) IDs() map[string]bool {
	liste, _ := fv.f.Lire()
	m := make(map[string]bool, len(liste))
	for _, t := range liste {
		m[t.ID] = true
	}
	return m
}

// Ajouter met le titre en tête de liste (s'il n'y est pas déjà).
func (fv Favoris) Ajouter(t bibliotheque.Titre) error {
	t.Sources = nil
	t.AjouteLe = time.Now()
	return fv.f.Modifier(func(liste []bibliotheque.Titre) []bibliotheque.Titre {
		for _, x := range liste {
			if x.ID == t.ID {
				return liste
			}
		}
		return append([]bibliotheque.Titre{t}, liste...)
	})
}

func (fv Favoris) Supprimer(id string) error {
	return fv.f.Modifier(func(liste []bibliotheque.Titre) []bibliotheque.Titre {
		return slices.DeleteFunc(liste, func(t bibliotheque.Titre) bool { return t.ID == id })
	})
}

// ---------------------------------------------------------------- Historique

// Ecoute : une lecture d'un titre, à une date précise.
type Ecoute struct {
	bibliotheque.Titre
	EcouteLe time.Time `json:"ecoute_le"`
}

// Historique : Spotify ne donne que les 50 dernières écoutes. Le serveur les
// relève régulièrement et les ajoute ici : on garde ainsi tout l'historique
// depuis la première connexion, ce qui permet le recap de chaque semaine.
type Historique struct{ f *Fichier[[]Ecoute] }

// Ajouter enregistre les nouvelles écoutes (les doublons sont ignorés).
// Renvoie le nombre d'écoutes réellement ajoutées.
func (h Historique) Ajouter(nouvelles []Ecoute) (int, error) {
	ajoutees := 0
	err := h.f.Modifier(func(liste []Ecoute) []Ecoute {
		deja := make(map[string]bool, len(liste))
		for _, e := range liste {
			deja[cleEcoute(e)] = true
		}
		for _, e := range nouvelles {
			if !deja[cleEcoute(e)] {
				deja[cleEcoute(e)] = true
				liste = append(liste, e)
				ajoutees++
			}
		}
		sort.Slice(liste, func(i, j int) bool { return liste[i].EcouteLe.Before(liste[j].EcouteLe) })
		return liste
	})
	return ajoutees, err
}

func cleEcoute(e Ecoute) string { return e.ID + "|" + e.EcouteLe.UTC().Format(time.RFC3339) }

func (h Historique) Tout() ([]Ecoute, error) { return h.f.Lire() }

func (h Historique) Effacer() error { return h.f.Supprimer() }

// ---------------------------------------------------------------- Profils

// Profil : les goûts d'un compte Spotify, pour la page communauté.
type Profil struct {
	ID           string               `json:"id"`
	Nom          string               `json:"nom"`
	Image        string               `json:"image"`
	Proprietaire bool                 `json:"proprietaire"` // le compte connecté au site
	Artistes     []ArtisteProfil      `json:"artistes"`     // top artistes, du plus écouté au moins écouté
	Titres       []bibliotheque.Titre `json:"titres"`
	MisAJour     time.Time            `json:"mis_a_jour"`
}

type ArtisteProfil struct {
	ID    string `json:"id"`
	Nom   string `json:"nom"`
	Image string `json:"image"`
}

type Profils struct{ f *Fichier[map[string]Profil] }

func (p Profils) Tous() (map[string]Profil, error) { return p.f.Lire() }

func (p Profils) Enregistrer(pr Profil) error {
	return p.f.Modifier(func(m map[string]Profil) map[string]Profil {
		if m == nil {
			m = map[string]Profil{}
		}
		if pr.Proprietaire { // un seul propriétaire à la fois
			for id, autre := range m {
				autre.Proprietaire = false
				m[id] = autre
			}
		}
		m[pr.ID] = pr
		return m
	})
}

func (p Profils) Supprimer(id string) error {
	return p.f.Modifier(func(m map[string]Profil) map[string]Profil {
		delete(m, id)
		return m
	})
}

// ---------------------------------------------------------------- Session

// Session : le compte Spotify connecté au site. Le refresh token est un
// secret : le fichier est ignoré par Git et lisible seulement par nous (0600).
type Session struct {
	RefreshToken  string `json:"refresh_token"`
	UtilisateurID string `json:"utilisateur_id"`
	Nom           string `json:"nom"`
}

// ---------------------------------------------------------------- Tout

// Stockage regroupe tous les fichiers.
type Stockage struct {
	Favoris    Favoris
	Historique Historique
	Profils    Profils
	Session    *Fichier[Session]
}

func Ouvrir(dossier string) *Stockage {
	return &Stockage{
		Favoris:    Favoris{NouveauFichier[[]bibliotheque.Titre](filepath.Join(dossier, "favoris.json"))},
		Historique: Historique{NouveauFichier[[]Ecoute](filepath.Join(dossier, "historique.json"))},
		Profils:    Profils{NouveauFichier[map[string]Profil](filepath.Join(dossier, "profils.json"))},
		Session:    NouveauFichier[Session](filepath.Join(dossier, "session.json")),
	}
}
