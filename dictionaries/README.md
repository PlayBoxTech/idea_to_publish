# Spelling dictionaries

`dictionaries.json` is the list of languages the app offers in **Tools → Dictionaries**. The app reads it from

    https://ideatopress.app/dictionaries.json

That address must never change: every released copy of the app asks for it. This is the master copy; the website holds a copy of it. The dictionaries themselves are not here. They are downloaded from [wooorm/dictionaries](https://github.com/wooorm/dictionaries), always the same version of it.

## Adding a language

1. Test it with the app's spell checker first: ordinary words with accents, apostrophes and long compounds must be accepted, and misspelled ones caught. Try it on a whole book. Swiss German (`de-CH`) was tried and left out: that dictionary wants *Straße*, where the Swiss write *Strasse*.
2. Add a line to `languages` in `make.go`. When a language has more than one country, name the country in each ("Spanish (Spain)", "Spanish (Mexico)"), also in `NAMES` in `frontend/src/lib/languages.js`.
3. In the project folder, run `go run dictionaries/make.go`, then `go test ./internal/dictionary`.
4. Try it: `ITP_DICTIONARY_LIST=$PWD/dictionaries/dictionaries.json wails dev`
5. Put `dictionaries.json` on the website.

No new version of the app is needed, unless the language needs a better spell checker. Then raise `Engine` in `internal/dictionary/dictionary.go` and give the language that number, so older copies of the app leave it out.
