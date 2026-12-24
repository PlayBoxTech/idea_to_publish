// Spell checking: finding the words in a scene's Markdown and checking
// them against the dictionary (nspell with the bundled en_US Hunspell
// files) and the author's word lists. Check Spelling (SpellCheck.svelte)
// uses it to go through the book.

import { SpellingWords, AddSpellingWord } from '../../wailsjs/go/main/App'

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

let dict = null // the nspell instance, loaded once
const personal = new Set()
const bookWords = new Set()
let ignoreAll = new Set() // Ignore All: until the book is closed
let ignoreFor = '' // the book Ignore All is for

const norm = (w) => w.replace(/’/g, "'")

// load gets the dictionary (the first time) and the word lists for the
// book at path. The dictionary is only fetched when first needed, so it
// adds nothing to starting the app.
export async function load(path) {
  if (!dict) {
    const [{ default: nspell }, aff, dic] = await Promise.all([
      import('nspell'),
      import('../assets/dictionaries/en_US/en_US.aff?raw'),
      import('../assets/dictionaries/en_US/en_US.dic?raw'),
    ])
    dict = nspell(aff.default, dic.default)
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
  return inLists(w) || dict.correct(w)
}

// distance counts the edits between two words: a letter added, removed,
// changed, or two neighbours swapped (each counts 1).
function distance(a, b) {
  const d = Array.from({ length: a.length + 1 }, (_, i) => [i])
  for (let j = 1; j <= b.length; j++) d[0][j] = j
  for (let i = 1; i <= a.length; i++) {
    for (let j = 1; j <= b.length; j++) {
      const cost = a[i - 1] === b[j - 1] ? 0 : 1
      d[i][j] = Math.min(d[i - 1][j] + 1, d[i][j - 1] + 1, d[i - 1][j - 1] + cost)
      if (i > 1 && j > 1 && a[i - 1] === b[j - 2] && a[i - 2] === b[j - 1]) d[i][j] = Math.min(d[i][j], d[i - 2][j - 2] + 1)
    }
  }
  return d[a.length][b.length]
}

const sameLetters = (a, b) => [...a].sort().join('') === [...b].sort().join('')
const allCaps = (w) => w.length > 1 && w === w.toUpperCase() && w !== w.toLowerCase()

// suggest lists likely corrections, best first. nspell's own order puts
// "Ten" before "The" for "Teh", so they are sorted again: fewest edits
// first; among those, the same letters in another order (a typing slip),
// then the same length; acronyms last unless the word is in capitals.
// Curly apostrophes stay curly if the word had one.
export function suggest(word) {
  const w = norm(word)
  const lw = w.toLowerCase()
  const rank = (s, i) => {
    const ls = s.toLowerCase()
    return [
      allCaps(s) && !allCaps(w) ? 1 : 0,
      distance(lw, ls),
      sameLetters(lw, ls) ? 0 : 1,
      ls.length === lw.length ? 0 : 1,
      i,
    ]
  }
  const curly = word.includes('’')
  return dict.suggest(w)
    .map((s, i) => ({ s, r: rank(s, i) }))
    .sort((a, b) => {
      for (let k = 0; k < a.r.length; k++) if (a.r[k] !== b.r[k]) return a.r[k] - b.r[k]
      return 0
    })
    .map(({ s }) => (curly ? s.replace(/'/g, '’') : s))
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
