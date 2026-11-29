package authkit

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
)

const (
	defaultCeremonyTTL = 5 * time.Minute
	defaultSessionTTL  = 30 * 24 * time.Hour
	defaultInviteTTL   = 7 * 24 * time.Hour
	maxRequestBody     = 64 << 10
)

type ceremony struct {
	kind       string
	user       *User
	inviteHash string
	session    webauthn.SessionData
	expires    time.Time
}

type PasskeyConfig struct {
	Config
	CeremonyTTL time.Duration
	SessionTTL  time.Duration
	InviteTTL   time.Duration
}

type passkeyProvider struct {
	config     PasskeyConfig
	store      Store
	webAuthn   *webauthn.WebAuthn
	mu         sync.Mutex
	ceremonies map[string]ceremony
	rate       map[string]rateWindow
}

type rateWindow struct {
	count int
	until time.Time
}

func init() { RegisterProvider(ModePasskey, newPasskeyProvider) }

func newPasskeyProvider(config Config, store Store) (Provider, error) {
	return newPasskey(PasskeyConfig{Config: config, CeremonyTTL: config.CeremonyTTL, SessionTTL: config.SessionTTL, InviteTTL: config.InviteTTL}, store)
}

func newPasskey(config PasskeyConfig, store Store) (*passkeyProvider, error) {
	if config.RPID == "" || len(config.Origins) == 0 {
		return nil, errors.New("authkit: passkey mode requires an RP ID and allowed origins")
	}
	if config.BootstrapCode == "" {
		return nil, errors.New("authkit: passkey mode requires a first-user bootstrap code")
	}
	if config.DisplayName == "" {
		config.DisplayName = "CookIndex"
	}
	if config.CookieName == "" {
		if config.SecureCookies {
			config.CookieName = "__Host-cookindex_session"
		} else {
			config.CookieName = "cookindex_session_dev"
		}
	}
	if config.CeremonyTTL <= 0 {
		config.CeremonyTTL = defaultCeremonyTTL
	}
	if config.SessionTTL <= 0 {
		config.SessionTTL = defaultSessionTTL
	}
	if config.InviteTTL <= 0 {
		config.InviteTTL = defaultInviteTTL
	}
	wa, err := webauthn.New(&webauthn.Config{
		RPID: config.RPID, RPDisplayName: config.DisplayName, RPOrigins: config.Origins,
		AttestationPreference: protocol.PreferNoAttestation,
		AuthenticatorSelection: protocol.AuthenticatorSelection{
			ResidentKey:        protocol.ResidentKeyRequirementRequired,
			RequireResidentKey: protocol.ResidentKeyRequired(),
			UserVerification:   protocol.VerificationRequired,
		},
		Timeouts: webauthn.TimeoutsConfig{
			Login:        webauthn.TimeoutConfig{Enforce: true},
			Registration: webauthn.TimeoutConfig{Enforce: true},
		},
	})
	if err != nil {
		return nil, err
	}
	return &passkeyProvider{
		config: config, store: store, webAuthn: wa,
		ceremonies: make(map[string]ceremony), rate: make(map[string]rateWindow),
	}, nil
}

func (p *passkeyProvider) Mode() Mode { return ModePasskey }

func (p *passkeyProvider) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /auth/status", p.status)
	mux.HandleFunc("GET /auth/me", p.me)
	mux.HandleFunc("POST /auth/bootstrap/begin", p.guard(p.beginBootstrap))
	mux.HandleFunc("POST /auth/bootstrap/finish", p.guard(p.finishBootstrap))
	mux.HandleFunc("POST /auth/invitations/register/begin", p.guard(p.beginInvitationRegistration))
	mux.HandleFunc("POST /auth/invitations/register/finish", p.guard(p.finishInvitationRegistration))
	mux.HandleFunc("POST /auth/login/begin", p.guard(p.beginLogin))
	mux.HandleFunc("POST /auth/login/finish", p.guard(p.finishLogin))
	mux.HandleFunc("POST /auth/logout", p.guard(p.logout))
	mux.HandleFunc("POST /auth/passkeys/begin", p.guard(p.beginAddPasskey))
	mux.HandleFunc("POST /auth/passkeys/finish", p.guard(p.finishAddPasskey))
	mux.HandleFunc("POST /auth/invitations", p.guard(p.createInvitation))
	mux.HandleFunc("GET /auth/users", p.guard(p.listUsers))
	mux.HandleFunc("PUT /auth/users/{id}/role", p.guard(p.setUserRole))
	mux.HandleFunc("DELETE /auth/users/{id}", p.guard(p.deleteUser))
	return mux
}

func (p *passkeyProvider) status(w http.ResponseWriter, r *http.Request) {
	count, err := p.store.CountUsers(r.Context())
	if err != nil {
		writeFailure(w, http.StatusInternalServerError, "Authentication storage is unavailable")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"mode": ModePasskey, "firstUser": count == 0,
		"authenticated": p.hasSession(r), "rpId": p.config.RPID,
	})
}

func (p *passkeyProvider) me(w http.ResponseWriter, r *http.Request) {
	user, err := p.User(r)
	if err != nil || user == nil {
		writeFailure(w, http.StatusUnauthorized, "Authentication required")
		return
	}
	writeJSON(w, http.StatusOK, publicUser(user))
}

func (p *passkeyProvider) guard(next http.HandlerFunc) http.HandlerFunc {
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

func (p *passkeyProvider) allow(remoteAddr string) bool {
	ip, _, err := net.SplitHostPort(remoteAddr)
	if err == nil {
		remoteAddr = ip
	}
	now := time.Now()
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.rate) > 10000 {
		for key, window := range p.rate {
			if now.After(window.until) {
				delete(p.rate, key)
			}
		}
	}
	window := p.rate[remoteAddr]
	if !now.Before(window.until) {
		window = rateWindow{until: now.Add(time.Minute)}
	}
	window.count++
	p.rate[remoteAddr] = window
	return window.count <= 30
}

type ceremonyInput struct {
	CeremonyID string          `json:"ceremonyId"`
	Response   json.RawMessage `json:"response"`
}

func (p *passkeyProvider) input(w http.ResponseWriter, r *http.Request, kind string) (ceremony, ceremonyInput, bool) {
	var input ceremonyInput
	if !decodeJSON(w, r, &input) || len(input.CeremonyID) < 32 || len(input.Response) == 0 {
		writeFailure(w, http.StatusBadRequest, "Invalid authentication response")
		return ceremony{}, input, false
	}
	value, ok := p.take(input.CeremonyID, kind)
	if !ok {
		writeFailure(w, http.StatusUnauthorized, "Authentication request expired or already used")
		return ceremony{}, input, false
	}
	return value, input, true
}

func (p *passkeyProvider) beginBootstrap(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Name string `json:"name"`
		Code string `json:"code"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	input.Name = strings.TrimSpace(input.Name)
	if !validName(input.Name) || !constantEqual(input.Code, p.config.BootstrapCode) {
		writeFailure(w, http.StatusForbidden, "First-user setup code or name is invalid")
		return
	}
	count, err := p.store.CountUsers(r.Context())
	if err != nil || count != 0 {
		writeFailure(w, http.StatusConflict, "First-user setup is no longer available")
		return
	}
	user, err := newUser(input.Name, "admin")
	if err != nil {
		writeFailure(w, http.StatusInternalServerError, "Could not create account")
		return
	}
	options, session, err := p.webAuthn.BeginRegistration(user)
	if err != nil {
		writeFailure(w, http.StatusInternalServerError, "Could not start passkey setup")
		return
	}
	id, err := p.put(ceremony{kind: "bootstrap", user: user, session: *session})
	if err != nil {
		writeFailure(w, http.StatusServiceUnavailable, "Authentication service is busy")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ceremonyId": id, "options": options})
}

func (p *passkeyProvider) finishBootstrap(w http.ResponseWriter, r *http.Request) {
	value, input, ok := p.input(w, r, "bootstrap")
	if !ok {
		return
	}
	credential, err := p.webAuthn.FinishRegistration(value.user, value.session, requestWithBody(r, input.Response))
	if err != nil {
		writeFailure(w, http.StatusUnauthorized, "Passkey registration could not be verified")
		return
	}
	value.user.Credentials = append(value.user.Credentials, *credential)
	if err := p.store.CreateFirstUser(r.Context(), value.user); err != nil {
		writeFailure(w, http.StatusConflict, "First-user setup was already completed")
		return
	}
	if err := p.createSession(r.Context(), w, value.user.ID); err != nil {
		writeFailure(w, http.StatusInternalServerError, "Could not create session")
		return
	}
	writeJSON(w, http.StatusCreated, publicUser(value.user))
}

func (p *passkeyProvider) beginInvitationRegistration(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Code string `json:"code"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	if len(input.Code) < 32 || len(input.Code) > 256 {
		writeFailure(w, http.StatusForbidden, "Invitation is invalid or expired")
		return
	}
	hash := HashSecret(input.Code)
	invite, err := p.store.InvitationByHash(r.Context(), hash)
	if err != nil || invite == nil || !invite.ExpiresAt.After(time.Now()) {
		writeFailure(w, http.StatusForbidden, "Invitation is invalid or expired")
		return
	}
	user, err := newUser(invite.Name, "member")
	if err != nil {
		writeFailure(w, http.StatusInternalServerError, "Could not create account")
		return
	}
	options, session, err := p.webAuthn.BeginRegistration(user)
	if err != nil {
		writeFailure(w, http.StatusInternalServerError, "Could not start passkey setup")
		return
	}
	id, err := p.put(ceremony{kind: "invite", user: user, inviteHash: hash, session: *session})
	if err != nil {
		writeFailure(w, http.StatusServiceUnavailable, "Authentication service is busy")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ceremonyId": id, "options": options, "name": user.Name})
}

func (p *passkeyProvider) finishInvitationRegistration(w http.ResponseWriter, r *http.Request) {
	value, input, ok := p.input(w, r, "invite")
	if !ok {
		return
	}
	credential, err := p.webAuthn.FinishRegistration(value.user, value.session, requestWithBody(r, input.Response))
	if err != nil {
		writeFailure(w, http.StatusUnauthorized, "Passkey registration could not be verified")
		return
	}
	value.user.Credentials = append(value.user.Credentials, *credential)
	if err := p.store.CreateInvitedUser(r.Context(), value.inviteHash, value.user); err != nil {
		writeFailure(w, http.StatusConflict, "Invitation was already used or expired")
		return
	}
	if err := p.createSession(r.Context(), w, value.user.ID); err != nil {
		writeFailure(w, http.StatusInternalServerError, "Could not create session")
		return
	}
	writeJSON(w, http.StatusCreated, publicUser(value.user))
}

func (p *passkeyProvider) beginLogin(w http.ResponseWriter, r *http.Request) {
	options, session, err := p.webAuthn.BeginDiscoverableLogin()
	if err != nil {
		writeFailure(w, http.StatusInternalServerError, "Could not start passkey sign-in")
		return
	}
	id, err := p.put(ceremony{kind: "login", session: *session})
	if err != nil {
		writeFailure(w, http.StatusServiceUnavailable, "Authentication service is busy")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ceremonyId": id, "options": options})
}

func (p *passkeyProvider) finishLogin(w http.ResponseWriter, r *http.Request) {
	value, input, ok := p.input(w, r, "login")
	if !ok {
		return
	}
	found, credential, err := p.webAuthn.FinishPasskeyLogin(func(rawID, handle []byte) (webauthn.User, error) {
		return p.store.UserByCredential(r.Context(), rawID, handle)
	}, value.session, requestWithBody(r, input.Response))
	if err != nil {
		writeFailure(w, http.StatusUnauthorized, "Passkey sign-in could not be verified")
		return
	}
	user, ok := found.(*User)
	if !ok || user == nil {
		writeFailure(w, http.StatusInternalServerError, "Authentication store returned an invalid user")
		return
	}
	if err := p.store.PutCredential(r.Context(), user.ID, *credential, true); err != nil {
		writeFailure(w, http.StatusInternalServerError, "Could not update passkey")
		return
	}
	if err := p.createSession(r.Context(), w, user.ID); err != nil {
		writeFailure(w, http.StatusInternalServerError, "Could not create session")
		return
	}
	writeJSON(w, http.StatusOK, publicUser(user))
}

func (p *passkeyProvider) beginAddPasskey(w http.ResponseWriter, r *http.Request) {
	user, err := p.User(r)
	if err != nil || user == nil {
		writeFailure(w, http.StatusUnauthorized, "Sign in to add a passkey")
		return
	}
	options, session, err := p.webAuthn.BeginRegistration(user)
	if err != nil {
		writeFailure(w, http.StatusInternalServerError, "Could not start passkey setup")
		return
	}
	id, err := p.put(ceremony{kind: "add-passkey", user: user, session: *session})
	if err != nil {
		writeFailure(w, http.StatusServiceUnavailable, "Authentication service is busy")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ceremonyId": id, "options": options})
}

func (p *passkeyProvider) finishAddPasskey(w http.ResponseWriter, r *http.Request) {
	value, input, ok := p.input(w, r, "add-passkey")
	if !ok {
		return
	}
	current, err := p.User(r)
	if err != nil || current == nil || value.user.ID != current.ID {
		writeFailure(w, http.StatusUnauthorized, "Sign in again to add a passkey")
		return
	}
	credential, err := p.webAuthn.FinishRegistration(value.user, value.session, requestWithBody(r, input.Response))
	if err != nil {
		writeFailure(w, http.StatusUnauthorized, "Passkey registration could not be verified")
		return
	}
	if err := p.store.PutCredential(r.Context(), current.ID, *credential, false); err != nil {
		writeFailure(w, http.StatusConflict, "Passkey is already registered or could not be saved")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]bool{"ok": true})
}

func (p *passkeyProvider) createInvitation(w http.ResponseWriter, r *http.Request) {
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
	invite := Invitation{Hash: HashSecret(code), Name: input.Name, CreatedBy: user.ID, ExpiresAt: expires}
	if err := p.store.CreateInvitation(r.Context(), invite); err != nil {
		writeFailure(w, http.StatusInternalServerError, "Could not save invitation")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"code": code, "name": input.Name, "expiresAt": expires})
}

func (p *passkeyProvider) listUsers(w http.ResponseWriter, r *http.Request) {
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

func (p *passkeyProvider) setUserRole(w http.ResponseWriter, r *http.Request) {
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

func (p *passkeyProvider) deleteUser(w http.ResponseWriter, r *http.Request) {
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

func (p *passkeyProvider) logout(w http.ResponseWriter, r *http.Request) {
	token, err := r.Cookie(p.config.CookieName)
	if err == nil && token.Value != "" {
		if err := p.store.DeleteSession(r.Context(), HashSecret(token.Value)); err != nil {
			writeFailure(w, http.StatusInternalServerError, "Could not end session")
			return
		}
	}
	http.SetCookie(w, &http.Cookie{
		Name: p.config.CookieName, Value: "", Path: "/", HttpOnly: true,
		Secure: p.config.SecureCookies, SameSite: http.SameSiteStrictMode, MaxAge: -1,
	})
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (p *passkeyProvider) User(r *http.Request) (*User, error) {
	cookie, err := r.Cookie(p.config.CookieName)
	if err != nil || cookie.Value == "" {
		return nil, nil
	}
	return p.store.UserForSession(r.Context(), HashSecret(cookie.Value))
}

func (p *passkeyProvider) Require(next http.Handler) http.Handler {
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

type userContextKey struct{}

func UserFromContext(ctx context.Context) *User {
	user, _ := ctx.Value(userContextKey{}).(*User)
	return user
}

func (p *passkeyProvider) hasSession(r *http.Request) bool {
	user, err := p.User(r)
	return err == nil && user != nil
}

func (p *passkeyProvider) createSession(ctx context.Context, w http.ResponseWriter, userID string) error {
	token, err := randomSecret()
	if err != nil {
		return err
	}
	expires := time.Now().Add(p.config.SessionTTL)
	if err := p.store.CreateSession(ctx, HashSecret(token), userID, expires); err != nil {
		return err
	}
	http.SetCookie(w, &http.Cookie{
		Name: p.config.CookieName, Value: token, Path: "/", HttpOnly: true,
		Secure: p.config.SecureCookies, SameSite: http.SameSiteStrictMode,
		Expires: expires, MaxAge: int(p.config.SessionTTL.Seconds()),
	})
	return nil
}

func (p *passkeyProvider) put(value ceremony) (string, error) {
	id, err := randomSecret()
	if err != nil {
		return "", err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	now := time.Now()
	for key, current := range p.ceremonies {
		if !current.expires.After(now) {
			delete(p.ceremonies, key)
		}
	}
	if len(p.ceremonies) >= 500 {
		return "", errors.New("too many pending ceremonies")
	}
	value.expires = now.Add(p.config.CeremonyTTL)
	p.ceremonies[id] = value
	return id, nil
}

func (p *passkeyProvider) take(id, kind string) (ceremony, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	value, ok := p.ceremonies[id]
	if ok {
		delete(p.ceremonies, id)
	}
	return value, ok && value.kind == kind && value.expires.After(time.Now())
}

func newUser(name, role string) (*User, error) {
	id, err := randomSecret()
	if err != nil {
		return nil, err
	}
	return &User{ID: id, Name: name, Role: role, CreatedAt: time.Now().UTC(), Credentials: []webauthn.Credential{}}, nil
}

func randomSecret() (string, error) {
	data := make([]byte, 32)
	if _, err := rand.Read(data); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(data), nil
}

func validName(name string) bool {
	return name != "" && len(name) <= 80 && strings.TrimSpace(name) == name && !strings.ContainsAny(name, "\r\n\x00")
}

func constantEqual(left, right string) bool {
	if len(left) == 0 || len(right) == 0 {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(left), []byte(right)) == 1
}

func requestWithBody(r *http.Request, body []byte) *http.Request {
	copy := r.Clone(r.Context())
	copy.Body = io.NopCloser(bytes.NewReader(body))
	copy.ContentLength = int64(len(body))
	return copy
}

func decodeJSON(w http.ResponseWriter, r *http.Request, target any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBody)
	decoder := json.NewDecoder(r.Body)
	if err := decoder.Decode(target); err != nil {
		writeFailure(w, http.StatusBadRequest, "Invalid request body")
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeFailure(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func publicUser(user *User) map[string]string {
	return map[string]string{"id": user.ID, "name": user.Name, "role": user.Role}
}
