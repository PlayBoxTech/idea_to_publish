// The names of spelling languages ("en_GB" → "English (UK)").

// The names in the website's list, for a language that isn't installed here.
// The system's own differ ("British English").
const NAMES = {
  en_US: 'English (US)', en_GB: 'English (UK)', en_CA: 'English (Canada)', en_AU: 'English (Australia)',
  fr: 'French (France)', fr_CA: 'French (Canada)',
  de: 'German (Germany)', de_AT: 'German (Austria)', es: 'Spanish (Spain)', es_MX: 'Spanish (Mexico)',
  it: 'Italian', nl: 'Dutch', pt_BR: 'Portuguese (Brazil)', pt_PT: 'Portuguese (Portugal)',
}

// bookLanguages lists the languages a new book can be in: [[code, name]], by
// name. They need not be installed: opening the book offers to download one.
export function bookLanguages(installed = []) {
  const all = { ...Object.fromEntries(installed.map((d) => [d.code, d.name])), ...NAMES }
  return Object.entries(all).sort((a, b) => a[1].localeCompare(b[1]))
}

// languageName uses the list's name, else the installed dictionary's, else
// what the system calls the language.
export function languageName(code, installed = []) {
  if (NAMES[code]) return NAMES[code]
  const d = installed.find((x) => x.code === code)
  if (d) return d.name
  try {
    return new Intl.DisplayNames(['en'], { type: 'language' }).of(code.replace('_', '-')) || code
  } catch (e) {
    return code
  }
}
