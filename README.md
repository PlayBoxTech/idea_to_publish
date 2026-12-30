<p align="center"><img src="build/appicon.png" alt="Idea to Press icon" width="160"></p>

# Idea to Press

**Write your book, then publish it — in one app.**

Idea to Press is a cross-platform app for writing and publishing books, in the spirit of Scrivener and Vellum. You write in parts, chapters and scenes, format the text the way you would in Word, and export a finished ePub ready for the stores.

> **Status: 0.1.5 alpha.** An early version for authors outside the project. It works and is used on real books, but expect rough edges. Keep backups (the app makes them for you).

Runs on **Windows**, **Linux** and **macOS**. The macOS version is newer and less tested.

**Made for one person at a time.** Idea to Press is a tool for a single author or editor, not for several people working on a book together. Don't open the same book on two computers at once: there is no shared editing, and changes made in two copies can't be merged. You can send the book to an editor and carry on when it comes back.

## Download

**[Download Idea to Press 0.1.5 alpha for Windows](https://github.com/PlayBoxTech/idea_to_publish/releases/tag/v0.1.5)** (64-bit Windows 10 or 11, Intel or AMD). On that page, under Assets, choose `ideatopress-0.1.5-windows-amd64-installer.exe` and run it.

The installer isn't signed yet, so Windows SmartScreen may warn about an unknown publisher. Choose **More info**, then **Run anyway**.

**[Download Idea to Press 0.1.5 alpha for Linux](https://github.com/PlayBoxTech/idea_to_publish/releases/tag/v0.1.5)** (64-bit Intel or AMD; Ubuntu 22.04, Debian 12, Fedora 36 or newer, or any Linux from 2022 on). Under Assets, choose `idea-to-press-0.1.5-linux-amd64.tar.gz`, unpack it, open a terminal in the unpacked folder and run:

```sh
./install.sh
```

It installs Idea to Press for your user (no password needed), adds it to your app launcher under Office, and makes `.itp` books open in it with a double-click. Idea to Press needs WebKitGTK 4.1: if it isn't installed, `install.sh` says so and gives the command for your Linux to add it. `./install.sh uninstall` removes the app again; your books, settings and backups stay.

**[Download Idea to Press 0.1.5 alpha for macOS](https://github.com/PlayBoxTech/idea_to_publish/releases/tag/v0.1.5)** (Intel Macs, macOS 13 Ventura or newer). Under Assets, choose `idea-to-press-0.1.5-macos-intel.zip`, unpack it and drag **Idea to Press** to your Applications folder. `.itp` books then open in it with a double-click.

The app isn't signed yet, so macOS refuses to open it the first time. Try to open it once, then go to **System Settings → Privacy & Security** and choose **Open Anyway**. It is made for Intel Macs and hasn't been tried on Apple Silicon (M1 and later); there you can also [build it from source](#building-from-source).

All versions are on the [Releases page](https://github.com/PlayBoxTech/idea_to_publish/releases).

## Features

### Writing
- **Parts, chapters and scenes** in a sidebar tree. Drag them around, rename them, open and close parts and chapters, and see word counts that add up to the whole book.
- **A Word-like editor.** Scenes are stored as Markdown, but you never have to see it. Bold, italic, centred and right-aligned text, quotes, lists and footnotes all come from a toolbar and the usual shortcuts (Ctrl+B, Ctrl+I, Ctrl+E…). If you like Markdown, you can show the marks always or only where the cursor is.
- **Split scene here** turns the rest of a scene into a new one (Ctrl+Enter), and Undo joins them back.
- **Make It a Part / Make It a Chapter** reshapes the book's outline, like promoting a heading in Word.
- **Character fonts:** give a character's speech its own font (a dragon, an alien…). The fonts are kept inside the book and go into the ePub.
- **Notes** on any scene, chapter, part or the whole book. Notes never end up in the book text or the export.
- **Front Matter and Back Matter:** a title page, copyright page, dedication, acknowledgements, About the Author… written in the same editor.
- **Pictures** show in the editor right where they sit in the text.
- **Check Spelling** (F7) goes through the whole book, with suggestions, Change All, and word lists of your own for every book or just this one. US English is included; UK, Canadian and Australian English, Dutch, French, German, Italian, Portuguese and Spanish can be downloaded. Each book keeps its own language.

### Never lose text
- Every change is saved as you type. There is no Save button to forget.
- **Scene versions:** when you leave a scene after changing it, its earlier text is kept. You can look at an old version, compare it with the scene now, or restore it.
- **Automatic backups** to a folder of your choice, on a schedule and when the book is closed. Restoring opens a backup as a copy and never overwrites your book.

### Import
- **Word (.docx)** and **OpenDocument (.odt, LibreOffice)**: chapters and scenes are found from headings and scene breaks, keeping bold, italic, alignment, footnotes and pictures.
- **Markdown (.md)**: a single file, or a whole folder with a file for each chapter or scene.
- **Obsidian folders:** links, pictures, comments and callouts are understood, and folders can become the parts of the book. If you have one file that links to the others in order (a `main.md`, say), the book can follow it.

You see a preview of what will be imported, and what can't be kept, before the book is made. Importing always makes a new book and never changes your original files.

### Publish
- **ePub 3.3 export** with a cover, ISBN, contents page, footnotes (pop-up or endnotes), front and back matter, pictures and embedded character fonts. Draft2Digital's upload check (epubcheck) passes it.

### And
- Light and dark themes that follow your system, or stay fixed.
- App Options for every book, and Book Options to change a setting for one book only.
- A short setup wizard on first run.
- Your system's own Open and Save windows, on Linux too, so your usual places and drives are there.
- Each book is a single `.itp` file you can copy, back up or email like any document.

## Privacy and working offline

Idea to Press works offline. It has no accounts, analytics, telemetry or update checks, and no AI features. The app goes online for one thing only: the list of spelling dictionaries, and the ones you choose to download, when you open **Tools → Dictionaries** or click Download when a book needs one.

- **Your books stay on your computer.** Each book is one `.itp` file, holding its text, notes, scene versions, pictures, character fonts and its own word list. Backups go to a folder you choose, and your settings and personal word list are kept in your user account's settings folder.
- **Syncing is up to you.** You can keep books in Dropbox, iCloud or on a NAS, but close the book and let it finish syncing before you open it on another computer.
- **Spell checking works offline.** US English is included. If you open **Tools → Dictionaries**, the app gets the list of other languages from ideatopress.app, and downloads the ones you choose from GitHub. If a book's language isn't on your computer, the app asks before downloading it. Your writing is never sent anywhere, and once downloaded a dictionary works without a connection.
- **On Windows**, the app uses Microsoft's WebView2, which is part of Windows 10 and 11. The installer downloads it from Microsoft if it is missing, and Microsoft keeps it updated.
- **AI in development:** AI coding tools (mainly Claude Code) help write and test the code. They are not part of the app, and your writing is never sent to them.

The source code is public, so anyone can check this.

## Planned

Spell checking as you type, then a Story Bible (an Obsidian-compatible folder of characters and places shared across a series), temporary names with book-wide search and replace, more imports (Scrivener 3, novelWriter), LaTeX and PDF export, and later a plotting board.

## Building from source

You need:
- [Go](https://go.dev/) 1.26 or newer
- [Node.js](https://nodejs.org/) 20 or newer, with npm
- The Wails v2 CLI: `go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.3`
- **Windows:** the WebView2 runtime (already part of Windows 10 and 11)
- **Linux:** GTK 3 and WebKitGTK 4.1 development packages (for example `libgtk-3-dev libwebkit2gtk-4.1-dev` on Debian/Ubuntu)
- **macOS:** the Xcode Command Line Tools (`xcode-select --install`)

`wails doctor` checks that everything is in place.

```sh
cd frontend && npm install && cd ..
go test ./...

# Windows and macOS
wails build

# Linux
wails build -tags webkit2_41
```

The program is put in `build/bin/`. Plain `go build` does not work: the frontend has to be built first, and Wails' build tags are needed.

### Installing

- **Windows:** `wails build -nsis` also makes an installer (needs [NSIS](https://nsis.sourceforge.io/)). It adds Start menu shortcuts and lets `.itp` books open with a double-click.
- **Linux:** after building, `build/linux/install.sh` installs the program, its menu entry and icon for your user, and registers `.itp` books. `build/linux/install.sh uninstall` removes them; your books, settings and backups stay. `build/linux/release.sh` makes the Linux download (a `.tar.gz` in `build/bin`). It needs Docker or Podman, and builds in Ubuntu 22.04 so the program runs on any 64-bit Intel or AMD processor.
- **macOS:** the app isn't signed, so the first time macOS will refuse to open it. Open it from System Settings → Privacy & Security → Open Anyway.

### Developing

`wails dev` (add `-tags webkit2_41` on Linux) runs the app with live reload, and also serves it at http://localhost:34115 for a browser.

The code is Go on the back end (`internal/store` for the book file, `internal/importer`, `internal/epub`, `internal/backup`…) and Svelte 5 with CodeMirror 6 for the interface (`frontend/src`). The book file is a SQLite database read with the pure-Go `modernc.org/sqlite` driver, so no C compiler is needed for it.

## Licence

Idea to Press is free software, licensed under the [GNU General Public License v3.0](LICENSE): you may use, study, share and change it, and anyone who passes on a changed version must share its source under the same licence. The books you write with it are yours and are not covered by this licence.

Copyright © 2026 Chris Moody.

## Credits

Built with [Wails](https://wails.io/), [Svelte](https://svelte.dev/), [CodeMirror](https://codemirror.net/), [goldmark](https://github.com/yuin/goldmark) and [modernc.org/sqlite](https://gitlab.com/cznic/sqlite). Icons by [Font Awesome](https://fontawesome.com/) (CC BY 4.0). See [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).
