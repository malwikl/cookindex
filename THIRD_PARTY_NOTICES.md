# Third-party notices

CookIndex source code is available under the [MIT License](LICENSE).
The components below retain their upstream licenses and copyright notices.

## Assets included in the repository

| Component | License and attribution |
| --- | --- |
| Bootstrap 5.3.9 CSS | MIT, © 2011–2026 The Bootstrap Authors. [License](web/pwa/BOOTSTRAP-LICENSE.txt) · [Source](https://github.com/twbs/bootstrap/tree/v5.3.9) |
| Epilogue font | SIL Open Font License 1.1, © 2020 The Epilogue Project Authors. [License](web/epilogue-OFL.txt) · [Source](https://github.com/Etcetera-Type-Co/Epilogue) |

## Go binary

- [go-webauthn/webauthn](https://github.com/go-webauthn/webauthn) v0.18.2 provides WebAuthn ceremonies under MIT; [go-oidc](https://github.com/coreos/go-oidc) v3.21.0 provides OIDC verification under Apache-2.0; and [golang.org/x/oauth2](https://pkg.go.dev/golang.org/x/oauth2) v0.36.0 provides OAuth 2.0 client support under BSD-3-Clause. AuthKit's direct and transitive Go dependency license files are included under [licenses/go](licenses/go/).
- [modernc.org/sqlite](https://gitlab.com/cznic/sqlite) v1.63.0 provides the SQLite driver under BSD-3-Clause. Its upstream notices cover public-domain SQLite and the MIT-licensed sqlite-vec extension. [License texts and notices](licenses/go/modernc.org/sqlite/)
- [gen2brain/h265](https://github.com/gen2brain/h265/tree/v0.3.0) v0.3.0 decodes HEIC photos. The code is MIT-licensed, © 2025 roticv and © 2026 Karpeles Lab Inc. HEVC patent rights are separate from the code's copyright license. [License](licenses/go/github.com/gen2brain/h265/LICENSE)
- The standard library and linked Go modules have their license and notice files under [licenses/go](licenses/go/). See [go.mod](go.mod) for module versions. Include this directory and the asset notices above when redistributing a standalone executable.

## Python and container components

- [recipe-scrapers](https://pypi.org/project/recipe-scrapers/15.14.0/) v15.14.0 extracts structured recipe data, © 2015 The recipe-scrapers contributors. [MIT license](licenses/python/recipe-scrapers/LICENSE)
- [requirements.txt](requirements.txt) records the Python dependency versions. [licenses/python](licenses/python/) contains package notices. Python and Alpine components in the runtime image retain their own license terms and notices. The image preserves Python package metadata. The PyPI lxml wheels bundle XML libraries under their respective licenses, documented in the included lxml `LICENSES.txt`. [Python license](https://docs.python.org/3/license.html)

## Recipe content

Mela is the source of the [import and export archive format](https://mela.recipes/fileformat/). CookIndex is an independent project. The application license covers its code. Imported recipes, photos, and archives remain subject to their respective rights holders' terms.

The runtime uses [LinuxServer.io Alpine](https://github.com/linuxserver/docker-baseimage-alpine) and its inherited [s6-overlay](https://github.com/just-containers/s6-overlay). These components retain their upstream license terms and notices.
