# UIKitTest

CookIndex uses `github.com/malwikl/uikittest` at the version pinned in `go.mod`. The app imports the public `ui` package and serves its embedded assets under `/ui/`.

When upgrading the dependency, update the version and checksums, then bump the shell cache version in `internal/app/web/pwa/sw.js`. Keep recipe content, server actions, and translations in CookIndex.

For builds using a private UIKitTest repository, configure GitHub read access and
set `GOPRIVATE=github.com/malwikl/uikittest` when downloading Go modules. For
Docker, pass `--build-arg GOPRIVATE=github.com/malwikl/uikittest` and provide GitHub
credentials as `--secret id=go_netrc,src=/path/to/netrc`. BuildKit mounts the
credentials for dependency download.

GitHub Actions uses the read-only UIKitTest deploy key stored as
`UIKITTEST_DEPLOY_KEY` in CookIndex. Jobs that download the module skip fork and
Dependabot pull requests because GitHub withholds that repository secret. Go
and Docker build caches containing private module source stay off GitHub Actions
shared caches.
