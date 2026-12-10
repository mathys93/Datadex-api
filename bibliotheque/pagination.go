package bibliotheque

import (
	"net/url"
	"strconv"
)

// Nombres d'éléments par page proposés au visiteur.
var ParPageProposes = []int{10, 20, 30, 50}

const parPageDefaut = 20

// Page : une « tranche » de la liste, plus ce qu'il faut pour dessiner
// la barre de pagination.
type Page struct {
	Titres       []Titre
	Numero       int // page actuelle, à partir de 1
	NbPages      int
	ParPage      int
	NbResultats  int
	Premier      int // position du premier titre affiché (1, 21, 41...)
	Dernier      int
	Liens        []LienPage
	Precedente   string // adresse de la page précédente ("" si aucune)
	Suivante     string
	ParPageListe []int
}

// LienPage : un numéro de la barre de pagination ("…" si Ellipse).
type LienPage struct {
	Numero  int
	URL     string
	Actuel  bool
	Ellipse bool
}

// LireParPage lit ?par=20 ; une valeur non proposée donne la valeur par défaut.
func LireParPage(q url.Values) int {
	n, _ := strconv.Atoi(q.Get("par"))
	for _, p := range ParPageProposes {
		if n == p {
			return n
		}
	}
	return parPageDefaut
}

// Paginer découpe la liste. q contient les paramètres actuels de l'adresse
// (recherche, filtres...) pour que les liens de page les conservent.
func Paginer(liste []Titre, q url.Values, chemin string) Page {
	parPage := LireParPage(q)
	numero, err := strconv.Atoi(q.Get("page"))
	if err != nil || numero < 1 {
		numero = 1
	}

	nbPages := (len(liste) + parPage - 1) / parPage // division arrondie au-dessus
	if nbPages == 0 {
		nbPages = 1
	}
	if numero > nbPages {
		numero = nbPages // ?page=999 : on montre la dernière page
	}

	debut := (numero - 1) * parPage
	fin := min(debut+parPage, len(liste))

	p := Page{
		Titres:       liste[debut:fin],
		Numero:       numero,
		NbPages:      nbPages,
		ParPage:      parPage,
		NbResultats:  len(liste),
		Premier:      debut + 1,
		Dernier:      fin,
		ParPageListe: ParPageProposes,
	}
	if len(liste) == 0 {
		p.Premier = 0
	}

	lien := func(n int) string {
		v := url.Values{}
		for cle, valeurs := range q {
			v[cle] = valeurs
		}
		v.Set("page", strconv.Itoa(n))
		v.Set("par", strconv.Itoa(parPage))
		return chemin + "?" + v.Encode()
	}
	if numero > 1 {
		p.Precedente = lien(numero - 1)
	}
	if numero < nbPages {
		p.Suivante = lien(numero + 1)
	}

	// On affiche : 1 … 4 5 [6] 7 8 … 20
	for n := 1; n <= nbPages; n++ {
		if n == 1 || n == nbPages || (n >= numero-2 && n <= numero+2) {
			p.Liens = append(p.Liens, LienPage{Numero: n, URL: lien(n), Actuel: n == numero})
		} else if len(p.Liens) > 0 && !p.Liens[len(p.Liens)-1].Ellipse {
			p.Liens = append(p.Liens, LienPage{Ellipse: true})
		}
	}
	return p
}
