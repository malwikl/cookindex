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

The second command also runs the Python parser tests against local HTML fixtures. The optional live import test requires `MYRECIPES_SMOKE_URL`. The project keeps The executable entry point is in `cmd/cookindex/`. Application code, embedded browser assets, the recipe scraper, and local HTML fixtures live in `internal/app/`. Local SQLite files, recipe archives, binaries, and virtual environments are ignored by Git.

## License and attribution

CookIndex source code is available under the [MIT License](LICENSE). For Bootstrap, Epilogue, the Go and Python dependencies, and the Mela format attribution, see [Third-party notices](THIRD_PARTY_NOTICES.md).
