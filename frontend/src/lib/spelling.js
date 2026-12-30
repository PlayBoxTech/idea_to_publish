// Spell checking: finding the words in a scene's Markdown and checking
// them against the dictionary (Hunspell itself, compiled to WebAssembly,
// with the bundled en_US files or a language downloaded in Tools →
// Dictionaries) and the author's word lists. Check Spelling (SpellCheck.svelte)
// uses it to go through the book.

import { SpellingWords, AddSpellingWord, InstalledDictionaries } from '../../wailsjs/go/main/App'

// ----- finding words -----

// Whole lines that are not text: % notes, the ::: fences of aligned
// paragraphs, and scene breaks (* * *, ***, ---, ___, #).
const SKIP_LINE = /^[ \t]*(%|:::)|^[ \t]*([*\-_][ \t]*){3,}$|^[ \t]*#[ \t]*$/

// Pieces inside a line that are not text. Each match is skipped whole,
// except where a group says only part is (links and character fonts keep
// their text; only the address or the class is skipped).
const SKIP = [
  /!\[[^\]\n]*\]\([^)\n]*\)/g, // a picture: ![](images/x.png)
  /\[\^[^\]\n]+\]:?/g, // a footnote marker [^1], or the label of its note [^1]:
  /\]\([^)\n]*\)/g, // a link's address: [text](address)
  /\]\{[^}\n]*\}/g, // a character font's class: [text]{.dragon}
  /`[^`\n]*`/g, // code
  /<[^>\n]+>/g, // anything like an HTML tag
  /\b(?:https?:\/\/|www\.)\S+/g, // web addresses
  /[\w.+-]+@[\w-]+\.[\w.-]+/g, // e-mail addresses
]

// A word: letters (with accents), and apostrophes inside it (don't,
// Hansel’s). Hyphens split words, so each half of "well-known" is checked.
const WORD = /[\p{L}\p{M}]+(?:['’][\p{L}\p{M}]+)*['’]?/gu

// findWords lists the words of Markdown text that should be checked:
// [{ from, to, word }], in order, positions in the text.
export function findWords(text) {
  const skip = [] // [from, to) ranges not to check
  let lineStart = 0
  for (const line of text.split('\n')) {
    if (SKIP_LINE.test(line)) skip.push([lineStart, lineStart + line.length])
    lineStart += line.length + 1
  }
  for (const re of SKIP) {
    re.lastIndex = 0
    for (let m; (m = re.exec(text));) skip.push([m.index, m.index + m[0].length])
  }
  skip.sort((a, b) => a[0] - b[0])

  const words = []
  let k = 0
  WORD.lastIndex = 0
  for (let m; (m = WORD.exec(text));) {
    let from = m.index
    let word = m[0]
    // A trailing apostrophe is a quote mark or a plural possessive
    // (the dogs'): leave it out of the word.
    if (/['’]$/.test(word)) word = word.slice(0, -1)
    if (!word) continue
    const to = from + word.length
    while (k < skip.length && skip[k][1] <= from) k++
    let skipped = false
    for (let i = k; i < skip.length && skip[i][0] < to; i++) {
      if (skip[i][1] > from) { skipped = true; break }
    }
    if (skipped) continue
    // Next to a digit (3rd, B12) or an underscore: not a word.
    if (/[\d_]/.test(text[from - 1] || '') || /[\d_]/.test(text[to] || '')) continue
    // ALL CAPITALS (NASA, BBC) are left alone, as Word does by default.
    if (word.length > 1 && word === word.toUpperCase() && word !== word.toLowerCase()) continue
    words.push({ from, to, word })
  }
  return words
}

// context gives the text around a word, for showing it in its sentence:
// { before, word, after }, with Markdown marks taken out and long text
// cut to about `room` characters each side.
export function context(text, from, to, room = 70) {
  const lineStart = text.lastIndexOf('\n', from - 1) + 1
  let lineEnd = text.indexOf('\n', to)
  if (lineEnd < 0) lineEnd = text.length
  const plain = (s) => s
    .replace(/!\[[^\]]*\]\([^)]*\)/g, '')
    .replace(/\[\^[^\]]+\]:?/g, '')
    .replace(/\]\([^)]*\)|\]\{[^}]*\}/g, '')
    .replace(/[*_~[\]]/g, '')
    .replace(/^\s*(>\s*|[-+]\s+|\d+\.\s+)/, '')
  let before = plain(text.slice(lineStart, from))
  let after = plain(text.slice(to, lineEnd))
  if (before.length > room) before = '…' + before.slice(before.length - room).replace(/^\S*\s/, '')
  if (after.length > room) after = after.slice(0, room).replace(/\s\S*$/, '') + '…'
  return { before, word: text.slice(from, to), after }
}

// ----- the checker -----

let dict = null // the Hunspell instance, made when first needed
let dictLang = '' // the language it is for
const personal = new Set()
const bookWords = new Set()
let ignoreAll = new Set() // Ignore All: until the book is closed
let ignoreFor = '' // the book Ignore All is for

const norm = (w) => w.replace(/’/g, "'")

// files gets a language's Hunspell files: en_US is part of the app, the
// others are served by the Go side (serveDictionary).
async function files(lang) {
  if (lang === 'en_US') {
    const [aff, dic] = await Promise.all([
      import('../assets/dictionaries/en_US/en_US.aff?raw'),
      import('../assets/dictionaries/en_US/en_US.dic?raw'),
    ])
    return [aff.default, dic.default]
  }
  return Promise.all(['index.aff', 'index.dic'].map(async (f) => {
    const r = await fetch(`/dictionaries/${lang}/${f}`)
    if (!r.ok) throw new Error('its files could not be read')
    return r.text()
  }))
}

// load gets the dictionary for lang (the first time) and the word lists
// for the book at path. It returns false if that language isn't installed:
// another one is never used instead. The dictionary is only fetched when
// first needed, so it adds nothing to starting the app.
export async function load(path, lang) {
  const info = (await InstalledDictionaries()).find((d) => d.code === lang)
  if (!info) return false
  if (!dict || dictLang !== lang) {
    // Some strict security settings switch it off (Lockdown Mode on a Mac).
    if (typeof WebAssembly === 'undefined') {
      throw new Error('spell checking needs WebAssembly, which is switched off on this computer')
    }
    const [{ createHunspellFromStrings }, [aff, dic]] = await Promise.all([import('hunspell-wasm'), files(lang)])
    const made = await createHunspellFromStrings(aff, dic)
    drop() // the last one; its memory isn't freed by itself
    dict = made
    dictLang = lang
  }
  if (path !== ignoreFor) {
    ignoreAll = new Set()
    ignoreFor = path
  }
  const lists = await SpellingWords()
  personal.clear()
  bookWords.clear()
  for (const w of lists.personal || []) personal.add(w)
  for (const w of lists.book || []) bookWords.add(w)
  return true
}

function drop() {
  dict?.dispose()
  dict = null
  dictLang = ''
}

// forgetDictionary drops a language that was updated or removed.
export function forgetDictionary(lang) {
  if (lang === dictLang) drop()
}

// inLists: a word added to a list, or ignored, is known as written and
// with a capital first letter (a word at the start of a sentence).
function inLists(w) {
  const lower = w[0].toLowerCase() + w.slice(1)
  for (const set of [personal, bookWords, ignoreAll]) {
    if (set.has(w) || (lower !== w && set.has(lower))) return true
  }
  return false
}

// isKnown reports whether a word is spelled right.
export function isKnown(word) {
  const w = norm(word)
  if (inLists(w) || dict.testSpelling(w)) return true
  // German joins "es" to any word in speech (ist's, wenn's, mir's).
  return dictLang.startsWith('de') && /.'s$/.test(w) && isKnown(w.slice(0, -2))
}

// swapped reports whether b is a with two neighbouring letters swapped
// (a typing slip: "teh", "the").
function swapped(a, b) {
  if (a.length !== b.length) return false
  let i = 0
  while (i < a.length && a[i] === b[i]) i++
  return i < a.length - 1 && a[i] === b[i + 1] && a[i + 1] === b[i] && a.slice(i + 2) === b.slice(i + 2)
}

const allCaps = (w) => w.length > 1 && w === w.toUpperCase() && w !== w.toLowerCase()

// suggest lists likely corrections, best first: Hunspell's order, with
// swapped letters moved to the front ("Teh" gave "Te" before "The") and
// acronyms to the end, unless the word is in capitals. Sorting them by the
// number of edits was tried and was worse. Curly apostrophes stay curly if
// the word had one.
export function suggest(word) {
  const w = norm(word)
  const lw = w.toLowerCase()
  const rank = (s) => (swapped(lw, s.toLowerCase()) ? 0 : allCaps(s) && !allCaps(w) ? 2 : 1)
  const curly = word.includes('’')
  return dict.getSpellingSuggestions(w)
    .sort((a, b) => rank(a) - rank(b))
    .map((s) => (curly ? s.replace(/'/g, '’') : s))
}

export function ignoreWord(word) {
  ignoreAll.add(norm(word))
}

// addWord adds a word to the personal list (toBook false) or the book's.
export async function addWord(word, toBook) {
  const w = norm(word)
  await AddSpellingWord(w, toBook)
  ;(toBook ? bookWords : personal).add(w)
}
