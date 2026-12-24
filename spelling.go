package main

import (
	"ideatopress/internal/spelling"
	"ideatopress/internal/store"
)

// The book's own word list (Add to Book in Check Spelling), one word per
// line in this meta key. Once the Story Bible exists, a book in a series
// will keep these in its vault instead ("Add to Series").
const metaSpellingWords = "spelling.words"

// SpellingWords are the words the spell checker accepts besides its
// dictionary.
type SpellingWords struct {
	Personal []string `json:"personal"` // words.txt beside settings.json, every book
	Book     []string `json:"book"`     // the open book's own (empty with no book)
}

// SpellingWords returns the personal word list and the open book's.
func (a *App) SpellingWords() (SpellingWords, error) {
	var sw SpellingWords
	var err error
	if sw.Personal, err = spelling.Load(a.wordsFile); err != nil {
		return sw, err
	}
	err = a.with(func(b *store.Book) error {
		v, err := b.MetaValue(metaSpellingWords)
		sw.Book = spelling.Parse(v)
		return err
	})
	if err == errNoBook {
		err = nil
	}
	return sw, err
}

// AddSpellingWord adds word to the personal list (toBook false) or to the
// open book's own list.
func (a *App) AddSpellingWord(word string, toBook bool) error {
	if !toBook {
		return spelling.AddToFile(a.wordsFile, word)
	}
	return a.with(func(b *store.Book) error {
		v, err := b.MetaValue(metaSpellingWords)
		if err != nil {
			return err
		}
		words, changed, err := spelling.Add(spelling.Parse(v), word)
		if err != nil || !changed {
			return err
		}
		return b.SetMetaValue(metaSpellingWords, spelling.Format(words))
	})
}

// SceneText returns a scene's or page's Markdown for the spell checker to
// look through. Unlike GetScene it doesn't count as opening the scene, so
// it plays no part in when versions are saved.
func (a *App) SceneText(id int64) (string, error) {
	var body string
	err := a.with(func(b *store.Book) error {
		n, err := b.GetScene(id)
		if err == nil {
			body = n.Body
		}
		return err
	})
	return body, err
}
