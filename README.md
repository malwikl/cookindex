# CookIndex

CookIndex is a self-hosted recipe collection and cooking app. Import a Mela archive or paste a public recipe URL, then organize, edit, and cook your recipes from any browser. The Go server embeds the web interface and stores recipes and photos in SQLite. An optional Python helper handles recipe websites.

## What you can do

- Import a `.melarecipes` archive, add recipes from public websites, and export individual recipes or the full collection in Mela format.
- Search the collection, group by category, edit ingredients and instructions, and replace recipe photos.
- Scale portions, switch between metric and US customary units, and open a dedicated cooking view with a timer.
- Install the web app on supported browsers. It keeps read-only copies of the 20 most recently opened recipes for offline use.
- Use the interface in English or German, with light and dark appearance options.

## Run with Docker Compose

Install Docker with Compose v2, then run from this directory:

```sh
docker compose up --build -d
```

Open <http://127.0.0.1:8080>. If port 8080 is already in use, start with `MYRECIPES_PORT=8081 docker compose up --build -d` and open <http://127.0.0.1:8081>.

The image includes the Python dependencies for URL import. Compose stores SQLite data in the named `recipes` volume at `/data/recipes.db`. `docker compose down` preserves the volume. `docker compose down -v` deletes it. Back up the volume or export the collection before removing it.

For Docker without Compose:

```sh
docker build -t cookindex .
docker run --rm -p 127.0.0.1:8080:8080 -v cookindex-data:/data cookindex
```

The service binds to localhost on the host by default. It has no built-in login. For remote use, put it behind an authenticated HTTPS reverse proxy. Configure the proxy to accept request bodies up to 513 MiB if you want to import large Mela archives. Offline installation works over HTTPS or on localhost.

## Run locally without Docker

You need Go 1.26 or later. Python is required only for importing recipes from websites.

```sh
go run ./cmd/cookindex
```

Open <http://127.0.0.1:8080>. The server creates `recipes.db` in the working directory if needed. Use `-db /path/to/recipes.db` to choose another database and `-addr 127.0.0.1:8081` to change the listening address.

To enable URL imports, create a Python 3.13 environment and install the same package versions used by the container:

```sh
python3.13 -m venv .venv
.venv/bin/python -m pip install -r requirements.txt -c requirements.lock
RECIPE_SCRAPERS_PYTHON="$PWD/.venv/bin/python" go run ./cmd/cookindex
```

When `RECIPE_SCRAPERS_PYTHON` is unset, the app looks for `python3` on its PATH.

## Import, edit, and cook

Open **Settings → Import archive** to select a Mela export. A successful refresh replaces the Mela portion of the collection and preserves recipes you added or edited. To run the same import from the command line:

```sh
go run ./cmd/cookindex -db recipes.db -import /path/to/collection.melarecipes
```

Use **Import from link** to review a recipe from a public HTTP(S) page before saving. The server downloads the page, then passes the HTML to `recipe-scrapers`. Site compatibility varies. In the recipe editor, use `## ` at the start of a line to create an ingredient or instruction group.

With focus in the recipe list, **↑** and **↓** switch recipes. Press **K** or **C** to start cooking. In cook mode, **←** and **→** move between steps, **T** opens the timer, and **Esc** exits the view or dismisses an active alarm.

## Development

```sh
go test ./...
RECIPE_SCRAPERS_PYTHON="$PWD/.venv/bin/python" go test ./...
```

The second command also runs the Python parser tests against local HTML fixtures. The optional live import test requires `MYRECIPES_SMOKE_URL`. The executable entry point is in `cmd/cookindex/`. Application code, embedded browser assets, the recipe scraper, and local HTML fixtures live in `internal/app/`. Local SQLite files, recipe archives, binaries, and virtual environments are ignored by Git.

## License and attribution

CookIndex source code is available under the [MIT License](LICENSE). For Bootstrap, Epilogue, the Go and Python dependencies, and the Mela format attribution, see [Third-party notices](THIRD_PARTY_NOTICES.md).

## Install from GitHub Container Registry

The production Compose file uses the published image and does not build from source. Download [compose.production.yaml](compose.production.yaml) and [.env.example](.env.example) into a directory on the server. Rename `.env.example` to `.env`, then run:

```sh
docker compose -f compose.production.yaml up -d
```

The image is served from `ghcr.io/malwikl/cookindex`. After the first image is published, a maintainer must set its GitHub Packages visibility to **Public** so users can pull it without signing in. Users do not need a source checkout.

CookIndex listens on port 8080 inside the container. Set `COOKINDEX_PORT` in `.env` to change the host port. SQLite and uploaded photos persist in the `cookindex-data` Docker volume. The Compose health check requests the home page. The container runs as an unprivileged user.

Set `COOKINDEX_VERSION=1.2.0` in `.env` to pin a release. Version tags omit the `v` prefix. Pre-release tags such as `2.0.0-beta.1` are also available after publication.

### Update and rollback

Update to the newest stable image:

```sh
docker compose -f compose.production.yaml pull
docker compose -f compose.production.yaml up -d
```

To pin or roll back, set `COOKINDEX_VERSION` to a published version, then run those same commands. SQLite remains in the named `cookindex-data` volume across image updates. Current releases do not migrate stored data. Back up the volume before updating. Future data migrations will be documented in release notes.

The production Compose file is available at [compose.production.yaml](https://raw.githubusercontent.com/malwikl/cookindex/main/compose.production.yaml).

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
