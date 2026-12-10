package serveur

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"log"
	"net/http"
	"net/url"
	"time"

	"datadex/bibliotheque"
	"datadex/spotify"
	"datadex/stockage"
)

// ---------------------------------------------------------------------------
// Connexion du compte Spotify (OAuth)
// ---------------------------------------------------------------------------

// GET /connexion            → connecte le compte principal du site
// GET /connexion?mode=ami   → un ami se connecte une fois pour comparer ses goûts
func (s *Serveur) connexion(w http.ResponseWriter, r *http.Request) {
	// Spotify renverra le visiteur sur la RedirectURI (ex. 127.0.0.1:8080).
	// Le cookie de sécurité doit être posé sur cette même adresse : si le
	// visiteur est arrivé par « localhost », on le fait d'abord passer par la bonne.
	if cible, err := url.Parse(s.config.RedirectURI); err == nil && cible.Host != "" && cible.Host != r.Host {
		cible.Path = "/connexion"
		cible.RawQuery = r.URL.RawQuery
		http.Redirect(w, r, cible.String(), http.StatusFound)
		return
	}

	mode := "principal"
	if r.URL.Query().Get("mode") == "ami" {
		mode = "ami"
	}
	state := aleatoire()
	for nom, valeur := range map[string]string{"oauth_state": state, "oauth_mode": mode} {
		http.SetCookie(w, &http.Cookie{
			Name: nom, Value: valeur, Path: "/", MaxAge: 600,
			HttpOnly: true, SameSite: http.SameSiteLaxMode,
		})
	}
	http.Redirect(w, r, spotify.URLAutorisation(s.config.ClientID, s.config.RedirectURI, state, mode == "ami"), http.StatusFound)
}

// GET /callback?code=...&state=... : Spotify renvoie ici après la connexion.
func (s *Serveur) callback(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if refus := q.Get("error"); refus != "" {
		s.erreur(w, r, http.StatusUnauthorized, "Connexion annulée",
			"La connexion à Spotify n'a pas abouti ("+refus+"). Tu peux réessayer quand tu veux.")
		return
	}

	cookieState, err := r.Cookie("oauth_state")
	if err != nil || q.Get("state") == "" || subtle.ConstantTimeCompare([]byte(cookieState.Value), []byte(q.Get("state"))) != 1 {
		s.erreur(w, r, http.StatusBadRequest, "Connexion refusée",
			"La réponse de Spotify ne correspond pas à notre demande (lien expiré ?). Relance la connexion.")
		return
	}
	mode := "principal"
	if c, err := r.Cookie("oauth_mode"); err == nil && c.Value == "ami" {
		mode = "ami"
	}
	for _, nom := range []string{"oauth_state", "oauth_mode"} {
		http.SetCookie(w, &http.Cookie{Name: nom, Path: "/", MaxAge: -1})
	}

	tokens, err := s.spotify.EchangerCode(q.Get("code"), s.config.RedirectURI)
	if err != nil {
		log.Printf("échange du code : %v", err)
		s.erreur(w, r, http.StatusBadGateway, "Connexion impossible",
			"Spotify a refusé la connexion. Vérifie que l'adresse "+s.config.RedirectURI+
				" est bien déclarée dans les « Redirect URIs » de ton application Spotify.")
		return
	}

	compte := s.spotify.PourCompte(tokens)
	moi, err := compte.Moi()
	if err != nil {
		s.erreurAPI(w, r, err)
		return
	}

	session, _ := s.stockage.Session.Lire()
	if mode == "ami" && s.spotify.Connecte() && moi.ID != session.UtilisateurID {
		// Un ami : on lit ses goûts une seule fois, sans garder ses tokens.
		profil, err := construireProfil(compte, moi, false)
		if err != nil {
			s.erreurAPI(w, r, err)
			return
		}
		if err := s.stockage.Profils.Enregistrer(profil); err != nil {
			log.Printf("profils : %v", err)
		}
		http.Redirect(w, r, "/communaute?ajoute="+url.QueryEscape(moi.Nom), http.StatusSeeOther)
		return
	}

	// Compte principal : on garde le refresh token pour les prochains lancements.
	nouvelle := stockage.Session{RefreshToken: tokens.Rafraichissement, UtilisateurID: moi.ID, Nom: moi.Nom}
	if err := s.stockage.Session.Modifier(func(stockage.Session) stockage.Session { return nouvelle }); err != nil {
		log.Printf("session : %v", err)
	}
	s.brancherCompte(tokens)
	log.Printf("compte Spotify « %s » connecté", moi.Nom)

	// En arrière-plan : profil pour la communauté et premières écoutes.
	go func() {
		if profil, err := construireProfil(s.spotify, moi, true); err == nil {
			s.stockage.Profils.Enregistrer(profil)
		}
		s.releverEcoutes()
	}()
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// POST /deconnexion
func (s *Serveur) deconnexion(w http.ResponseWriter, r *http.Request) {
	s.debrancherCompte()
	s.stockage.Session.Supprimer()
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// brancherCompte donne le compte au client Spotify et lance le
// renouvellement automatique de son token (toutes les ~59 min).
func (s *Serveur) brancherCompte(t spotify.TokensUtilisateur) {
	s.muCompte.Lock()
	defer s.muCompte.Unlock()
	if s.arreterCompte != nil {
		s.arreterCompte()
	}
	// Si Spotify change le refresh token, on enregistre le nouveau.
	sauver := func(nouveau string) {
		s.stockage.Session.Modifier(func(sess stockage.Session) stockage.Session {
			sess.RefreshToken = nouveau
			return sess
		})
	}
	g := s.spotify.ConnecterUtilisateur(t, sauver)
	ctx, arreter := context.WithCancel(s.ctx)
	s.arreterCompte = arreter
	g.DemarrerRenouvellementAuto(ctx)
	s.viderCache()
}

func (s *Serveur) debrancherCompte() {
	s.muCompte.Lock()
	defer s.muCompte.Unlock()
	if s.arreterCompte != nil {
		s.arreterCompte()
		s.arreterCompte = nil
	}
	s.spotify.DeconnecterUtilisateur()
	s.viderCache()
}

func aleatoire() string {
	b := make([]byte, 16)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// ---------------------------------------------------------------------------
// Historique d'écoute
// ---------------------------------------------------------------------------

// Spotify ne donne que les 50 dernières écoutes. Pour pouvoir faire le recap
// de toute une semaine, le serveur les relève toutes les 15 minutes et les
// ajoute à data/historique.json.
const intervalleCollecte = 15 * time.Minute

func (s *Serveur) collecterEcoutes(ctx context.Context) {
	for {
		s.releverEcoutes()
		select {
		case <-ctx.Done():
			return
		case <-time.After(intervalleCollecte):
		}
	}
}

func (s *Serveur) releverEcoutes() {
	if !s.spotify.Connecte() {
		return
	}
	recentes, err := s.spotify.EcoutesRecentes()
	if err != nil {
		log.Printf("collecte des écoutes : %v", err)
		return
	}
	ecoutes := make([]stockage.Ecoute, 0, len(recentes))
	for _, e := range recentes {
		ecoutes = append(ecoutes, stockage.Ecoute{Titre: bibliotheque.DepuisPiste(e.Piste), EcouteLe: e.EcouteLe})
	}
	if n, err := s.stockage.Historique.Ajouter(ecoutes); err != nil {
		log.Printf("historique : %v", err)
	} else if n > 0 {
		log.Printf("historique : %d nouvelle(s) écoute(s) enregistrée(s)", n)
	}
}

// ---------------------------------------------------------------------------
// Bibliothèque (la collection du site)
// ---------------------------------------------------------------------------

const dureeCache = 5 * time.Minute
const maxTitresAimes = 1000

// collection renvoie tous les titres du compte : titres likés, tops
// (4 semaines, 6 mois, 1 an) et écoutes récentes, sans doublon.
func (s *Serveur) collection() ([]bibliotheque.Titre, error) {
	s.muCache.Lock()
	defer s.muCache.Unlock()
	if s.cache != nil && time.Since(s.cacheDate) < dureeCache {
		return s.cache, nil
	}

	titres, err := s.chargerCollection()
	if err != nil {
		if s.cache != nil { // Spotify ne répond plus : on garde l'ancienne version
			log.Printf("bibliothèque : %v (ancienne version conservée)", err)
			return s.cache, nil
		}
		return nil, err
	}
	s.cache, s.cacheDate = titres, time.Now()
	return titres, nil
}

func (s *Serveur) chargerCollection() ([]bibliotheque.Titre, error) {
	aimes, err := s.spotify.TitresAimes(maxTitresAimes)
	if err != nil {
		return nil, err
	}
	listeAimes := make([]bibliotheque.Titre, 0, len(aimes))
	for _, a := range aimes {
		t := bibliotheque.DepuisPiste(a.Piste)
		t.Sources = []string{bibliotheque.SourceAime}
		t.AjouteLe = a.AjouteLe
		listeAimes = append(listeAimes, t)
	}

	var tops []bibliotheque.Titre
	for _, periode := range []string{spotify.PeriodeCourte, spotify.PeriodeMoyenne, spotify.PeriodeLongue} {
		pistes, err := s.spotify.TopTitres(periode, 50)
		if err != nil {
			return nil, err
		}
		tops = append(tops, depuisPistes(pistes, bibliotheque.SourceTop)...)
	}

	recentes, err := s.spotify.EcoutesRecentes()
	if err != nil {
		return nil, err
	}
	var listeRecentes []bibliotheque.Titre
	for _, e := range recentes {
		t := bibliotheque.DepuisPiste(e.Piste)
		t.Sources = []string{bibliotheque.SourceRecent}
		listeRecentes = append(listeRecentes, t)
	}

	return bibliotheque.Fusionner(listeAimes, tops, listeRecentes), nil
}

func (s *Serveur) viderCache() {
	s.muCache.Lock()
	s.cache = nil
	s.muCache.Unlock()
}

func depuisPistes(pistes []spotify.Piste, source string) []bibliotheque.Titre {
	titres := make([]bibliotheque.Titre, 0, len(pistes))
	for _, p := range pistes {
		t := bibliotheque.DepuisPiste(p)
		if source != "" {
			t.Sources = []string{source}
		}
		titres = append(titres, t)
	}
	return titres
}

// trouverTitre cherche un titre dans la bibliothèque, sinon le demande à Spotify.
func (s *Serveur) trouverTitre(id string) (bibliotheque.Titre, error) {
	if s.spotify.Connecte() {
		if liste, err := s.collection(); err == nil {
			for _, t := range liste {
				if t.ID == id {
					return t, nil
				}
			}
		}
	}
	p, err := s.spotify.Piste(id)
	if err != nil {
		return bibliotheque.Titre{}, err
	}
	return bibliotheque.DepuisPiste(p), nil
}
