// Package dictionary gets spelling dictionaries for other languages: the
// list of them from the website, the files themselves, and the ones
// installed in the app's config folder. US English is not among them; it
// is part of the app.
//
// It goes online only when FetchList or Install is called, which the app
// does only when the author opens Tools > Dictionaries or clicks Download.
// Everything is fetched over https, no larger than expected, and a
// dictionary is kept only if its SHA-256 is the one in the list.
package dictionary

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// ListURL is where the list is. Every released copy of the app asks for
// it here, so this address must never change.
const ListURL = "https://ideatopress.app/dictionaries.json"

const (
	// Format is the list's layout this version understands. It is raised
	// only for a change an older app could not read.
	Format = 1
	// Engine is what this version's spell checker can handle. A dictionary
	// that needs more has a higher number in the list, and older apps
	// leave it out. 1: nspell, in test builds only, which could not do
	// German, Dutch, Italian or Portuguese. 2: Hunspell itself.
	Engine = 2

	maxList = 1 << 20  // the list, in bytes
	maxFile = 20 << 20 // one dictionary file

	// BuiltIn is the language that is part of the app.
	BuiltIn = "en_US"
)

// The files of an installed dictionary, in a folder named after its code.
const (
	AffName  = "index.aff"
	DicName  = "index.dic"
	infoName = "info.json"
)

var (
	// ErrNewer is returned for a list made for a newer version of the app.
	ErrNewer = errors.New("the list of dictionaries needs a newer version of Idea to Press")
	// ErrDamaged is returned for a file that isn't the one in the list.
	ErrDamaged = errors.New("the download was damaged or is not the expected file, so it was not installed")
	// ErrNotInList is returned for a language the list doesn't have.
	ErrNotInList = errors.New("that language is not in the list")
)

var codeRE = regexp.MustCompile(`^[a-z]{2,3}(_[A-Z][A-Za-z]{1,7})?$`)

// ValidCode reports whether code is a language code like "fr" or "en_GB".
// It is also a folder name, so nothing else is accepted.
func ValidCode(code string) bool { return codeRE.MatchString(code) }

// File is one file to download.
type File struct {
	URL    string `json:"url"`
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"` // bytes
}

// Language is a dictionary in the list.
type Language struct {
	Code       string `json:"code"` // "en_GB"
	Name       string `json:"name"` // "English (UK)"
	Engine     int    `json:"engine"`
	Licence    string `json:"licence"`
	LicenceURL string `json:"licenceUrl,omitempty"`
	Note       string `json:"note,omitempty"` // shown under the name
	Aff        File   `json:"aff"`
	Dic        File   `json:"dic"`
}

// Size is the whole download, in bytes.
func (l Language) Size() int64 { return l.Aff.Size + l.Dic.Size }

// List is the file on the website.
type List struct {
	Format    int        `json:"format"`
	Languages []Language `json:"languages"`
}

func (f File) check() error {
	u, err := url.Parse(f.URL)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return errors.New("its address is not https")
	}
	if b, err := hex.DecodeString(f.SHA256); err != nil || len(b) != sha256.Size {
		return errors.New("its SHA-256 is not valid")
	}
	if f.Size <= 0 || f.Size > maxFile {
		return errors.New("its size is not valid")
	}
	return nil
}

// Check reports what is wrong with an entry of the list, if anything.
func (l Language) Check() error {
	if !ValidCode(l.Code) || l.Code == BuiltIn {
		return fmt.Errorf("%q is not a language code the list can have", l.Code)
	}
	if strings.TrimSpace(l.Name) == "" {
		return errors.New(l.Code + " has no name")
	}
	for name, f := range map[string]File{"aff": l.Aff, "dic": l.Dic} {
		if err := f.check(); err != nil {
			return fmt.Errorf("%s, %s file: %w", l.Code, name, err)
		}
	}
	if l.LicenceURL != "" && !strings.HasPrefix(l.LicenceURL, "https://") {
		return errors.New(l.Code + ": the licence's address is not https")
	}
	return nil
}

// ParseList reads the list, leaving out entries this version can't use: a
// mistake in one language doesn't take the others away.
func ParseList(b []byte) (*List, error) {
	unreadable := errors.New("the list of dictionaries could not be read")
	var v struct {
		Format int `json:"format"`
	}
	if err := json.Unmarshal(b, &v); err != nil || v.Format < 1 {
		return nil, unreadable
	}
	if v.Format > Format { // before the rest, whose layout may be new
		return nil, ErrNewer
	}
	var l List
	if err := json.Unmarshal(b, &l); err != nil {
		return nil, unreadable
	}
	seen := map[string]bool{}
	good := []Language{}
	for _, x := range l.Languages {
		if x.Engine > Engine || x.Check() != nil || seen[x.Code] {
			continue
		}
		seen[x.Code] = true
		good = append(good, x)
	}
	l.Languages = good
	return &l, nil
}

// Find returns the list's entry for a language.
func (l *List) Find(code string) (Language, bool) {
	if l != nil {
		for _, x := range l.Languages {
			if x.Code == code {
				return x, true
			}
		}
	}
	return Language{}, false
}

// Info describes an installed dictionary (its info.json).
type Info struct {
	Code       string `json:"code"`
	Name       string `json:"name"`
	Licence    string `json:"licence"`
	LicenceURL string `json:"licenceUrl,omitempty"`
	Size       int64  `json:"size"`
	AffSHA256  string `json:"affSha256"`
	DicSHA256  string `json:"dicSha256"`
}

// Same reports whether the installed files are the ones in the list.
func (i Info) Same(l Language) bool {
	return strings.EqualFold(i.AffSHA256, l.Aff.SHA256) && strings.EqualFold(i.DicSHA256, l.Dic.SHA256)
}

// Store is the folder the dictionaries are installed in.
type Store struct {
	Dir    string
	Client *http.Client // nil = NewClient
	Agent  string       // the User-Agent sent: the app's name and version only
}

// NewClient makes the client used for downloads: https only, also when
// sent on to another address.
func NewClient() *http.Client {
	return &http.Client{
		Timeout: 3 * time.Minute,
		CheckRedirect: func(r *http.Request, via []*http.Request) error {
			if r.URL.Scheme != "https" {
				return errors.New("sent on to an address that is not https")
			}
			if len(via) >= 5 {
				return errors.New("sent on too many times")
			}
			return nil
		},
	}
}

// get fetches an https address, at most limit bytes.
func (s *Store) get(ctx context.Context, address string, limit int64) ([]byte, error) {
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	if r.URL.Scheme != "https" {
		return nil, errors.New("the address is not https")
	}
	if s.Agent != "" {
		r.Header.Set("User-Agent", s.Agent)
	}
	c := s.Client
	if c == nil {
		c = NewClient()
	}
	resp, err := c.Do(r)
	if err != nil {
		// "Get "https://…": dial tcp…" says more than an author wants.
		return nil, fmt.Errorf("could not reach %s. Check your internet connection and try again", r.URL.Host)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s answered “%s”. Try again later", r.URL.Host, resp.Status)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, fmt.Errorf("the download from %s stopped part-way. Try again", r.URL.Host)
	}
	if int64(len(b)) > limit {
		return nil, ErrDamaged
	}
	return b, nil
}

// FetchList gets the list from the website. It is small, so a site that
// doesn't answer is given up on soon.
func (s *Store) FetchList(ctx context.Context, address string) (*List, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	b, err := s.get(ctx, address, maxList)
	if err != nil {
		return nil, err
	}
	return ParseList(b)
}

func (s *Store) fetch(ctx context.Context, f File) ([]byte, error) {
	b, err := s.get(ctx, f.URL, f.Size)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(b)
	if !strings.EqualFold(hex.EncodeToString(sum[:]), f.SHA256) {
		return nil, ErrDamaged
	}
	return b, nil
}

// Install downloads a dictionary and puts it in the folder, replacing an
// older copy. It is put together in a folder beside it and then renamed,
// so a failed download leaves whatever was there before.
func (s *Store) Install(ctx context.Context, l Language) error {
	if err := l.Check(); err != nil {
		return err
	}
	aff, err := s.fetch(ctx, l.Aff)
	if err != nil {
		return err
	}
	dic, err := s.fetch(ctx, l.Dic)
	if err != nil {
		return err
	}
	info, err := json.MarshalIndent(Info{
		Code: l.Code, Name: l.Name, Licence: l.Licence, LicenceURL: l.LicenceURL,
		Size: int64(len(aff) + len(dic)), AffSHA256: l.Aff.SHA256, DicSHA256: l.Dic.SHA256,
	}, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(s.Dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(s.Dir, ".new-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	if err := os.Chmod(tmp, 0o755); err != nil {
		return err
	}
	for name, b := range map[string][]byte{AffName: aff, DicName: dic, infoName: info} {
		if err := os.WriteFile(filepath.Join(tmp, name), b, 0o644); err != nil {
			return err
		}
	}
	if err := s.Remove(l.Code); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(s.Dir, l.Code))
}

// Remove deletes an installed dictionary. One that isn't there is fine.
// Only the files Install made are deleted, then the folder if it is empty.
func (s *Store) Remove(code string) error {
	if !ValidCode(code) {
		return ErrNotInList
	}
	dir := filepath.Join(s.Dir, code)
	for _, name := range []string{infoName, AffName, DicName} {
		if err := os.Remove(filepath.Join(dir, name)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	if err := os.Remove(dir); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// Get returns an installed dictionary's description.
func (s *Store) Get(code string) (Info, bool) {
	var i Info
	if !ValidCode(code) {
		return i, false
	}
	dir := filepath.Join(s.Dir, code)
	b, err := os.ReadFile(filepath.Join(dir, infoName))
	if err != nil || json.Unmarshal(b, &i) != nil || i.Code != code {
		return i, false
	}
	for _, name := range []string{AffName, DicName} {
		if st, err := os.Stat(filepath.Join(dir, name)); err != nil || !st.Mode().IsRegular() {
			return i, false
		}
	}
	return i, true
}

// Installed lists the installed dictionaries, by name.
func (s *Store) Installed() []Info {
	entries, _ := os.ReadDir(s.Dir)
	out := []Info{}
	for _, e := range entries {
		if i, ok := s.Get(e.Name()); ok {
			out = append(out, i)
		}
	}
	sort.Slice(out, func(a, b int) bool { return out[a].Name < out[b].Name })
	return out
}

// Path returns the path of an installed dictionary's file (AffName or
// DicName), or "" if there is none.
func (s *Store) Path(code, name string) string {
	if name != AffName && name != DicName {
		return ""
	}
	if _, ok := s.Get(code); !ok {
		return ""
	}
	return filepath.Join(s.Dir, code, name)
}
