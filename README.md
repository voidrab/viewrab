# Viewrab

A fast, small and simple PDF viewer with built-in PDF/A validation and
conversion written in Go. It renders with
[gopdfrab](https://github.com/voidrab/gopdfrab)'s rasterizer and talks to
Wayland, X11 or Win32 directly. You can also run it on the web as it 
compiles to WebAssembly.

Check out out the live demo at [voidrab.github.io/viewrab](https://voidrab.github.io/viewrab/)

![Viewrab showing a PDF](docs/showcase.png)

## TODO

- Support for macOS

## Features

- One document per window: zoom, page field, text selection and copy,
  find, and links
- Password-protected files, printing, and full screen
- Opens a file at the page and zoom it was left at
- Reloads a document when its file changes on disk, at the same place
- Floating controls that fade away while reading, come back faintly when the
  pointer moves and wholly when it nears them
- The desktop's own title bar, where it offers one
- PDF/A on request, from the menu: verify against PDF/A-1b, PDF/A-2b or plain
  PDF structure, jump to the pages an issue is on, and convert to a conformant
  copy
- Digital signatures: a Signatures panel lists each signature with its status,
  signer and time; signature fields are outlined on the page in the colour of
  their status, and clicking one, or its row, opens its details: the checks
  behind its status and its certificate chain. Signers are trusted by the
  system's certificates and by the qualified signing authorities of the EU
  trusted lists, which Viewrab carries with it (`make trust-list` refreshes
  them). Revocation is checked only against the data the document carries, so
  nothing goes online
- Drop a PDF on a window to show it there in place of its document
- Memory efficient
- Console-style minimalistic UI

## Requirements

- Go 1.24+

On Linux it runs via Wayland or X11. Wayland is used by default. 
Change this by setting the `VIEWRAB_BACKEND` environment variable to either `x11` or `wayland`.

On Windows 10 1803 or later it runs as a Win32 program.

## Usage

```sh
make build                      # bin/viewrab, a static binary (ARCH=arm64 to cross-build)
make build-windows              # bin/viewrab.exe, for Windows, with icon and version info
make build-web                  # bin/web, the WebAssembly build and its page (make serve-web)
make test-windows               # the Win32 backend's tests, under Wine
sudo make install               # with desktop entry, metainfo, icon and licences
make default                    # make Viewrab your default PDF application
make test                       # Go tests
make dist                       # release archives for Linux and Windows in dist/
viewrab a.pdf b.pdf             # each file opens in its own window
viewrab --version
```

| Shortcut                  | Action                          |
| ------------------------- | ------------------------------- |
| Ctrl+O                    | Open, in place of the document  |
| Ctrl+N / Ctrl+W           | New window / close the window   |
| Ctrl+Q                    | Close every window              |
| Ctrl+P                    | Print                           |
| F11                       | Full screen                     |
| ← / →                     | Previous / next page            |
| Space / Shift+Space       | Scroll down / up by a screen    |
| Ctrl+F, Enter/Shift+Enter | Find, next / previous match     |
| F3 / Shift+F3             | Find next / previous match      |
| Ctrl+A / Ctrl+C           | Select all / copy               |
| Ctrl+= / Ctrl+− / Ctrl+0  | Zoom in / out / fit width       |
| Ctrl+wheel                | Zoom around the pointer         |
| Esc                       | Close actions; clear selection; leave full screen |

The page and zoom of the last 200 files are kept in `viewrab/places.json` in
your configuration directory. The desktop and the browser cannot print a
password-protected file; on Windows, Viewrab prints it itself.

Dragging on text selects it; elsewhere it pans, as does the middle button.

## In the browser

`make build-web` builds Viewrab to WebAssembly in `bin/web`.
Any HTTP server can serve the directory, and
`make serve-web` serves the app on http://127.0.0.1:8080.

The browser build primarily differs from the native program in that 
files come from the browser: the open button's file chooser, files dropped 
on the page, or `?file=<url>` in the address. Files are held in memory, as
bytes the program keeps itself rather than in a file system, and never leave
the page.

To keep the download small, the build leaves out gopdfrab's substitute fonts
for documents that do not embed theirs. They are served from `bin/web/fonts`
and fetched only when a document needs one. On a touch screen, drag to
scroll, pinch to zoom, and long-press for the context menu; a long press
dragged on selects text.

A browser offers no trust store to the page, so the browser build trusts only
the signers of the EU trusted lists, which it carries: a signature by any
other authority shows as one whose signer is not trusted.

## Layout

```
cmd/nativeview          entry point: file dialogs (portal), theme, single instance
cmd/web                 entry point of the WebAssembly build
internal/ui             app, widgets, page view, text layer
internal/ui/platform    the window seam, with the wayland, x11, win32 and web backends
internal/pdfa           gopdfrab adapter producing PDF/A reports
internal/testpdf        builds small valid PDFs for tests
build/                  app icon, Linux desktop entry and metainfo, Windows resources,
                        and the notices of what gopdfrab bundles (make check-licenses)
packaging/              Windows installer, AUR, Scoop, winget and Flatpak templates
web/                    the page of the WebAssembly build and the worker it runs in
.github/workflows       CI, and the release built from a version tag
```

## Releasing

Push a version tag, such as `git tag -a v0.1.0 -m "Viewrab 0.1.0" && git push
origin v0.1.0`. The Release workflow tests, then builds:

- `viewrab-<version>-linux-<arch>.tar.gz` for amd64 and arm64: the static
  binary with its desktop entry, metainfo, icon and licences. Unpacked,
  `sudo make install` (or `PREFIX=~/.local make install`) installs it,
  without Go.
- `viewrab-<version>-windows-<arch>.zip`: the portable program.
- `viewrab-<version>-windows-<arch>-setup.exe`: an Inno Setup installer that
  installs for the current user without administrator rights, adds a Start
  menu entry and offers Viewrab under "Open with" for PDFs. Windows lets
  only the user pick the default PDF program; the installer's last page
  opens that setting.
- `viewrab-<version>-vendored.tar.gz`: the source with every module it needs,
  which builds offline (`make build VERSION=v<version>`).
- `SHA256SUMS`.

It creates a draft release with these files, to check and publish by hand.
Its `packaging` artifact holds the AUR (`viewrab`, `viewrab-bin`), Scoop,
winget and Flatpak manifests filled in for the release;
`packaging/render.sh` makes them from any `SHA256SUMS`. They go to:

- **AUR:** run `makepkg --printsrcinfo > .SRCINFO` next to each PKGBUILD and
  push both to `ssh://aur@aur.archlinux.org/<name>.git`.
- **Scoop:** a bucket repository; `checkver` and `autoupdate` keep it current.
- **winget:** a pull request to `microsoft/winget-pkgs` under
  `manifests/v/Voidrab/Viewrab/<version>/`, for instance with `wingetcreate`.
- **Flathub:** a new-app pull request to `flathub/flathub`. Test the sandbox
  first: files dropped from the host are not yet handed over through the
  document portal.

Windows files are signed when the repository has SignPath set up: the
variables `SIGNPATH_ORGANIZATION_ID`, `SIGNPATH_PROJECT_SLUG` and
`SIGNPATH_POLICY_SLUG`, the secret `SIGNPATH_API_TOKEN`, and in the SignPath
project the artifact configurations `zips` (viewrab.exe inside each zip) and
`installers` (each setup.exe). Unsigned, Windows SmartScreen warns before the
first start.

## Licensing

Viewrab is licensed under GNU AGPL 3.0.

It compiles in the fonts gopdfrab bundles;
[build/licenses](build/licenses) gives their sources and licences.
