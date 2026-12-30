package dictionary

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func sum(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

// site is an https server holding files by path.
func site(t *testing.T, files map[string]string) (*httptest.Server, *Store) {
	t.Helper()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if to, ok := strings.CutPrefix(r.URL.Path, "/to-http/"); ok {
			http.Redirect(w, r, "http://"+r.Host+"/"+to, http.StatusFound)
			return
		}
		b, ok := files[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte(b))
	}))
	t.Cleanup(srv.Close)
	c := srv.Client()
	c.CheckRedirect = NewClient().CheckRedirect
	return srv, &Store{Dir: filepath.Join(t.TempDir(), "dictionaries"), Client: c}
}

func lang(base, code, aff, dic string) Language {
	return Language{Code: code, Name: "Test " + code, Engine: 1, Licence: "MIT",
		Aff: File{URL: base + "/a", SHA256: sum(aff), Size: int64(len(aff))},
		Dic: File{URL: base + "/d", SHA256: sum(dic), Size: int64(len(dic))}}
}

func leftovers(t *testing.T, s *Store) {
	t.Helper()
	entries, _ := os.ReadDir(s.Dir)
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") {
			t.Errorf("left behind: %s", e.Name())
		}
	}
}

func TestInstallAndRemove(t *testing.T) {
	files := map[string]string{"/a": "SET UTF-8\n", "/d": "1\nchat\n"}
	srv, s := site(t, files)
	l := lang(srv.URL, "fr", files["/a"], files["/d"])
	if len(s.Installed()) != 0 {
		t.Fatal("something installed at the start")
	}
	if err := s.Install(context.Background(), l); err != nil {
		t.Fatal(err)
	}
	in := s.Installed()
	if len(in) != 1 || in[0].Code != "fr" || in[0].Size != 17 || !in[0].Same(l) {
		t.Fatalf("installed: %+v", in)
	}
	if b, _ := os.ReadFile(s.Path("fr", DicName)); string(b) != "1\nchat\n" {
		t.Errorf("dic = %q", b)
	}

	// A newer version replaces it.
	files["/d"] = "2\nchat\nchien\n"
	l2 := lang(srv.URL, "fr", files["/a"], files["/d"])
	if in[0].Same(l2) {
		t.Error("another version counted as the same")
	}
	if err := s.Install(context.Background(), l2); err != nil {
		t.Fatal(err)
	}
	if i, ok := s.Get("fr"); !ok || !i.Same(l2) {
		t.Errorf("not replaced: %+v", i)
	}

	// A download that fails or is not the listed file keeps the old one.
	files["/d"] = "2\nchat\nCHIEN\n" // the right size, but not the listed file
	if err := s.Install(context.Background(), l2); !errors.Is(err, ErrDamaged) {
		t.Errorf("changed file: %v", err)
	}
	files["/d"] = strings.Repeat("x", 500) // longer than the list says
	if err := s.Install(context.Background(), l2); !errors.Is(err, ErrDamaged) {
		t.Errorf("longer file: %v", err)
	}
	delete(files, "/d")
	if err := s.Install(context.Background(), l2); err == nil || !strings.Contains(err.Error(), "404") {
		t.Errorf("missing file: %v", err)
	}
	if i, ok := s.Get("fr"); !ok || !i.Same(l2) {
		t.Error("a failed download lost the installed dictionary")
	}
	leftovers(t, s)

	if err := s.Remove("fr"); err != nil || len(s.Installed()) != 0 {
		t.Errorf("remove: %v, %v left", err, s.Installed())
	}
	if err := s.Remove("fr"); err != nil {
		t.Errorf("removing it twice: %v", err)
	}
}

func TestHTTPSOnly(t *testing.T) {
	files := map[string]string{"/a": "a", "/d": "d"}
	srv, s := site(t, files)
	l := lang(srv.URL, "fr", "a", "d")
	l.Dic.URL = strings.Replace(l.Dic.URL, "https:", "http:", 1)
	if err := s.Install(context.Background(), l); err == nil {
		t.Error("an http file was accepted")
	}
	l.Dic.URL = srv.URL + "/to-http/d"
	if err := s.Install(context.Background(), l); err == nil {
		t.Error("a redirect to http was followed")
	}
	if _, err := s.FetchList(context.Background(), "http://example.invalid/list.json"); err == nil {
		t.Error("an http list was accepted")
	}
	if len(s.Installed()) != 0 {
		t.Error("something was installed")
	}
}

func TestCodes(t *testing.T) {
	for _, good := range []string{"fr", "en_GB", "es_MX", "sr_Latn"} {
		if !ValidCode(good) {
			t.Errorf("%q refused", good)
		}
	}
	s := &Store{Dir: t.TempDir()}
	for _, bad := range []string{"", ".", "..", "../fr", "fr/..", "FR", "en-GB", "en_gb", "fr\x00", `fr\x`, ".new-1", "fr\n"} {
		if ValidCode(bad) {
			t.Errorf("%q accepted", bad)
		}
		if s.Remove(bad) == nil || s.Path(bad, AffName) != "" {
			t.Errorf("%q used as a folder", bad)
		}
	}
	if s.Path("fr", "../../settings.json") != "" {
		t.Error("another file's path was given")
	}
}

func TestParseList(t *testing.T) {
	ok := lang("https://x.test", "fr", "a", "d")
	newer := lang("https://x.test", "de", "a", "d")
	newer.Engine = Engine + 1
	plain := lang("http://x.test", "es", "a", "d")
	escape := lang("https://x.test", "../x", "a", "d")
	noSum := lang("https://x.test", "it", "a", "d")
	noSum.Dic.SHA256 = ""
	big := lang("https://x.test", "nl", "a", "d")
	big.Dic.Size = maxFile + 1
	own := lang("https://x.test", BuiltIn, "a", "d")
	b, _ := json.Marshal(List{Format: 1, Languages: []Language{ok, newer, plain, escape, noSum, big, own, ok}})
	l, err := ParseList(b)
	if err != nil || len(l.Languages) != 1 || l.Languages[0].Code != "fr" {
		t.Errorf("kept %+v, %v", l, err)
	}
	if _, err := ParseList([]byte(`{"format": 2, "languages": "something new"}`)); !errors.Is(err, ErrNewer) {
		t.Errorf("a newer format: %v", err)
	}
	for _, bad := range []string{"", "<html>parked</html>", "{}", "[]"} {
		if _, err := ParseList([]byte(bad)); err == nil {
			t.Errorf("%q read as a list", bad)
		}
	}
	// Fields added later don't stop this version.
	if _, err := ParseList([]byte(`{"format":1,"new":true,"languages":[{"code":"fr","extra":1}]}`)); err != nil {
		t.Errorf("unknown fields: %v", err)
	}
}

// The master copy of the list must be one the app can use, whole.
func TestMasterList(t *testing.T) {
	b, err := os.ReadFile("../../dictionaries/dictionaries.json")
	if err != nil {
		t.Fatal(err)
	}
	var raw List
	if err := json.Unmarshal(b, &raw); err != nil {
		t.Fatal(err)
	}
	l, err := ParseList(b)
	if err != nil {
		t.Fatal(err)
	}
	usable := 0
	for _, x := range raw.Languages {
		if err := x.Check(); err != nil {
			t.Error(err)
		}
		if x.Engine <= Engine {
			usable++
		}
	}
	if len(l.Languages) != usable || usable == 0 {
		t.Errorf("%d of %d usable entries read", len(l.Languages), usable)
	}
}
