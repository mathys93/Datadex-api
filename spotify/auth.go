package spotify

import (
	"net/http"
	"net/url"
	"time"
)

// Connexion d'un compte Spotify : le flux OAuth « Authorization Code ».
//
//  1. On envoie le visiteur sur la page de Spotify (URLAutorisation).
//  2. Il accepte ; Spotify le renvoie sur notre /callback avec un « code ».
//  3. On échange ce code contre un access token (1 h) et un refresh token
//     (EchangerCode). Le refresh token permet ensuite d'obtenir un nouvel
//     access token toutes les heures, sans que la personne se reconnecte.

const urlAutorisation = "https://accounts.spotify.com/authorize"

// Scopes : les permissions demandées au compte.
const Scopes = "user-read-recently-played user-top-read user-library-read"

// TokensUtilisateur : ce qu'on obtient après la connexion d'un compte.
type TokensUtilisateur struct {
	Acces            string
	Rafraichissement string
	ExpireLe         time.Time
}

// URLAutorisation construit l'adresse de la page de connexion Spotify.
//   - state : valeur aléatoire, renvoyée telle quelle par Spotify, pour vérifier
//     que la réponse correspond bien à NOTRE demande (protection CSRF) ;
//   - afficherDialogue : force l'écran de Spotify (utile pour connecter un
//     autre compte que celui déjà ouvert dans le navigateur).
func URLAutorisation(clientID, redirectURI, state string, afficherDialogue bool) string {
	v := url.Values{
		"client_id":     {clientID},
		"response_type": {"code"},
		"redirect_uri":  {redirectURI},
		"scope":         {Scopes},
		"state":         {state},
	}
	if afficherDialogue {
		v.Set("show_dialog", "true")
	}
	return urlAutorisation + "?" + v.Encode()
}

// EchangerCode transforme le code reçu sur /callback en tokens.
func EchangerCode(h *http.Client, clientID, clientSecret, code, redirectURI string) (TokensUtilisateur, error) {
	r, err := demanderToken(h, clientID, clientSecret, url.Values{
		"grant_type":   {"authorization_code"},
		"code":         {code},
		"redirect_uri": {redirectURI},
	})
	if err != nil {
		return TokensUtilisateur{}, err
	}
	return TokensUtilisateur{
		Acces:            r.AccessToken,
		Rafraichissement: r.RefreshToken,
		ExpireLe:         time.Now().Add(time.Duration(r.ExpiresIn) * time.Second),
	}, nil
}
