package bibliotheque

import (
	"net/url"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

// Filtres : tout ce que le visiteur peut choisir sur la page bibliothèque.
// Les filtres se cumulent : un titre doit passer TOUS les filtres actifs.
type Filtres struct {
	Recherche string // texte cherché dans le titre, les artistes et l'album
	Decennie  int    // 1990, 2000... (0 = toutes)
	Duree     string // "courte" (< 3 min), "moyenne" (3 à 5 min), "longue" (> 5 min)
	Explicite string // "oui", "non" ("" = tous)
	Type      string // "album", "single", "compilation"
	Source    string // "aime", "top", "recent"
	Tri       string // "", "titre", "artiste", "recent", "ancien", "duree"
}

// LireFiltres lit les filtres dans l'adresse (?decennie=2010&duree=courte...).
// Toute valeur inconnue est ignorée : une adresse bricolée ne casse rien.
func LireFiltres(q url.Values) Filtres {
	f := Filtres{Recherche: strings.TrimSpace(q.Get("q"))}
	if d, err := strconv.Atoi(q.Get("decennie")); err == nil && d >= 1900 && d <= 2100 && d%10 == 0 {
		f.Decennie = d
	}
	f.Duree = parmi(q.Get("duree"), "courte", "moyenne", "longue")
	f.Explicite = parmi(q.Get("explicite"), "oui", "non")
	f.Type = parmi(q.Get("type"), "album", "single", "compilation")
	f.Source = parmi(q.Get("source"), SourceAime, SourceTop, SourceRecent)
	f.Tri = parmi(q.Get("tri"), "titre", "artiste", "recent", "ancien", "duree")
	if len([]rune(f.Recherche)) > 100 {
		f.Recherche = string([]rune(f.Recherche)[:100])
	}
	return f
}

// parmi renvoie v s'il fait partie des valeurs permises, sinon "".
func parmi(v string, permises ...string) string {
	for _, p := range permises {
		if v == p {
			return v
		}
	}
	return ""
}

// Actifs indique si au moins un filtre (hors recherche et tri) est utilisé.
func (f Filtres) Actifs() bool {
	return f.Decennie != 0 || f.Duree != "" || f.Explicite != "" || f.Type != "" || f.Source != ""
}

// Appliquer parcourt la collection et ne garde que les titres qui passent
// la recherche ET tous les filtres, puis les trie.
func Appliquer(liste []Titre, f Filtres) []Titre {
	mots := Mots(f.Recherche)
	resultat := make([]Titre, 0, len(liste))
	for _, t := range liste {
		if Correspond(t, mots) && f.garde(t) {
			resultat = append(resultat, t)
		}
	}
	trier(resultat, f.Tri)
	return resultat
}

// Rechercher : uniquement la recherche texte (page /recherche).
func Rechercher(liste []Titre, texte string) []Titre {
	return Appliquer(liste, Filtres{Recherche: texte})
}

// Mots découpe un texte de recherche en mots normalisés (sans accents, en minuscules).
func Mots(texte string) []string {
	return strings.Fields(normaliser(texte))
}

// Correspond : chaque mot cherché doit apparaître dans le titre, un des
// artistes ou l'album. "daft lucky" trouve « Get Lucky » de Daft Punk.
// Majuscules et accents sont ignorés : "beyonce" trouve « Beyoncé ».
func Correspond(t Titre, mots []string) bool {
	if len(mots) == 0 {
		return true
	}
	texte := normaliser(t.Nom + " " + strings.Join(t.Artistes, " ") + " " + t.Album)
	for _, m := range mots {
		if !strings.Contains(texte, m) {
			return false
		}
	}
	return true
}

// garde vérifie les filtres un par un.
func (f Filtres) garde(t Titre) bool {
	if f.Decennie != 0 {
		a := t.Annee()
		if a < f.Decennie || a >= f.Decennie+10 {
			return false
		}
	}
	minutes := float64(t.DureeMs) / 60000
	switch f.Duree {
	case "courte":
		if minutes >= 3 {
			return false
		}
	case "moyenne":
		if minutes < 3 || minutes > 5 {
			return false
		}
	case "longue":
		if minutes <= 5 {
			return false
		}
	}
	if f.Explicite == "oui" && !t.Explicite || f.Explicite == "non" && t.Explicite {
		return false
	}
	if f.Type != "" && t.TypeAlbum != f.Type {
		return false
	}
	if f.Source != "" && !t.A(f.Source) {
		return false
	}
	return true
}

// trier range les titres selon le tri choisi. sort.SliceStable garde
// l'ordre d'origine (date du like) entre deux titres « égaux ».
func trier(liste []Titre, tri string) {
	switch tri {
	case "titre":
		sort.SliceStable(liste, func(i, j int) bool { return normaliser(liste[i].Nom) < normaliser(liste[j].Nom) })
	case "artiste":
		sort.SliceStable(liste, func(i, j int) bool {
			return normaliser(liste[i].ArtistesTexte()) < normaliser(liste[j].ArtistesTexte())
		})
	case "recent":
		sort.SliceStable(liste, func(i, j int) bool { return liste[i].DateSortie > liste[j].DateSortie })
	case "ancien":
		sort.SliceStable(liste, func(i, j int) bool { return liste[i].DateSortie < liste[j].DateSortie })
	case "duree":
		sort.SliceStable(liste, func(i, j int) bool { return liste[i].DureeMs > liste[j].DureeMs })
	}
}

// Decennies liste les décennies présentes dans la collection (pour le menu).
func Decennies(liste []Titre) []int {
	vues := map[int]bool{}
	for _, t := range liste {
		if a := t.Annee(); a > 0 {
			vues[a/10*10] = true
		}
	}
	var d []int
	for k := range vues {
		d = append(d, k)
	}
	sort.Sort(sort.Reverse(sort.IntSlice(d)))
	return d
}

// normaliser met en minuscules et retire les accents : "Éé Ç" -> "ee c".
func normaliser(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if remplace, ok := sansAccent[r]; ok {
			b.WriteString(remplace)
		} else if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		} else {
			b.WriteRune(' ') // ponctuation -> espace : "AC/DC" trouve "ac dc"
		}
	}
	return b.String()
}

var sansAccent = map[rune]string{
	'à': "a", 'â': "a", 'ä': "a", 'á': "a", 'ã': "a", 'å': "a",
	'é': "e", 'è': "e", 'ê': "e", 'ë': "e",
	'î': "i", 'ï': "i", 'í': "i", 'ì': "i",
	'ô': "o", 'ö': "o", 'ó': "o", 'ò': "o", 'õ': "o", 'ø': "o",
	'ù': "u", 'û': "u", 'ü': "u", 'ú': "u",
	'ç': "c", 'ñ': "n", 'ÿ': "y", 'œ': "oe", 'æ': "ae",
}
