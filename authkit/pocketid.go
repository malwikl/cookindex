package authkit

import (
	"context"
	"crypto/subtle"
	"errors"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

type oidcFlow struct {
	name       string
	nonce      string
	inviteHash string
	firstUser  bool
	expires    time.Time
}

type pocketIDProvider struct {
	config PasskeyConfig
	store  Store
	oidc   *oidc.Provider
	oauth  oauth2.Config
	verify *oidc.IDTokenVerifier
	mu     sync.Mutex
	flows  map[string]oidcFlow
	rate   map[string]rateWindow
}

func init() { RegisterProvider(ModePocketID, newPocketIDProvider) }

func newPocketIDProvider(config Config, store Store) (Provider, error) {
	return newPocketID(PasskeyConfig{Config: config, SessionTTL: config.SessionTTL, InviteTTL: config.InviteTTL}, store)
}

func newPocketID(config PasskeyConfig, store Store) (*pocketIDProvider, error) {
	if config.OIDCIssuer == "" || config.OIDCClientID == "" || config.OIDCSecret == "" || config.OIDCRedirect == "" {
		return nil, errors.New("authkit: PocketID requires issuer, client ID, client secret, and redirect URL")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	provider, err := oidc.NewProvider(ctx, strings.TrimSuffix(config.OIDCIssuer, "/"))
	if err != nil {
		return nil, err
	}
	name := config.DisplayName
	if name == "" {
		name = "CookIndex"
	}
	if config.CookieName == "" {
		if config.SecureCookies {
			config.CookieName = "__Host-cookindex_session"
		} else {
			config.CookieName = "cookindex_session_dev"
		}
	}
	if config.SessionTTL <= 0 {
		config.SessionTTL = 24 * time.Hour
	}
	if config.InviteTTL <= 0 {
		config.InviteTTL = 7 * 24 * time.Hour
	}
	return &pocketIDProvider{
		config: config, store: store, oidc: provider,
		oauth: oauth2.Config{
			ClientID: config.OIDCClientID, ClientSecret: config.OIDCSecret, RedirectURL: config.OIDCRedirect,
			Endpoint: provider.Endpoint(), Scopes: []string{oidc.ScopeOpenID, "profile", "email"},
		},
		verify: provider.Verifier(&oidc.Config{ClientID: config.OIDCClientID}),
		flows:  make(map[string]oidcFlow), rate: make(map[string]rateWindow),
	}, nil
}

func (p *pocketIDProvider) Mode() Mode { return ModePocketID }

func (p *pocketIDProvider) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /auth/status", p.status)
	mux.HandleFunc("GET /auth/me", p.me)
	mux.HandleFunc("POST /auth/pocketid/start", p.guard(p.start))
	mux.HandleFunc("GET /auth/pocketid/callback", p.callback)
	mux.HandleFunc("POST /auth/logout", p.guard(p.logout))
	mux.HandleFunc("POST /auth/invitations", p.guard(p.createInvitation))
	mux.HandleFunc("GET /auth/users", p.guard(p.listUsers))
	mux.HandleFunc("PUT /auth/users/{id}/role", p.guard(p.setUserRole))
	mux.HandleFunc("DELETE /auth/users/{id}", p.guard(p.deleteUser))
	return mux
}

func (p *pocketIDProvider) status(w http.ResponseWriter, r *http.Request) {
	count, err := p.store.CountUsers(r.Context())
	if err != nil {
		writeFailure(w, http.StatusInternalServerError, "Authentication storage is unavailable")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"mode": ModePocketID, "firstUser": count == 0, "authenticated": p.hasSession(r)})
}

func (p *pocketIDProvider) me(w http.ResponseWriter, r *http.Request) {
	user, err := p.User(r)
	if err != nil || user == nil {
		writeFailure(w, http.StatusUnauthorized, "Authentication required")
		return
	}
	writeJSON(w, http.StatusOK, publicUser(user))
}

func (p *pocketIDProvider) guard(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		allowed := false
		for _, expected := range p.config.Origins {
			if subtle.ConstantTimeCompare([]byte(origin), []byte(expected)) == 1 {
				allowed = true
				break
			}
		}
		if !allowed {
			writeFailure(w, http.StatusForbidden, "Request origin is not allowed")
			return
		}
		if !p.allow(r.RemoteAddr) {
			w.Header().Set("Retry-After", "60")
			writeFailure(w, http.StatusTooManyRequests, "Too many authentication requests")
			return
		}
		next(w, r)
	}
}

func (p *pocketIDProvider) allow(remoteAddr string) bool {
	ip, _, err := net.SplitHostPort(remoteAddr)
	if err == nil {
		remoteAddr = ip
	}
	now := time.Now()
	p.mu.Lock()
	defer p.mu.Unlock()
	window := p.rate[remoteAddr]
	if !now.Before(window.until) {
		window = rateWindow{until: now.Add(time.Minute)}
	}
	window.count++
	p.rate[remoteAddr] = window
	return window.count <= 30
}

func (p *pocketIDProvider) start(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Code string `json:"code"`
		Name string `json:"name"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	input.Name = strings.TrimSpace(input.Name)
	count, err := p.store.CountUsers(r.Context())
	if err != nil {
		writeFailure(w, http.StatusInternalServerError, "Authentication storage is unavailable")
		return
	}
	flow := oidcFlow{expires: time.Now().Add(defaultCeremonyTTL)}
	if count == 0 {
		if p.config.BootstrapCode == "" || !constantEqual(input.Code, p.config.BootstrapCode) || !validName(input.Name) {
			writeFailure(w, http.StatusForbidden, "First-user setup code or name is invalid")
			return
		}
		flow.name, flow.firstUser = input.Name, true
	} else {
		if input.Code != "" {
			if len(input.Code) < 32 || len(input.Code) > 256 {
				writeFailure(w, http.StatusForbidden, "Invitation is invalid or expired")
				return
			}
			flow.inviteHash = HashSecret(input.Code)
			invite, err := p.store.InvitationByHash(r.Context(), flow.inviteHash)
			if err != nil || invite == nil || !invite.ExpiresAt.After(time.Now()) {
				writeFailure(w, http.StatusForbidden, "Invitation is invalid or expired")
				return
			}
			flow.name = invite.Name
		}
	}
	state, err := randomSecret()
	if err != nil {
		writeFailure(w, http.StatusInternalServerError, "Could not start PocketID sign-in")
		return
	}
	nonce, err := randomSecret()
	if err != nil {
		writeFailure(w, http.StatusInternalServerError, "Could not start PocketID sign-in")
		return
	}
	flow.nonce = nonce
	p.mu.Lock()
	for key, value := range p.flows {
		if !value.expires.After(time.Now()) {
			delete(p.flows, key)
		}
	}
	if len(p.flows) >= 500 {
		p.mu.Unlock()
		writeFailure(w, http.StatusServiceUnavailable, "Authentication service is busy")
		return
	}
	p.flows[state] = flow
	p.mu.Unlock()
	http.SetCookie(w, &http.Cookie{Name: "cookindex_oidc_state", Value: state, Path: "/auth/pocketid/callback", HttpOnly: true, Secure: p.config.SecureCookies, SameSite: http.SameSiteLaxMode, MaxAge: int(defaultCeremonyTTL.Seconds())})
	url := p.oauth.AuthCodeURL(state, oauth2.SetAuthURLParam("nonce", nonce))
	writeJSON(w, http.StatusOK, map[string]string{"url": url})
}

func (p *pocketIDProvider) callback(w http.ResponseWriter, r *http.Request) {
	state := r.URL.Query().Get("state")
	stateCookie, cookieErr := r.Cookie("cookindex_oidc_state")
	if cookieErr != nil || subtle.ConstantTimeCompare([]byte(stateCookie.Value), []byte(state)) != 1 {
		http.Redirect(w, r, "/auth?error=state", http.StatusSeeOther)
		return
	}
	http.SetCookie(w, &http.Cookie{Name: "cookindex_oidc_state", Value: "", Path: "/auth/pocketid/callback", HttpOnly: true, Secure: p.config.SecureCookies, SameSite: http.SameSiteLaxMode, MaxAge: -1})
	p.mu.Lock()
	flow, ok := p.flows[state]
	if ok {
		delete(p.flows, state)
	}
	p.mu.Unlock()
	if !ok || !flow.expires.After(time.Now()) || state == "" {
		http.Redirect(w, r, "/auth?error=expired", http.StatusSeeOther)
		return
	}
	if providerError := r.URL.Query().Get("error"); providerError != "" {
		http.Redirect(w, r, "/auth?error=cancelled", http.StatusSeeOther)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	token, err := p.oauth.Exchange(ctx, r.URL.Query().Get("code"))
	if err != nil {
		http.Redirect(w, r, "/auth?error=verification", http.StatusSeeOther)
		return
	}
	rawIDToken, ok := token.Extra("id_token").(string)
	if !ok || rawIDToken == "" {
		http.Redirect(w, r, "/auth?error=verification", http.StatusSeeOther)
		return
	}
	idToken, err := p.verify.Verify(ctx, rawIDToken)
	if err != nil {
		http.Redirect(w, r, "/auth?error=verification", http.StatusSeeOther)
		return
	}
	var claims struct {
		Subject           string `json:"sub"`
		Name              string `json:"name"`
		PreferredUsername string `json:"preferred_username"`
		Email             string `json:"email"`
		Nonce             string `json:"nonce"`
	}
	if err := idToken.Claims(&claims); err != nil || claims.Subject == "" || subtle.ConstantTimeCompare([]byte(claims.Nonce), []byte(flow.nonce)) != 1 {
		http.Redirect(w, r, "/auth?error=verification", http.StatusSeeOther)
		return
	}
	identityProvider := "pocketid:" + strings.TrimSuffix(p.config.OIDCIssuer, "/")
	user, err := p.store.UserByIdentity(ctx, identityProvider, claims.Subject)
	if err != nil {
		http.Redirect(w, r, "/auth?error=storage", http.StatusSeeOther)
		return
	}
	if user == nil {
		if flow.inviteHash == "" {
			http.Redirect(w, r, "/auth?error=invitation", http.StatusSeeOther)
			return
		}
		name := flow.name
		if name == "" {
			name = claims.PreferredUsername
		}
		if name == "" {
			name = claims.Name
		}
		if name == "" {
			name = claims.Email
		}
		name = strings.TrimSpace(name)
		if !validName(name) {
			http.Redirect(w, r, "/auth?error=profile", http.StatusSeeOther)
			return
		}
		user, err = newUser(name, "member")
		if err != nil {
			http.Redirect(w, r, "/auth?error=storage", http.StatusSeeOther)
			return
		}
		user.Provider, user.Subject = identityProvider, claims.Subject
		if flow.firstUser {
			user.Role = "admin"
			err = p.store.CreateFirstUser(ctx, user)
		} else if flow.inviteHash != "" {
			err = p.store.CreateInvitedUser(ctx, flow.inviteHash, user)
		} else {
			err = errors.New("account requires an invitation")
		}
		if err != nil {
			http.Redirect(w, r, "/auth?error=registration", http.StatusSeeOther)
			return
		}
	}
	if err := p.createSession(ctx, w, user.ID); err != nil {
		http.Redirect(w, r, "/auth?error=storage", http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (p *pocketIDProvider) User(r *http.Request) (*User, error) {
	cookie, err := r.Cookie(p.config.CookieName)
	if err != nil || cookie.Value == "" {
		return nil, nil
	}
	return p.store.UserForSession(r.Context(), HashSecret(cookie.Value))
}

func (p *pocketIDProvider) Require(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, err := p.User(r)
		if err != nil {
			writeFailure(w, http.StatusInternalServerError, "Authentication storage is unavailable")
			return
		}
		if user == nil {
			if r.Method == http.MethodGet && strings.Contains(r.Header.Get("Accept"), "text/html") {
				http.Redirect(w, r, "/auth", http.StatusSeeOther)
				return
			}
			http.Error(w, "Authentication required", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), userContextKey{}, user)))
	})
}

func (p *pocketIDProvider) createSession(ctx context.Context, w http.ResponseWriter, userID string) error {
	token, err := randomSecret()
	if err != nil {
		return err
	}
	expires := time.Now().Add(p.config.SessionTTL)
	if err := p.store.CreateSession(ctx, HashSecret(token), userID, expires); err != nil {
		return err
	}
	http.SetCookie(w, &http.Cookie{Name: p.config.CookieName, Value: token, Path: "/", HttpOnly: true, Secure: p.config.SecureCookies, SameSite: http.SameSiteLaxMode, Expires: expires, MaxAge: int(p.config.SessionTTL.Seconds())})
	return nil
}

func (p *pocketIDProvider) hasSession(r *http.Request) bool {
	user, err := p.User(r)
	return err == nil && user != nil
}

func (p *pocketIDProvider) logout(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie(p.config.CookieName)
	if err == nil && cookie.Value != "" {
		if err := p.store.DeleteSession(r.Context(), HashSecret(cookie.Value)); err != nil {
			writeFailure(w, http.StatusInternalServerError, "Could not end session")
			return
		}
	}
	http.SetCookie(w, &http.Cookie{Name: p.config.CookieName, Value: "", Path: "/", HttpOnly: true, Secure: p.config.SecureCookies, SameSite: http.SameSiteStrictMode, MaxAge: -1})
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (p *pocketIDProvider) createInvitation(w http.ResponseWriter, r *http.Request) {
	user, err := p.User(r)
	if err != nil || user == nil || user.Role != "admin" {
		writeFailure(w, http.StatusForbidden, "Administrator access is required")
		return
	}
	var input struct {
		Name string `json:"name"`
		Days int    `json:"days"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	input.Name = strings.TrimSpace(input.Name)
	if !validName(input.Name) {
		writeFailure(w, http.StatusBadRequest, "Enter a name for the invited user")
		return
	}
	if input.Days == 0 {
		input.Days = int(p.config.InviteTTL / (24 * time.Hour))
	}
	if input.Days < 1 || input.Days > 30 {
		writeFailure(w, http.StatusBadRequest, "Invitation expiry must be between 1 and 30 days")
		return
	}
	code, err := randomSecret()
	if err != nil {
		writeFailure(w, http.StatusInternalServerError, "Could not create invitation")
		return
	}
	expires := time.Now().Add(time.Duration(input.Days) * 24 * time.Hour)
	if err := p.store.CreateInvitation(r.Context(), Invitation{Hash: HashSecret(code), Name: input.Name, CreatedBy: user.ID, ExpiresAt: expires}); err != nil {
		writeFailure(w, http.StatusInternalServerError, "Could not save invitation")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"code": code, "name": input.Name, "expiresAt": expires})
}

func (p *pocketIDProvider) listUsers(w http.ResponseWriter, r *http.Request) {
	user, err := p.User(r)
	if err != nil || user == nil || user.Role != "admin" {
		writeFailure(w, http.StatusForbidden, "Administrator access is required")
		return
	}
	users, err := p.store.ListUsers(r.Context())
	if err != nil {
		writeFailure(w, http.StatusInternalServerError, "Could not read users")
		return
	}
	public := make([]map[string]string, 0, len(users))
	for i := range users {
		public = append(public, publicUser(&users[i]))
	}
	writeJSON(w, http.StatusOK, public)
}

func (p *pocketIDProvider) setUserRole(w http.ResponseWriter, r *http.Request) {
	current, err := p.User(r)
	if err != nil || current == nil || current.Role != "admin" {
		writeFailure(w, http.StatusForbidden, "Administrator access is required")
		return
	}
	var input struct {
		Role string `json:"role"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	if input.Role != "admin" && input.Role != "member" {
		writeFailure(w, http.StatusBadRequest, "Unknown role")
		return
	}
	if err := p.store.SetUserRole(r.Context(), r.PathValue("id"), input.Role); err != nil {
		writeFailure(w, http.StatusConflict, "Could not change role")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (p *pocketIDProvider) deleteUser(w http.ResponseWriter, r *http.Request) {
	current, err := p.User(r)
	if err != nil || current == nil || current.Role != "admin" {
		writeFailure(w, http.StatusForbidden, "Administrator access is required")
		return
	}
	if current.ID == r.PathValue("id") {
		writeFailure(w, http.StatusConflict, "You cannot delete your own account")
		return
	}
	if err := p.store.DeleteUser(r.Context(), r.PathValue("id")); err != nil {
		writeFailure(w, http.StatusConflict, "Could not delete user")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
