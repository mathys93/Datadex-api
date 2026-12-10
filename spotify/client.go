package spotify

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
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

// Client appelle l'API Spotify en s'occupant tout seul du token.
type Client struct {
	tokens *GestionnaireToken
	http   *http.Client
}

// NouveauClient crée un client à partir du Client ID et du Client Secret.
func NouveauClient(clientID, clientSecret string) *Client {
	h := &http.Client{Timeout: 10 * time.Second} // jamais plus de 10 s d'attente
	return &Client{
		tokens: NouveauGestionnaireToken(clientID, clientSecret, h),
		http:   h,
	}
}

// Tokens donne accès au gestionnaire (pour lancer le renouvellement auto).
func (c *Client) Tokens() *GestionnaireToken {
	return c.tokens
}

// Format des erreurs Spotify : { "error": { "status": 404, "message": "..." } }
type erreurSpotify struct {
	Error struct {
		Status  int    `json:"status"`
		Message string `json:"message"`
	} `json:"error"`
}

// appeler fait un GET sur baseURL+chemin avec le token, et décode le JSON dans dest.
// C'est la même idée que la fonction appeler() de Deezer, avec le token en plus.
func (c *Client) appeler(chemin string, dest any) error {
	// On s'autorise 2 essais : si le 1er est refusé pour cause de token (401),
	// on redemande un token et on réessaie une fois.
	for essai := 1; essai <= 2; essai++ {
		// 1. Récupérer un token valide (renouvelé si besoin).
		token, err := c.tokens.Token()
		if err != nil {
			return err
		}

		// 2. Préparer la requête avec l'en-tête "Authorization: Bearer <token>".
		requete, err := http.NewRequest(http.MethodGet, baseURL+chemin, nil)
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
				c.tokens.Invalider()
				continue // on retourne au début de la boucle avec un nouveau token
			}

		case http.StatusNotFound, http.StatusBadRequest: // 404, ou 400 (id mal formé)
			return ErrIntrouvable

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
	err := c.appeler("/artists/"+url.PathEscape(id), &a)
	return a, err
}

// AlbumsArtiste : GET /artists/{id}/albums
func (c *Client) AlbumsArtiste(id string) ([]AlbumResume, error) {
	var p Page[AlbumResume]
	err := c.appeler("/artists/"+url.PathEscape(id)+"/albums?limit=10", &p)
	return p.Items, err
}

// Album : GET /albums/{id}
func (c *Client) Album(id string) (Album, error) {
	var a Album
	err := c.appeler("/albums/"+url.PathEscape(id), &a)
	return a, err
}

// Piste : GET /tracks/{id}
func (c *Client) Piste(id string) (Piste, error) {
	var p Piste
	err := c.appeler("/tracks/"+url.PathEscape(id), &p)
	return p, err
}
