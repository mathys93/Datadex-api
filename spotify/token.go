// Package spotify contient tout ce qui parle à l'API Spotify :
//   - token.go  : obtenir et renouveler le token d'accès ;
//   - client.go : appeler les endpoints avec ce token ;
//   - types.go  : les structs qui reçoivent le JSON.
package spotify

import (
	"context"
	"encoding/json"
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

// Ce que Spotify renvoie quand on demande un token :
//
//	{ "access_token": "BQD...", "token_type": "Bearer", "expires_in": 3600 }
type reponseToken struct {
	AccessToken string `json:"access_token"`
	TokenType   string `json:"token_type"`
	ExpiresIn   int    `json:"expires_in"` // durée de validité en secondes (3600 = 1 h)
}

// GestionnaireToken garde le token en mémoire et le renouvelle quand il le faut.
type GestionnaireToken struct {
	clientID     string
	clientSecret string
	http         *http.Client

	// mu (un « verrou ») empêche deux parties du programme de modifier
	// le token en même temps : sur un site web, plusieurs visiteurs
	// peuvent arriver au même moment, chacun dans sa propre goroutine.
	mu       sync.Mutex
	token    string
	expireLe time.Time
}

// NouveauGestionnaireToken prépare le gestionnaire. Aucun appel réseau ici :
// le premier token sera demandé au premier besoin.
func NouveauGestionnaireToken(clientID, clientSecret string, h *http.Client) *GestionnaireToken {
	return &GestionnaireToken{clientID: clientID, clientSecret: clientSecret, http: h}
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

// renouveler demande un nouveau token à Spotify.
// Attention : elle doit être appelée avec g.mu déjà verrouillé.
func (g *GestionnaireToken) renouveler() (string, error) {
	// Le corps de la requête : grant_type=client_credentials
	// (« je suis une application, voici mes identifiants »).
	corps := url.Values{"grant_type": {"client_credentials"}}.Encode()

	requete, err := http.NewRequest(http.MethodPost, urlToken, strings.NewReader(corps))
	if err != nil {
		return "", err
	}
	requete.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	// SetBasicAuth envoie "Authorization: Basic base64(clientID:clientSecret)",
	// le format exigé par Spotify.
	requete.SetBasicAuth(g.clientID, g.clientSecret)

	reponse, err := g.http.Do(requete)
	if err != nil {
		return "", fmt.Errorf("%w : serveur de token injoignable : %v", ErrIndisponible, err)
	}
	defer reponse.Body.Close()

	if reponse.StatusCode != http.StatusOK {
		// 400 / 401 ici = Client ID ou Client Secret faux.
		detail, _ := io.ReadAll(io.LimitReader(reponse.Body, 500))
		return "", fmt.Errorf("token refusé par Spotify (HTTP %d) : %s", reponse.StatusCode, strings.TrimSpace(string(detail)))
	}

	var r reponseToken
	if err := json.NewDecoder(reponse.Body).Decode(&r); err != nil {
		return "", fmt.Errorf("réponse de token illisible : %w", err)
	}
	if r.AccessToken == "" {
		return "", fmt.Errorf("Spotify n'a pas renvoyé de token")
	}

	g.token = r.AccessToken
	g.expireLe = time.Now().Add(time.Duration(r.ExpiresIn) * time.Second)
	log.Printf("spotify : nouveau token obtenu, valable jusqu'à %s", g.expireLe.Format("15:04:05"))
	return g.token, nil
}

// DemarrerRenouvellementAuto lance une goroutine (une tâche qui tourne en
// parallèle du reste du programme) qui renouvelle le token juste avant
// qu'il expire, sans attendre qu'un visiteur en ait besoin.
//
// Comme Spotify donne des tokens d'1 h, elle se réveille environ toutes les
// 59 minutes. Elle s'arrête quand ctx est annulé (arrêt du serveur).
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
				log.Printf("spotify : renouvellement automatique échoué : %v (nouvel essai dans 30 s)", err)
				select {
				case <-ctx.Done():
					return
				case <-time.After(30 * time.Second):
				}
			}
		}
	}()
}
