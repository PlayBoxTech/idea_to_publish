# Third-party notices

Idea to Press includes work by others, used under their licences.

## Font Awesome Free

The toolbar icons are from Font Awesome Free (`@fortawesome/free-solid-svg-icons`)
by Fonticons, Inc., https://fontawesome.com.
The icons are licensed under CC BY 4.0: https://creativecommons.org/licenses/by/4.0/
(full terms: https://fontawesome.com/license/free).

## English (US) dictionary

Spell checking uses the en_US Hunspell dictionary made from SCOWL
(http://wordlist.aspell.net), by Kevin Atkinson and others, as packaged in
`dictionary-en` by Titus Wormer. Its licence (MIT and BSD-style terms) is in
`frontend/src/assets/dictionaries/en_US/LICENSE`.

## Hunspell

Spell checking uses Hunspell (https://github.com/hunspell/hunspell), by László
Németh and others, compiled to WebAssembly in `hunspell-wasm` by Rotem Dan
(https://github.com/rotemdan/hunspell-wasm). It is used, unchanged, under the
GNU LGPL; its licences are in `frontend/node_modules/hunspell-wasm`.

## Other libraries

The editor is built on CodeMirror (MIT), the interface on Svelte (MIT) and
Wails (MIT), comparing scene versions uses jsdiff (`diff`, BSD-3-Clause), and
book files use modernc.org/sqlite (BSD-3-Clause), and ePub export turns scene
text into XHTML with goldmark (MIT). Their
licences come with their packages (`frontend/node_modules`, Go module cache).
