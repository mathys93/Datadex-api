// Package spotify contient tout ce qui parle à l'API Spotify :
//   - token.go  : obtenir et renouveler les tokens d'accès ;
//   - auth.go   : connexion d'un compte Spotify (OAuth « Authorization Code ») ;
//   - client.go : appeler les endpoints avec ces tokens ;
//   - types.go  : les structs qui reçoivent le JSON.
package spotify

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Adresse où Spotify distribue les tokens.
const urlToken = "https://accounts.spotify.com/api/token"

// On renouvelle le token 1 minute AVANT son expiration, pour ne jamais
// envoyer à Spotify un token qui expire pendant le trajet de la requête.
const marge = time.Minute

// ErrNonConnecte : aucun compte Spotify n'est connecté au site.
var ErrNonConnecte = errors.New("aucun compte Spotify connecté")

// ErrSessionExpiree : Spotify refuse le refresh token (accès retiré par la
// personne, mot de passe changé...). Il faut reconnecter le compte.
var ErrSessionExpiree = errors.New("session Spotify expirée")

// Ce que Spotify renvoie quand on demande un token :
//
//	{ "access_token": "BQD...", "token_type": "Bearer", "expires_in": 3600,
//	  "refresh_token": "AQB..." }   ← refresh_token : seulement pour un compte
type reponseToken struct {
	AccessToken  string `json:"access_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int    `json:"expires_in"` // durée de validité en secondes (3600 = 1 h)
	RefreshToken string `json:"refresh_token"`
}

// GestionnaireToken garde un token en mémoire et le renouvelle quand il le faut.
// Il existe en deux versions :
//   - « application » : token client_credentials, pour les données publiques
//     (artistes, albums, pistes) ;
//   - « utilisateur » : token d'un compte Spotify, renouvelé grâce au
//     refresh token, pour les données personnelles (écoutes, tops, titres aimés).
type GestionnaireToken struct {
	nom          string // "application" ou "utilisateur", pour les logs
	clientID     string
	clientSecret string
	http         *http.Client

	// parametres donne le corps de la demande de renouvellement.
	parametres func() url.Values
	// quandRecu est appelée après chaque renouvellement réussi (peut être nil).
	quandRecu func(reponseToken)

	// mu (un « verrou ») empêche deux parties du programme de modifier
	// le token en même temps : sur un site web, plusieurs visiteurs
	// peuvent arriver au même moment, chacun dans sa propre goroutine.
	mu       sync.Mutex
	token    string
	expireLe time.Time
}

// NouveauGestionnaireToken prépare le gestionnaire du token « application ».
// Aucun appel réseau ici : le premier token sera demandé au premier besoin.
func NouveauGestionnaireToken(clientID, clientSecret string, h *http.Client) *GestionnaireToken {
	return &GestionnaireToken{
		nom: "application", clientID: clientID, clientSecret: clientSecret, http: h,
		parametres: func() url.Values {
			return url.Values{"grant_type": {"client_credentials"}}
		},
	}
}

// NouveauGestionnaireTokenUtilisateur prépare le gestionnaire du token d'un compte.
//   - refresh : le refresh token reçu à la connexion (il ne change presque jamais) ;
//   - sauver  : appelée si Spotify envoie un nouveau refresh token, pour l'écrire
//     sur le disque (peut être nil).
func NouveauGestionnaireTokenUtilisateur(clientID, clientSecret string, h *http.Client, refresh string, sauver func(string)) *GestionnaireToken {
	g := &GestionnaireToken{nom: "utilisateur", clientID: clientID, clientSecret: clientSecret, http: h}
	g.parametres = func() url.Values {
		return url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refresh}}
	}
	g.quandRecu = func(r reponseToken) {
		if r.RefreshToken != "" && r.RefreshToken != refresh {
			refresh = r.RefreshToken // appelée sous g.mu : pas de conflit
			if sauver != nil {
				sauver(refresh)
			}
		}
	}
	return g
}

// DefinirToken range un token déjà obtenu (par exemple juste après la connexion),
// pour ne pas en redemander un tout de suite.
func (g *GestionnaireToken) DefinirToken(token string, expireLe time.Time) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.token = token
	g.expireLe = expireLe
}

// Token renvoie un token valide.
//   - S'il en a un qui est encore bon : il le renvoie tout de suite.
//   - Sinon (pas encore de token, ou bientôt expiré) : il en redemande un.
//
// C'est la sécurité principale : même si le renouvellement automatique
// échoue, chaque appel à l'API passe par ici et récupère un token valide.
func (g *GestionnaireToken) Token() (string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()

	if g.token != "" && time.Now().Before(g.expireLe.Add(-marge)) {
		return g.token, nil
	}
	return g.renouveler()
}

// Invalider oublie le token actuel : le prochain Token() en redemandera un.
// Utile si Spotify répond 401 (token refusé) avant l'heure prévue.
func (g *GestionnaireToken) Invalider() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.token = ""
}

// ExpireLe indique jusqu'à quand le token actuel est valable.
func (g *GestionnaireToken) ExpireLe() time.Time {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.expireLe
}

// demanderToken envoie une demande à l'adresse des tokens de Spotify.
// Elle sert au renouvellement ET à l'échange du code de connexion (auth.go).
func demanderToken(h *http.Client, clientID, clientSecret string, parametres url.Values) (reponseToken, error) {
	var r reponseToken
	requete, err := http.NewRequest(http.MethodPost, urlToken, strings.NewReader(parametres.Encode()))
	if err != nil {
		return r, err
	}
	requete.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	// SetBasicAuth envoie "Authorization: Basic base64(clientID:clientSecret)",
	// le format exigé par Spotify.
	requete.SetBasicAuth(clientID, clientSecret)

	reponse, err := h.Do(requete)
	if err != nil {
		return r, fmt.Errorf("%w : serveur de token injoignable : %v", ErrIndisponible, err)
	}
	defer reponse.Body.Close()

	if reponse.StatusCode != http.StatusOK {
		// 400 / 401 ici = identifiants faux, ou refresh token révoqué.
		detail, _ := io.ReadAll(io.LimitReader(reponse.Body, 500))
		if reponse.StatusCode == http.StatusBadRequest && strings.Contains(string(detail), "invalid_grant") {
			return r, fmt.Errorf("%w : %s", ErrSessionExpiree, strings.TrimSpace(string(detail)))
		}
		return r, fmt.Errorf("token refusé par Spotify (HTTP %d) : %s", reponse.StatusCode, strings.TrimSpace(string(detail)))
	}
	if err := json.NewDecoder(reponse.Body).Decode(&r); err != nil {
		return r, fmt.Errorf("réponse de token illisible : %w", err)
	}
	if r.AccessToken == "" {
		return r, fmt.Errorf("Spotify n'a pas renvoyé de token")
	}
	return r, nil
}

// renouveler demande un nouveau token à Spotify.
// Attention : elle doit être appelée avec g.mu déjà verrouillé.
func (g *GestionnaireToken) renouveler() (string, error) {
	r, err := demanderToken(g.http, g.clientID, g.clientSecret, g.parametres())
	if err != nil {
		return "", err
	}
	g.token = r.AccessToken
	g.expireLe = time.Now().Add(time.Duration(r.ExpiresIn) * time.Second)
	if g.quandRecu != nil {
		g.quandRecu(r)
	}
	log.Printf("spotify : nouveau token %s obtenu, valable jusqu'à %s", g.nom, g.expireLe.Format("15:04:05"))
	return g.token, nil
}

// DemarrerRenouvellementAuto lance une goroutine (une tâche qui tourne en
// parallèle du reste du programme) qui renouvelle le token juste avant
// qu'il expire, sans attendre qu'un visiteur en ait besoin.
//
// Comme Spotify donne des tokens d'1 h, elle se réveille environ toutes les
// 59 minutes. Elle s'arrête quand ctx est annulé (arrêt du serveur, déconnexion).
func (g *GestionnaireToken) DemarrerRenouvellementAuto(ctx context.Context) {
	go func() {
		for {
			// 1. Combien de temps attendre avant le prochain renouvellement ?
			g.mu.Lock()
			attente := time.Until(g.expireLe.Add(-marge))
			g.mu.Unlock()
			if attente < 0 {
				attente = 0 // pas encore de token (ou déjà expiré) : on y va tout de suite
			}

			// 2. On dort jusque-là... sauf si on nous demande de nous arrêter.
			select {
			case <-ctx.Done():
				return
			case <-time.After(attente):
			}

			// 3. On renouvelle.
			g.mu.Lock()
			_, err := g.renouveler()
			g.mu.Unlock()

			// 4. En cas d'échec (Internet coupé...), on réessaie dans 30 s
			//    au lieu de boucler sans arrêt.
			if err != nil {
				log.Printf("spotify : renouvellement automatique (%s) échoué : %v (nouvel essai dans 30 s)", g.nom, err)
				select {
				case <-ctx.Done():
					return
				case <-time.After(30 * time.Second):
				}
			}
		}
	}()
}
