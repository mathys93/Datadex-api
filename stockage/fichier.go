// Package stockage enregistre les données du site dans des fichiers JSON,
// dans le dossier data/ (ignoré par Git) :
//   - favoris.json    : la liste de favoris, commune à tous les visiteurs ;
//   - historique.json : les écoutes du compte, collectées au fil du temps ;
//   - profils.json    : les profils de la page communauté ;
//   - session.json    : le refresh token du compte connecté (secret !).
package stockage

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
)

// Fichier protège un fichier JSON : un seul accès à la fois (verrou),
// et écriture « atomique » (on écrit dans un fichier temporaire puis on le
// renomme), pour ne jamais laisser un fichier à moitié écrit si le serveur
// s'arrête au mauvais moment.
type Fichier[T any] struct {
	chemin string
	mu     sync.Mutex
}

func NouveauFichier[T any](chemin string) *Fichier[T] {
	return &Fichier[T]{chemin: chemin}
}

// lire renvoie le contenu ; un fichier absent donne la valeur vide de T.
// À appeler avec f.mu verrouillé.
func (f *Fichier[T]) lire() (T, error) {
	var v T
	donnees, err := os.ReadFile(f.chemin)
	if errors.Is(err, fs.ErrNotExist) {
		return v, nil
	}
	if err != nil {
		return v, err
	}
	if len(donnees) == 0 {
		return v, nil
	}
	err = json.Unmarshal(donnees, &v)
	return v, err
}

// ecrire remplace le contenu. À appeler avec f.mu verrouillé.
func (f *Fichier[T]) ecrire(v T) error {
	if err := os.MkdirAll(filepath.Dir(f.chemin), 0o755); err != nil {
		return err
	}
	donnees, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp := f.chemin + ".tmp"
	if err := os.WriteFile(tmp, donnees, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, f.chemin)
}

// Lire : lecture simple, verrou compris.
func (f *Fichier[T]) Lire() (T, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.lire()
}

// Modifier lit le fichier, applique changer, puis réécrit le résultat.
// Le tout sous le même verrou : deux visiteurs qui ajoutent un favori au
// même moment ne s'écrasent pas l'un l'autre.
func (f *Fichier[T]) Modifier(changer func(T) T) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	v, err := f.lire()
	if err != nil {
		return err
	}
	return f.ecrire(changer(v))
}

// Supprimer efface le fichier (absent = pas d'erreur).
func (f *Fichier[T]) Supprimer() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	err := os.Remove(f.chemin)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}
