// Package authkit provides pluggable authentication providers for self-hosted Go apps.
package authkit

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"time"
)

// HasRole reports whether user has one of the requested application roles.
// Applications own the meaning and assignment of roles beyond authkit's admin/member defaults.
func HasRole(user *User, roles ...string) bool {
	if user == nil {
		return false
	}
	for _, role := range roles {
		if user.Role == role {
			return true
		}
	}
	return false
}

// RequireRole adds an authorization gate on top of a configured Provider.
func RequireRole(provider Provider, next http.Handler, roles ...string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, err := provider.User(r)
		if err != nil {
			http.Error(w, "Authentication storage unavailable", http.StatusInternalServerError)
			return
		}
		if !HasRole(user, roles...) {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), userContextKey{}, user)))
	})
}

type Mode string

const (
	ModeNone     Mode = "none"
	ModePasskey  Mode = "passkey"
	ModePocketID Mode = "pocketid"
)

var ErrProviderUnavailable = errors.New("authentication provider is not installed")

type Config struct {
	Mode          Mode
	DisplayName   string
	RPID          string
	Origins       []string
	BootstrapCode string
	CookieName    string
	SecureCookies bool
	OIDCIssuer    string
	OIDCClientID  string
	OIDCSecret    string
	OIDCRedirect  string
	CeremonyTTL   time.Duration
	SessionTTL    time.Duration
	InviteTTL     time.Duration
}

type Provider interface {
	Mode() Mode
	Handler() http.Handler
	User(*http.Request) (*User, error)
	Require(http.Handler) http.Handler
}

type Factory func(Config, Store) (Provider, error)

var providers = struct {
	sync.RWMutex
	m map[Mode]Factory
}{m: make(map[Mode]Factory)}

// RegisterProvider makes an optional provider available to New. Providers should be
// registered from init and must use a unique mode name.
func RegisterProvider(mode Mode, factory Factory) {
	if mode == "" || factory == nil {
		panic("authkit: invalid provider registration")
	}
	providers.Lock()
	defer providers.Unlock()
	if _, exists := providers.m[mode]; exists {
		panic("authkit: provider already registered: " + string(mode))
	}
	providers.m[mode] = factory
}

// New creates the configured provider. An empty mode defaults to none.
func New(config Config, store Store) (Provider, error) {
	if config.Mode == "" {
		config.Mode = ModeNone
	}
	if config.Mode == ModeNone {
		return noneProvider{}, nil
	}
	providers.RLock()
	factory := providers.m[config.Mode]
	providers.RUnlock()
	if factory == nil {
		return nil, ErrProviderUnavailable
	}
	if store == nil {
		return nil, errors.New("authkit: a store is required for this provider")
	}
	return factory(config, store)
}

type noneProvider struct{}

func (noneProvider) Mode() Mode { return ModeNone }
func (noneProvider) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /auth/status", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"mode":"none","authenticated":true}`))
	})
	return mux
}
func (noneProvider) User(*http.Request) (*User, error)      { return nil, nil }
func (noneProvider) Require(next http.Handler) http.Handler { return next }
