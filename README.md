# CookIndex

CookIndex is a self-hosted recipe collection and cooking app. Import a Mela archive or paste a public recipe URL, then organize, edit, and cook your recipes from any browser. The Go server embeds the web interface and stores recipes and photos in SQLite. An optional Python helper handles recipe websites.

![CookIndex recipe library showing four sample recipes with photos, cooking times, servings, and categories](docs/cookindex-library.jpg)

## What you can do

- Import a `.melarecipes` archive, add recipes from public websites, and export individual recipes or the full collection in Mela format.
- Search the collection, group by category, edit ingredients and instructions, and replace recipe photos.
- Scale portions, switch between metric and US customary units, and open a dedicated cooking view with a timer.
- Install the web app on supported browsers. It keeps read-only copies of the 20 most recently opened recipes for offline use.
- Use the interface in English or German, with light and dark appearance options.

## Build and run for development

Install Docker with Compose v2, then run from this directory:

```sh
docker compose -f deploy/compose.dev.yml build --no-cache
docker compose -f deploy/compose.dev.yml up -d
```

Open <http://127.0.0.1:8080>. If port 8080 is already in use, start with `MYRECIPES_PORT=8081 docker compose -f deploy/compose.dev.yml up -d` and open <http://127.0.0.1:8081>.

The build refreshes AuthKit from the latest Go module release. Rebuild to update an existing image. The image includes the Python dependencies for URL import. The development Compose file stores SQLite data in the named `recipes` volume at `/data/recipes.db`. `docker compose -f deploy/compose.dev.yml down` preserves the volume. Add `-v` to delete it. Back up the volume or export the collection before removing it.

For Docker without Compose:

```sh
docker buildx build --no-cache-filter go-build --load -t cookindex .
docker run --rm -p 127.0.0.1:8080:8080 -v cookindex-data:/data cookindex
```

The service binds to localhost on the host by default. Authentication is optional and can be configured as described below. For remote use, use HTTPS and set the authentication origin to the public URL. Configure the proxy to accept request bodies up to 513 MiB if you want to import large Mela archives. Offline installation works over HTTPS or on localhost when authentication is disabled.

## Run locally without Docker

You need Go 1.26 or later. Python is required only for importing recipes from websites.

```sh
go get github.com/malwikl/authkit@latest
go run ./cmd/cookindex
```

Open <http://127.0.0.1:8080>. The server creates `recipes.db` in the working directory if needed. Use `-db /path/to/recipes.db` to choose another database and `-addr 127.0.0.1:8081` to change the listening address.

Use `make build` and `make test` for local builds and tests. Both refresh AuthKit
with `go get github.com/malwikl/authkit@latest`, matching the container and CI
policy. Go records the resolved release in `go.mod`/`go.sum`; it is not a fixed
release policy. Plain `go build`/`go test` use that recorded dependency.

To enable URL imports, create a Python 3.13 environment and install the same package versions used by the container:

```sh
python3.13 -m venv .venv
.venv/bin/python -m pip install -r requirements.txt
RECIPE_SCRAPERS_PYTHON="$PWD/.venv/bin/python" go run ./cmd/cookindex
```

When `RECIPE_SCRAPERS_PYTHON` is unset, the app looks for `python3` on its PATH.

## Import, edit, and cook

All recipes appear together in **Recipes**, regardless of how they were added. Use categories, search, Favorites, or Want to cook to find recipes, and optional **Cookbooks** to organize them. A recipe's source remains visible on its detail page. Archive destinations are retained only for safe repeat imports, not as library browsing groups. Older collection and origin browsing URLs open the unified library.

Open **Settings → Import archive** to select a Mela export. CookIndex proposes a collection when it can match the archive to existing recipes. Confirm the destination, choose another collection, or create one. The preview offers three modes for an existing collection:

- **Replace the collection** updates matching recipes, adds new recipes, and removes recipes missing from the archive.
- **Overwrite existing recipes** updates matching recipes and adds new recipes while keeping recipes missing from the archive.
- **Delta import** only adds new recipes. Existing recipes are left as they are.

Matching recipes keep their categories and cookbook memberships. To choose a destination and mode from the command line:

```sh
go run ./cmd/cookindex -db recipes.db -import /path/to/collection.melarecipes -import-collection "Weeknight meals" -import-mode overwrite
```

Use **Import from link** to review a recipe from a public HTTP(S) page before saving. The server downloads the page, then passes the HTML to `recipe-scrapers`. Site compatibility varies. In the recipe editor, use `## ` at the start of a line to create an ingredient or instruction group.

With focus in the recipe list, **↑** and **↓** switch recipes. Press **K** or **C** to start cooking. In cook mode, **←** and **→** move between steps, **T** opens the timer, and **Esc** exits the view or dismisses an active alarm.

## Development

```sh
go test ./...
RECIPE_SCRAPERS_PYTHON="$PWD/.venv/bin/python" go test ./...
```

The second command also runs the Python parser tests against local HTML fixtures. The optional live import test requires `MYRECIPES_SMOKE_URL`. The executable entry point is in `cmd/cookindex/`. Application code, embedded browser assets, the recipe scraper, and local HTML fixtures live in `internal/app/`. Local SQLite files, recipe archives, binaries, and virtual environments are ignored by Git.

## Authentication

Authentication defaults to `none` to preserve the single-user self-hosted setup. To require accounts, configure `.env` before starting Compose. The first account is created once; subsequent accounts require an invitation made by an administrator. Authenticated users share the same recipe collection. The built-in roles are `admin` and `member`; CookIndex currently applies the same recipe permissions to both roles, while admins can invite, promote, demote, and remove users.

The reusable Go library lives in the standalone [AuthKit repository](https://github.com/malwikl/authkit). It supports `none`, `passkey` (WebAuthn), and `openidconnect` (OpenID Connect). CookIndex stores its namespaced `auth_*` tables in the existing recipes SQLite database so recipes, accounts, and invitations are backed up together. The library exposes a `Store` interface for apps with a different persistence layer, role helpers, an HTTP API, and a small customizable reference UI at `/auth`. Apps can replace that UI and continue to use the same API.

Open **Settings → Account and access** for CookIndex's integrated account page.
Members can add a passkey (in passkey mode) and sign out. Administrators can
change roles, remove other users, and create expiring invitations or view active
invitations when invitation enrollment is enabled. AuthKit enforces permissions
and protects the last administrator. In automatic OIDC enrollment mode, users
removed locally can enroll again if the identity provider still permits access.
The standalone `/auth` page remains responsible for sign-in, initial setup,
invitation redemption, and OIDC account linking.

### Passkey setup

Use a public HTTPS origin and set these values in `.env`:

```dotenv
COOKINDEX_AUTH_MODE=passkey
COOKINDEX_AUTH_BOOTSTRAP_CODE=<long-random-one-time-setup-code>
COOKINDEX_AUTH_RP_ID=cookindex.example.org
COOKINDEX_AUTH_ORIGINS=https://cookindex.example.org
COOKINDEX_AUTH_SECURE_COOKIES=true
```

Generate the setup code with `openssl rand -base64 32`, share it only with the first administrator, then remove it from `.env` after the initial account is created and restart the app. Passkeys require HTTPS (localhost is accepted for local development) and a matching relying-party hostname. Use the exact browser origin, including scheme and port, in `COOKINDEX_AUTH_ORIGINS`. Separate multiple origins with commas. A passkey can be added in a compatible browser when registering; keep a recovery path to the server's data backup because losing every registered passkey means the account cannot sign in.

### OpenID Connect setup

Create an OIDC client with your identity provider, such as Pocket ID, and set its redirect URI to `https://cookindex.example.org/auth/openidconnect/callback`. Then configure:

```dotenv
COOKINDEX_AUTH_MODE=openidconnect
COOKINDEX_AUTH_BOOTSTRAP_CODE=<long-random-one-time-setup-code>
COOKINDEX_AUTH_ORIGINS=https://cookindex.example.org
COOKINDEX_AUTH_SECURE_COOKIES=true
COOKINDEX_OPENIDCONNECT_ISSUER=https://id.example.org
COOKINDEX_OPENIDCONNECT_CLIENT_ID=<client-id>
COOKINDEX_OPENIDCONNECT_CLIENT_SECRET=<client-secret>
COOKINDEX_OPENIDCONNECT_REDIRECT_URL=https://cookindex.example.org/auth/openidconnect/callback
# Optional access policy. Leave empty to use invitations, or group access if groups are configured.
COOKINDEX_OPENIDCONNECT_ACCESS=
COOKINDEX_OPENIDCONNECT_REQUIRED_GROUPS=
```

| Access policy | Who can sign in |
| --- | --- |
| `invite` | Existing accounts and users with a valid invitation. If groups are also configured, every user must belong to at least one of them. |
| `group` | Users who belong to at least one group in `COOKINDEX_OPENIDCONNECT_REQUIRED_GROUPS`. CookIndex creates a local member account on their first sign-in. |
| `all` | Any user who can sign in to this client at the configured issuer. CookIndex creates a local member account on their first sign-in. Leave the group list empty. |

When `COOKINDEX_OPENIDCONNECT_ACCESS` is empty, CookIndex uses `invite` with an empty group list and `group` when groups are configured. Separate group names with commas and match the issuer’s spelling and case. The issuer must provide the `groups` array in its ID token. The check applies to every sign-in, including first-admin setup and invitation redemption. Enabling or changing the group list requires a fresh sign-in under that list. A user removed from a group can keep using an active session until it expires (24 hours by default).

The first administrator must provide the bootstrap code in every policy. Invitations are available in `invite` mode. Switching to `invite` retains existing local accounts. In `all` or `group` mode, a deleted member can enroll again while their issuer account meets the configured policy. Keep the OIDC client secret private.

### Link an existing passkey account

When switching a CookIndex installation from passkeys to OpenID Connect, keep the same database and set `COOKINDEX_AUTH_RP_ID` and `COOKINDEX_AUTH_ORIGINS` to the relying-party ID and browser origins used by the existing passkeys. Back up the database before switching modes.

On the sign-in page, choose **Link an existing account**, sign in at the identity provider, and verify your existing CookIndex passkey. CookIndex keeps your existing account and role. Your identity provider account must meet the configured group policy. Once connected, use **Sign in with OpenID Connect** for future visits.

New users can open an invitation link in `invite` mode. In `all` and `group` modes, **Sign in or create an account with OpenID Connect** creates their member account on their first eligible sign-in. The first administrator still needs the setup code on an empty installation.

In either mode, open the app URL and follow the first-user setup. When invitations are enabled, administrators can create them at `/auth`; send the generated invitation URL to each user. Authentication endpoints and application pages are HTTPS-only in practice because passkeys require a secure context and session cookies should be secure. In authenticated mode CookIndex disables service-worker offline caching to avoid retaining signed-in recipe pages on shared devices.

For an existing Pocket ID deployment, update the mode and environment variables to the values above and register the new callback URL with Pocket ID before upgrading. Keep the same issuer to preserve linked accounts.

### Reusing authkit in other repositories

See the [AuthKit documentation](https://github.com/malwikl/authkit) for installation, storage adapters, and application integration.

## License and attribution

CookIndex source code is available under the [MIT License](LICENSE). For Bootstrap, Epilogue, the Go and Python dependencies, and the Mela format attribution, see [Third-party notices](THIRD_PARTY_NOTICES.md).

## Install from GitHub Container Registry

The default [compose.yml](compose.yml) runs the published image and does not build from source. Download it and [.env.example](.env.example) into a directory on the server, then copy `.env.example` to `.env`:

```sh
cp .env.example .env
```

The image is served from `ghcr.io/malwikl/cookindex`. After the first image is published, a maintainer must set its GitHub Packages visibility to **Public** so users can pull it without signing in. Users do not need a source checkout.

CookIndex listens on port 8080 inside the container. Set `COOKINDEX_PORT` in `.env` to change the host port. The default `COOKINDEX_DATA_DIR=cookindex-data` uses the existing named volume at `/data`, with the database at `/data/recipes.db`. To use a host directory, create it, set `COOKINDEX_DATA_DIR=./data` or an absolute path, and match the host owner with `PUID` and `PGID`. SQLite stores recipes and photos in this volume.

Start CookIndex with:

```sh
docker compose up -d
```

Set `COOKINDEX_VERSION=1.2.0` in `.env` to pin a release. Version tags omit the `v` prefix. Pre-release tags such as `2.0.0-beta.1` are also available after publication.

## Container user and storage

Earlier CookIndex images used `10001:10001` by default. For existing data with those IDs, set `PUID=10001` and `PGID=10001` before updating. Compose still recognizes `COOKINDEX_UID` and `COOKINDEX_GID` when the corresponding new variable is unset. Update Compose and the image together. For a custom container database path, set `COOKINDEX_DB_PATH` to the existing SQLite file and prepare its parent directory before startup. For direct Docker deployments that previously passed `-addr` to the image, set `COOKINDEX_ADDR` instead. If rolling back to an image from before the LSIO migration, restore its corresponding Compose configuration.

### User management

Set `PUID` and `PGID` in `.env` to the numeric IDs that should own application data. Fresh installs default to `1000:1000`. Use `id -u` and `id -g` to find your Linux account’s IDs. LSIO maps these IDs to the `abc` account. `TZ` defaults to `UTC`.

### File permissions and storage

`UMASK` defaults to `027`, which gives standard new files mode `0640` and directories mode `0750`. Use `077` for private storage or `007` for collaborative group storage. Application files can use stricter permissions.

- `CHOWN_MODE=auto` initializes new or empty root-owned data directories when needed. Populated data is preserved.
- `CHOWN_MODE=none` skips application-specific ownership changes and checks access using `abc`.
- Perform any ownership repairs on the host while the application is stopped. Recursive container-side repair is unavailable.

`APP_DATA_DIR` defaults to `/data` and supports bind mounts and named volumes. Use a dedicated top-level mount when changing the data path. The default `APP_CONFIG_DIR` is `/config`. Both apps are configured through environment variables, so the supplied Compose files leave `/config` unmounted. LSIO manages ownership of `/app`, `/config`, and `/defaults` even with `CHOWN_MODE=none`. Use separate mount paths for externally managed files and secrets.

### Migration and rollback

1. Record the current image tag, mount sources, SQLite path, and storage owner.
2. Stop the old container and back up the storage directory.
3. Set `PUID` and `PGID` to the existing owner and use `CHOWN_MODE=auto`. Replace the image and Compose configuration together.
4. Verify startup, SQLite data, and persistence after a restart. If startup reports an access error, check the permissions on the mount, database, and SQLite sidecars.
5. For rollback, restore the previous image and its matching Compose configuration. Keep the pre-upgrade backup in case the prior image cannot open the current database.

### Security and releases

LSIO’s root `/init` and s6 supervisor handle initialization and shutdown. The application and HTTP health check run as `abc`. Compose sets `no-new-privileges` and allows 30 seconds for shutdown. Use the standard root initialization mode for this image. Docker `user:`, a read-only root filesystem, `cap_drop: ALL`, and Docker’s additional init are outside the supported Compose configuration.

Renovate proposes pinned LSIO digest, Alpine version, and dependency updates after it is enabled on the repository. The build applies available Alpine security updates. GitHub Actions verifies the application process on both architectures and scans the final images, including inherited packages. Image publication is manual and signs the validated digest with its SBOM and provenance attached. Critical and fixable High findings block publication. Approved exceptions in `.github/container-vulnerability-exceptions.json` identify the advisory, package, rationale, and expiry date.

### Import folder

Docker mounts the `cookindex-import` named volume at `/import`. To drop archives into a host folder, create it before starting Compose, set `COOKINDEX_IMPORT_DIR=./import` in `.env` (or use an absolute path), and give the configured container user write access. The container treats `/import` as external in every ownership mode. A newly created default named import volume starts with `1000:1000`; if you choose other IDs or migrate existing storage, prepare the import mount separately if needed. CookIndex logs a warning if the optional folder is inaccessible. For a native install, start CookIndex with `-import-dir /path/to/import`.

CookIndex checks the folder every 10 seconds and processes regular `.melarecipes` files after their size and modification time stay the same across two scans. Copy large archives under a temporary extension and rename them to `.melarecipes` when the copy finishes. If CookIndex finds a matching collection, it overwrites matching recipes and adds new ones. If there is no clear match, it creates a collection named after the file. The recipe view shows an import progress indicator while the folder import runs and returns to the collection when it finishes. If several archives are ready in the same scan, CookIndex processes them in filename order. It deletes each archive after the import commits. Failed imports remain in the folder and are reported in the application log.

Review both web and folder imports with `docker compose logs cookindex`. Each Mela import entry records its source, the archive name when available, and either the imported recipe count or the error. Folder access and archive deletion errors also appear in the container log. Docker's logging configuration controls retention.

### Update and rollback

Update to the newest stable image:

```sh
docker compose pull
docker compose up -d
```

To pin or roll back, set `COOKINDEX_VERSION` to a published version, then run those same commands. SQLite remains in `COOKINDEX_DATA_DIR` across image updates. Back up the data directory before updating. If rolling back from a version that migrated the database, restore the pre-upgrade backup along with the prior image.

The production Compose file is available at [compose.yml](https://raw.githubusercontent.com/malwikl/cookindex/main/compose.yml). The source-build development Compose file is [deploy/compose.dev.yml](deploy/compose.dev.yml).

### Release management

Regular commits, pushes, merges, pull requests, and Git tag creation never publish images. Only publishing a GitHub Release or manually starting **Publish Docker image** in the Actions tab publishes an image. Manual runs require an existing semantic version tag. They leave `latest` unchanged unless the maintainer explicitly opts in.

Create a stable release from the intended source commit:

```sh
git checkout main
git pull --ff-only
git tag -a v1.2.0 -m "CookIndex v1.2.0"
git push origin v1.2.0
gh release create v1.2.0 --generate-notes
```

Create a pre-release:

```sh
git tag -a v1.3.0-beta.1 -m "CookIndex v1.3.0-beta.1"
git push origin v1.3.0-beta.1
gh release create v1.3.0-beta.1 --prerelease --generate-notes
```

Prepare a draft, then publish it when ready:

```sh
git tag -a v1.3.0 -m "CookIndex v1.3.0"
git push origin v1.3.0
gh release create v1.3.0 --draft --generate-notes
gh release edit v1.3.0 --draft=false
```

Create each tag from the commit intended for that release. The workflow checks the release tag and builds that exact commit. Only the newest published stable release can update `latest`. Pre-releases never update `latest`. Existing version images cannot be overwritten unless a maintainer manually selects the rebuild override. A rebuild moves `latest` only if explicitly selected and the release remains the newest stable version.

For a manual build, open **Actions → Publish Docker image → Run workflow**, enter an existing tag such as `v1.2.0`, and choose whether to rebuild its image. After the first image is published, open its GitHub package page, choose **Package settings**, and set visibility to **Public**.

The workflow runs on standard GitHub-hosted Linux runners, tests the app and recipe scraper, cross-compiles AMD64 and ARM64 Linux binaries, builds and smoke-tests the image, then publishes a multi-platform manifest. Failed tests stop publication. Old image versions are retained. GitHub currently provides free standard runner usage for public repositories and lists public Container Registry packages as free. For private repositories, included minutes and artifact storage vary by plan. GitHub Free currently lists 2,000 Actions minutes and 500 MB of artifact storage. Review current [Actions billing](https://docs.github.com/en/billing/concepts/product-billing/github-actions) and [Packages billing](https://docs.github.com/en/billing/concepts/product-billing/github-packages) before making the repository private. No additional services are used.

### Release vulnerability checks

The image publishing workflow scans the exact amd64 and arm64 images before pushing the release tags. The automatic Grype gate blocks High and Critical vulnerabilities with a known fix. GitHub Actions retains the full report and a separate list of findings without a known fix.

Review unpatched findings before releasing. To block a release on a known unpatched vulnerability, add its CVE or GHSA ID to the repository Actions variable `BLOCKED_UNPATCHED_CVES`. Use spaces or commas to separate multiple IDs.
