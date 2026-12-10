package bibliotheque

import (
	"net/url"
	"testing"
)

var collection = []Titre{
	{ID: "1", Nom: "Get Lucky", Artistes: []string{"Daft Punk", "Pharrell Williams"}, Album: "Random Access Memories", TypeAlbum: "album", DateSortie: "2013-05-20", DureeMs: 369000, Sources: []string{SourceAime}},
	{ID: "2", Nom: "CUFF IT", Artistes: []string{"Beyoncé"}, Album: "RENAISSANCE", TypeAlbum: "album", DateSortie: "2022-07-29", DureeMs: 225000, Explicite: true, Sources: []string{SourceTop}},
	{ID: "3", Nom: "Jet Lag", Artistes: []string{"Tiakola"}, Album: "Jet Lag", TypeAlbum: "single", DateSortie: "2024", DureeMs: 175000, Explicite: true, Sources: []string{SourceRecent, SourceAime}},
}

func ids(liste []Titre) string {
	s := ""
	for _, t := range liste {
		s += t.ID
	}
	return s
}

func TestRecherche(t *testing.T) {
	cas := map[string]string{
		"lucky":       "1", // dans le titre
		"daft":        "1", // dans l'artiste
		"renaissance": "2", // dans l'album
		"BEYONCE":     "2", // majuscules et accents ignorés
		"daft lucky":  "1", // tous les mots doivent être trouvés
		"daft jet":    "",
		"":            "123",
	}
	for q, attendu := range cas {
		if r := ids(Rechercher(collection, q)); r != attendu {
			t.Errorf("recherche %q : obtenu %q, attendu %q", q, r, attendu)
		}
	}
}

func TestFiltresCumules(t *testing.T) {
	cas := map[string]string{
		"decennie=2020":                "23",
		"decennie=2020&explicite=oui":  "23",
		"decennie=2020&type=single":    "3",
		"duree=longue":                 "1",
		"duree=moyenne":                "2",
		"source=aime":                  "13",
		"source=aime&explicite=non":    "1",
		"decennie=abc&duree=n_importe": "123", // valeurs invalides ignorées
		"tri=titre":                    "213",
		"tri=ancien":                   "123",
	}
	for q, attendu := range cas {
		v, _ := url.ParseQuery(q)
		if r := ids(Appliquer(collection, LireFiltres(v))); r != attendu {
			t.Errorf("filtres %q : obtenu %q, attendu %q", q, r, attendu)
		}
	}
}

func TestPagination(t *testing.T) {
	var liste []Titre
	for i := 0; i < 45; i++ {
		liste = append(liste, Titre{ID: "x"})
	}
	v, _ := url.ParseQuery("par=20&page=3&q=abc")
	p := Paginer(liste, v, "/bibliotheque")
	if p.NbPages != 3 || len(p.Titres) != 5 || p.Premier != 41 || p.Suivante != "" {
		t.Errorf("page 3 : %+v", p)
	}
	v, _ = url.ParseQuery("par=7&page=999") // par invalide -> 20, page trop grande -> dernière
	p = Paginer(liste, v, "/bibliotheque")
	if p.ParPage != 20 || p.Numero != 3 {
		t.Errorf("valeurs invalides : par=%d page=%d", p.ParPage, p.Numero)
	}
	p = Paginer(nil, url.Values{}, "/bibliotheque")
	if p.NbPages != 1 || len(p.Titres) != 0 {
		t.Errorf("liste vide : %+v", p)
	}
}

func TestFusionner(t *testing.T) {
	a := []Titre{{ID: "1", Sources: []string{SourceAime}}}
	b := []Titre{{ID: "1", Sources: []string{SourceTop}}, {ID: "2", Sources: []string{SourceTop}}}
	r := Fusionner(a, b)
	if len(r) != 2 || !r[0].A(SourceAime) || !r[0].A(SourceTop) {
		t.Errorf("fusion : %+v", r)
	}
}
