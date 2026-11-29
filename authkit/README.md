# CookIndex AuthKit

`github.com/malwikl/cookindex/authkit` is a Go library for adding users and authentication to small self-hosted web apps. It provides three modes:

- `none`: no sign-in gate.
- `passkey`: integrated WebAuthn registration and sign-in.
- `pocketid`: OpenID Connect sign-in against a PocketID issuer.

It also provides first-user bootstrap, single-use invitation codes, sessions, admin/member account roles, an HTTP API, and a reference sign-in and account UI. The UI can be branded with `UIConfig` or replaced completely. The provider API and `Store` interface are the stable integration boundary; recipe permissions and domain-specific roles remain the consuming app's responsibility.

## Storage

`SQLiteStore` adds `auth_*` tables to a caller-provided `*sql.DB`; it does not open or own a database connection. This is the recommended default when an app already uses SQLite: application data and auth records share backup and transaction boundaries, and deployment needs only one persistent file. AuthKit never creates app tables.

Implement `Store` to use another persistence model. A consuming app can adapt its current user store without copying provider logic. Store methods must enforce atomic first-user creation, single-use invitation redemption, and protection for the last administrator.

## Quick integration

```go
store, err := authkit.NewSQLiteStore(db)
if err != nil { return err }

provider, err := authkit.New(authkit.Config{
    Mode:          authkit.ModePasskey,
    DisplayName:   "My App",
    RPID:          "app.example.org",
    Origins:       []string{"https://app.example.org"},
    BootstrapCode: os.Getenv("AUTH_BOOTSTRAP_CODE"),
    SecureCookies: true,
}, store)
if err != nil { return err }

appMux := http.NewServeMux() // register application routes here
rootMux := http.NewServeMux()
rootMux.Handle("/auth", authkit.UIHandler(authkit.UIConfig{
    ApplicationName: "My App",
    AccentColor:     "#345c45",
    CSS:             ".card{max-width:42rem}",
}))
rootMux.Handle("/auth/", provider.Handler())
rootMux.Handle("/", provider.Require(appMux)) // keep /auth/* outside the app gate
appHandler := rootMux
```

For PocketID, use `ModePocketID` and set `OIDCIssuer`, `OIDCClientID`, `OIDCSecret`, `OIDCRedirect`, `Origins`, and a bootstrap code. The redirect URL must match the OIDC client configuration. Passkey origins must be exact origins and the RP ID must match the public hostname.

`UserFromContext` reads the authenticated user added by `Provider.Require`. `RequireRole(provider, handler, "admin")` and `HasRole(user, ...)` are small generic helpers. The built-in management API restricts account administration to `admin`; apps should add their own permission checks around their own routes.

## API and UI customization

Mount `provider.Handler()` under `/auth/`. The built-in endpoints expose status, passkey or PocketID flows, logout, current user, invitation creation, and user administration. `UIHandler` is a functional reference UI that calls this API; use it as-is for basic applications, customize its branding, or write an app-specific frontend that calls the same endpoints. It deliberately contains no application navigation or domain-specific permission assumptions.

The package's in-memory WebAuthn and OIDC ceremony state is short-lived and single-process. Run one application instance behind the reverse proxy unless a future shared ceremony store is implemented. Passkey sessions default to 30 days; PocketID sessions default to 24 hours. These are local app sessions, so disabling an account at PocketID does not immediately revoke an existing CookIndex session. An administrator can revoke it by removing the local user. HTTPS is required for passkeys outside localhost. Keep secure cookies enabled on public deployments.

## Reuse across repositories

Recommended path for CookIndex and Pushie:

1. **Keep this module self-contained.** It owns WebAuthn/OIDC protocol handling, session cookies, generic account lifecycle, invitation redemption, default roles, and the reference UI. Each application owns its business permissions and domain user profile fields.
2. **Use an adapter where storage differs.** CookIndex uses `SQLiteStore` in its existing recipes database. Pushie can implement `authkit.Store` over its existing store so its account and app-specific state stay in the current database. Avoid a second auth-only SQLite file by default; it complicates backups and makes account changes harder to transact with application data.
3. **Develop against the local module first.** During joint development, add a local `replace` to the consuming app's `go.mod`. Remove it before a consumer release.
4. **Release the nested Go module with prefixed tags.** For example, tag this repository `authkit/v0.1.0`, then depend on `github.com/malwikl/cookindex/authkit v0.1.0`. Keep AuthKit's SemVer independent of CookIndex's application releases.
5. **Migrate one consumer at a time.** For Pushie, first write an adapter and map its existing users and roles; then switch its HTTP flows to AuthKit. Preserve stable user IDs and do not discard existing credentials, invitations, or sessions during the migration.
6. **Protect compatibility.** Before v1, document breaking changes. After v1, keep `Store` and HTTP API changes SemVer-compatible; evolve persistence with additive, versioned migrations. Add CI in each consumer to build against the released module and run its own app-level authorization checks.

For stricter isolation or independently managed databases, the `Store` adapter allows a dedicated auth database. Choose that only when separate backup, retention, or ownership boundaries are intentional.
