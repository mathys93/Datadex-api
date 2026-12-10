package spotify

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Adresse de base de l'API : tous les endpoints commencent par là.
const baseURL = "https://api.spotify.com/v1"

// Les deux grandes familles d'erreurs. Le site s'en servira pour choisir
// la bonne page : 404 (introuvable) ou 503 (service indisponible).
// On les teste avec errors.Is(err, spotify.ErrIntrouvable).
var (
	ErrIntrouvable  = errors.New("ressource introuvable sur Spotify")
	ErrIndisponible = errors.New("API Spotify indisponible")
)

// Client appelle l'API Spotify en s'occupant tout seul des tokens.
//   - tokens      : token « application », pour les données publiques ;
//   - utilisateur : token du compte connecté (nil tant que personne ne l'est).
type Client struct {
	clientID     string
	clientSecret string
	tokens       *GestionnaireToken
	http         *http.Client

	mu          sync.RWMutex
	utilisateur *GestionnaireToken
}

// NouveauClient crée un client à partir du Client ID et du Client Secret.
func NouveauClient(clientID, clientSecret string) *Client {
	h := &http.Client{Timeout: 10 * time.Second} // jamais plus de 10 s d'attente
	return &Client{
		clientID:     clientID,
		clientSecret: clientSecret,
		tokens:       NouveauGestionnaireToken(clientID, clientSecret, h),
		http:         h,
	}
}

// Tokens donne accès au gestionnaire « application » (pour le renouvellement auto).
func (c *Client) Tokens() *GestionnaireToken {
	return c.tokens
}

// EchangerCode : voir auth.go. Raccourci qui utilise les identifiants du client.
func (c *Client) EchangerCode(code, redirectURI string) (TokensUtilisateur, error) {
	return EchangerCode(c.http, c.clientID, c.clientSecret, code, redirectURI)
}

// ConnecterUtilisateur branche le compte Spotify dont on a les tokens.
// sauver est appelée si Spotify envoie un nouveau refresh token.
// Renvoie le gestionnaire, pour lancer son renouvellement automatique.
func (c *Client) ConnecterUtilisateur(t TokensUtilisateur, sauver func(string)) *GestionnaireToken {
	g := NouveauGestionnaireTokenUtilisateur(c.clientID, c.clientSecret, c.http, t.Rafraichissement, sauver)
	if t.Acces != "" {
		g.DefinirToken(t.Acces, t.ExpireLe)
	}
	c.mu.Lock()
	c.utilisateur = g
	c.mu.Unlock()
	return g
}

// DeconnecterUtilisateur oublie le compte connecté.
func (c *Client) DeconnecterUtilisateur() {
	c.mu.Lock()
	c.utilisateur = nil
	c.mu.Unlock()
}

// Connecte indique si un compte Spotify est branché.
func (c *Client) Connecte() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.utilisateur != nil
}

// PourCompte crée un client à usage unique pour un autre compte (un ami qui
// se connecte une fois pour comparer ses goûts). Il n'est jamais enregistré.
func (c *Client) PourCompte(t TokensUtilisateur) *Client {
	autre := &Client{clientID: c.clientID, clientSecret: c.clientSecret, tokens: c.tokens, http: c.http}
	autre.ConnecterUtilisateur(t, nil)
	return autre
}

func (c *Client) tokenUtilisateur() (*GestionnaireToken, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.utilisateur == nil {
		return nil, ErrNonConnecte
	}
	return c.utilisateur, nil
}

// Format des erreurs Spotify : { "error": { "status": 404, "message": "..." } }
type erreurSpotify struct {
	Error struct {
		Status  int    `json:"status"`
		Message string `json:"message"`
	} `json:"error"`
}

// appeler fait un GET avec le token du gestionnaire g, et décode le JSON dans dest.
// adresse est soit un chemin ("/tracks/..."), soit une adresse complète
// (le lien "next" que Spotify donne pour la page suivante d'une liste).
func (c *Client) appeler(g *GestionnaireToken, adresse string, dest any) error {
	if strings.HasPrefix(adresse, "/") {
		adresse = baseURL + adresse
	}
	// On s'autorise 2 essais : si le 1er est refusé pour cause de token (401),
	// on redemande un token et on réessaie une fois.
	for essai := 1; essai <= 2; essai++ {
		// 1. Récupérer un token valide (renouvelé si besoin).
		token, err := g.Token()
		if err != nil {
			return err
		}

		// 2. Préparer la requête avec l'en-tête "Authorization: Bearer <token>".
		requete, err := http.NewRequest(http.MethodGet, adresse, nil)
		if err != nil {
			return err
		}
		requete.Header.Set("Authorization", "Bearer "+token)

		// 3. Envoyer.
		reponse, err := c.http.Do(requete)
		if err != nil {
			return fmt.Errorf("%w : %v", ErrIndisponible, err)
		}
		corps, err := io.ReadAll(io.LimitReader(reponse.Body, 10<<20))
		reponse.Body.Close()
		if err != nil {
			return fmt.Errorf("%w : lecture impossible : %v", ErrIndisponible, err)
		}

		// 4. Regarder le code HTTP. Contrairement à Deezer, Spotify utilise
		//    de vrais codes d'erreur.
		switch reponse.StatusCode {
		case http.StatusOK: // 200 : tout va bien
			if err := json.Unmarshal(corps, dest); err != nil {
				return fmt.Errorf("%w : JSON illisible : %v", ErrIndisponible, err)
			}
			return nil

		case http.StatusUnauthorized: // 401 : token refusé ou expiré
			if essai == 1 {
				g.Invalider()
				continue // on retourne au début de la boucle avec un nouveau token
			}

		case http.StatusNotFound, http.StatusBadRequest: // 404, ou 400 (id mal formé)
			return ErrIntrouvable

		case http.StatusForbidden: // 403 : permission manquante ou endpoint fermé
			var e erreurSpotify
			json.Unmarshal(corps, &e)
			return fmt.Errorf("%w : accès refusé par Spotify (%s)", ErrIndisponible, e.Error.Message)

		case http.StatusTooManyRequests: // 429 : trop de requêtes
			return fmt.Errorf("%w : trop de requêtes, réessayer dans %s s",
				ErrIndisponible, reponse.Header.Get("Retry-After"))
		}

		// Tous les autres cas (500, 503, 401 au 2e essai...).
		var e erreurSpotify
		json.Unmarshal(corps, &e)
		return fmt.Errorf("%w : HTTP %d %s", ErrIndisponible, reponse.StatusCode, e.Error.Message)
	}
	return ErrIndisponible
}

// ---------------------------------------------------------------------------
// Les endpoints : une petite fonction par endpoint utilisé.
// url.PathEscape protège l'id (un id bizarre ne peut pas casser l'adresse).
// ---------------------------------------------------------------------------

// Artiste : GET /artists/{id}
func (c *Client) Artiste(id string) (Artiste, error) {
	var a Artiste
	err := c.appeler(c.tokens, "/artists/"+url.PathEscape(id), &a)
	return a, err
}

// AlbumsArtiste : GET /artists/{id}/albums
func (c *Client) AlbumsArtiste(id string) ([]AlbumResume, error) {
	var p Page[AlbumResume]
	err := c.appeler(c.tokens, "/artists/"+url.PathEscape(id)+"/albums?limit=10", &p)
	return p.Items, err
}

// Album : GET /albums/{id}
func (c *Client) Album(id string) (Album, error) {
	var a Album
	err := c.appeler(c.tokens, "/albums/"+url.PathEscape(id), &a)
	return a, err
}

// Piste : GET /tracks/{id}
func (c *Client) Piste(id string) (Piste, error) {
	var p Piste
	err := c.appeler(c.tokens, "/tracks/"+url.PathEscape(id), &p)
	return p, err
}

// ---------------------------------------------------------------------------
// Endpoints du compte connecté (token utilisateur).
// ---------------------------------------------------------------------------

// appelerCompte : comme appeler, avec le token du compte connecté.
func (c *Client) appelerCompte(adresse string, dest any) error {
	g, err := c.tokenUtilisateur()
	if err != nil {
		return err
	}
	return c.appeler(g, adresse, dest)
}

// Moi : GET /me — le profil du compte connecté.
func (c *Client) Moi() (Utilisateur, error) {
	var u Utilisateur
	err := c.appelerCompte("/me", &u)
	return u, err
}

// Périodes acceptées par les tops Spotify.
const (
	PeriodeCourte  = "short_term"  // ~ 4 dernières semaines
	PeriodeMoyenne = "medium_term" // ~ 6 derniers mois
	PeriodeLongue  = "long_term"   // ~ 1 an
)

// TopTitres : GET /me/top/tracks — les titres les plus écoutés sur la période.
func (c *Client) TopTitres(periode string, limite int) ([]Piste, error) {
	var p Page[Piste]
	err := c.appelerCompte(fmt.Sprintf("/me/top/tracks?time_range=%s&limit=%d", url.QueryEscape(periode), limite), &p)
	return p.Items, err
}

// TopArtistes : GET /me/top/artists — les artistes les plus écoutés sur la période.
func (c *Client) TopArtistes(periode string, limite int) ([]Artiste, error) {
	var p Page[Artiste]
	err := c.appelerCompte(fmt.Sprintf("/me/top/artists?time_range=%s&limit=%d", url.QueryEscape(periode), limite), &p)
	return p.Items, err
}

// EcoutesRecentes : GET /me/player/recently-played — les 50 dernières écoutes.
func (c *Client) EcoutesRecentes() ([]EcouteRecente, error) {
	var p Page[EcouteRecente]
	err := c.appelerCompte("/me/player/recently-played?limit=50", &p)
	return p.Items, err
}

// TitresAimes : GET /me/tracks — les titres aimés (« Titres likés »).
// Spotify les donne 50 par 50 : on suit le lien "next" jusqu'à en avoir max.
func (c *Client) TitresAimes(max int) ([]TitreAime, error) {
	var tous []TitreAime
	adresse := "/me/tracks?limit=50"
	for adresse != "" && len(tous) < max {
		var p Page[TitreAime]
		if err := c.appelerCompte(adresse, &p); err != nil {
			return tous, err
		}
		tous = append(tous, p.Items...)
		adresse = p.Suivante
	}
	if len(tous) > max {
		tous = tous[:max]
	}
	return tous, nil
}
