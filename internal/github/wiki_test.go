package github

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/cgi" //nolint:gosec // serves git http-backend to the test, not to the network
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kanywst/kwangmyong/internal/identity"
	"github.com/kanywst/kwangmyong/internal/rules"
)

func TestWebURL(t *testing.T) {
	for base, want := range map[string]string{
		"https://api.github.com":     "https://github.com",
		"https://api.acme.ghe.com":   "https://acme.ghe.com",
		"https://ghe.example/api/v3": "https://ghe.example",
		"http://127.0.0.1:8080":      "http://127.0.0.1:8080",
	} {
		if got := (&Client{Base: base}).webURL(); got != want {
			t.Errorf("%s: got %s, want %s", base, got, want)
		}
	}
}

func gitIn(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=Taro Yamada", "GIT_AUTHOR_EMAIL=taro@example.com",
		"GIT_COMMITTER_NAME=wiki", "GIT_COMMITTER_EMAIL=wiki@example.com")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func TestRepoNotFound(t *testing.T) {
	for msg, want := range map[string]bool{
		"remote: Repository not found.\nfatal: repository 'https://github.com/a/b.wiki.git/' not found":  true,
		"fatal: repository 'http://127.0.0.1:1/a/b.wiki.git/' not found":                                 true,
		"warning: templates not found in /nope\nfatal: unable to access 'https://x/': Could not connect": false,
		"fatal: unable to access 'https://x/': The requested URL returned error: 302":                    false,
	} {
		if got := repoNotFound.MatchString(msg); got != want {
			t.Errorf("%q: got %v", msg, got)
		}
	}
}

func TestUnreachableWikiIsNotEmpty(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not found")
	}
	// A missing template dir makes git warn "templates not found".
	t.Setenv("GIT_TEMPLATE_DIR", filepath.Join(t.TempDir(), "nope"))
	srv := httptest.NewServer(http.NotFoundHandler())
	base := srv.URL
	srv.Close() // nothing listens there now
	s := &Scanner{C: &Client{Base: base, token: "tok"}}
	if err := s.wiki(context.Background(), "acme/app"); err == nil || errors.Is(err, errNoWiki) {
		t.Errorf("a connection failure was taken for an empty wiki: %v", err)
	}
}

func TestWikiCloneDoesNotFollowRedirects(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not found")
	}
	var leaked []string
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		leaked = append(leaked, r.Method+" "+r.URL.Path+" "+r.Header.Get("Authorization"))
		http.NotFound(w, r)
	}))
	t.Cleanup(other.Close)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+r.URL.RequestURI(), http.StatusFound) //nolint:gosec // the redirect is the test
	}))
	t.Cleanup(srv.Close)
	s := &Scanner{C: &Client{HTTP: srv.Client(), Base: srv.URL, token: "tok"}}
	err := s.wiki(context.Background(), "acme/moved")
	if err == nil || errors.Is(err, errNoWiki) {
		t.Errorf("a redirect should stop the sweep: %v", err)
	}
	if len(leaked) != 0 {
		t.Errorf("the clone followed the redirect: %v", leaked)
	}
}

// wikiRepo serves root/acme/app.wiki.git over smart HTTP: a page that
// names a home path, a page deleted since, and one commit by Taro Yamada.
func wikiRepo(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	work := filepath.Join(root, "work")
	if err := os.Mkdir(work, 0o750); err != nil {
		t.Fatal(err)
	}
	gitIn(t, work, "init", "-q", "-b", "master")
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(work, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("Home.md", "# Home\n\nRun it from /Users/tyamada/src/app.\n")
	write("Notes.md", "ping tyamada\n")
	gitIn(t, work, "add", ".")
	gitIn(t, work, "commit", "-q", "-m", "init")
	gitIn(t, work, "rm", "-q", "Notes.md")
	gitIn(t, work, "commit", "-q", "-m", "drop notes")
	// A commit only a tag still reaches.
	gitIn(t, work, "switch", "-q", "-c", "old")
	write("Old.md", "by tyamada\n")
	gitIn(t, work, "add", "Old.md")
	gitIn(t, work, "commit", "-q", "-m", "old")
	gitIn(t, work, "tag", "v1")
	gitIn(t, work, "switch", "-q", "master")
	gitIn(t, work, "branch", "-q", "-D", "old")
	gitIn(t, root, "clone", "-q", "--bare", work, filepath.Join(root, "acme", "app.wiki.git"))
	return root
}

func TestScanWikis(t *testing.T) {
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git not found")
	}
	root := wikiRepo(t)
	backend := &cgi.Handler{Path: git, Args: []string{"http-backend"}, Env: []string{"GIT_PROJECT_ROOT=" + root, "GIT_HTTP_EXPORT_ALL=1"}}
	wantAuth := "Basic " + base64.StdEncoding.EncodeToString([]byte("x-access-token:tok"))

	mux := http.NewServeMux()
	j := func(w http.ResponseWriter, v any) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(v)
	}
	mux.HandleFunc("/user", func(w http.ResponseWriter, _ *http.Request) { j(w, map[string]string{"login": "x"}) })
	mux.HandleFunc("/orgs/acme/repos", func(w http.ResponseWriter, _ *http.Request) {
		j(w, []map[string]any{
			{"full_name": "acme/app", "has_wiki": true},
			{"full_name": "acme/empty", "has_wiki": true},
			{"full_name": "acme/off"},
		})
	})
	mux.HandleFunc("/repos/acme/app", func(w http.ResponseWriter, _ *http.Request) {
		j(w, map[string]any{"full_name": "acme/app", "has_wiki": true})
	})
	for _, p := range []string{"issues", "issues/comments", "pulls/comments", "releases"} {
		for _, r := range []string{"app", "empty", "off"} {
			mux.HandleFunc("/repos/acme/"+r+"/"+p, func(w http.ResponseWriter, _ *http.Request) { j(w, []any{}) })
		}
	}
	var clones []string
	mux.HandleFunc("/acme/", func(w http.ResponseWriter, r *http.Request) {
		repo, _, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/acme/"), "/")
		if strings.HasSuffix(r.URL.Path, "/info/refs") {
			clones = append(clones, repo)
		}
		switch {
		case r.Header.Get("Authorization") != wantAuth:
			http.Error(w, "auth", http.StatusUnauthorized)
		case repo == "app.wiki.git":
			backend.ServeHTTP(w, r)
		default:
			http.NotFound(w, r) // what GitHub answers for a wiki with no pages
		}
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	m, err := rules.New(identity.Expand(identity.Identity{
		Names: []string{"Taro Yamada"}, Logins: []string{"tyamada"}, Emails: []string{"taro@example.com"},
	}), nil)
	if err != nil {
		t.Fatal(err)
	}
	s := &Scanner{C: &Client{HTTP: srv.Client(), Base: srv.URL, token: "tok"}, M: m}
	got, err := s.Run(context.Background(), Options{Owner: "acme", Wikis: true, Concurrency: 1})
	if err != nil {
		t.Fatal(err)
	}
	var seen []string
	for _, f := range got {
		if f.Surface != Surface {
			t.Errorf("surface %q, want %q", f.Surface, Surface)
		}
		seen = append(seen, f.Field+" "+f.Location)
	}
	joined := strings.Join(seen, "\n")
	for _, want := range []string{
		"wiki.file acme/app.wiki Home.md",
		"wiki.history acme/app.wiki Notes.md@",
		"wiki.history acme/app.wiki Old.md@",
		"wiki.author.name acme/app.wiki commit ",
		"wiki.author.email acme/app.wiki commit ",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("missing %q in\n%s", want, joined)
		}
	}
	if c := strings.Join(clones, ","); c != "app.wiki.git,empty.wiki.git" {
		t.Errorf("clones: %s", c)
	}

	clones = nil
	s = &Scanner{C: &Client{HTTP: srv.Client(), Base: srv.URL, token: "tok"}, M: m}
	if _, err := s.Run(context.Background(), Options{Owner: "acme", Concurrency: 1}); err != nil {
		t.Fatal(err)
	}
	if len(clones) != 0 {
		t.Errorf("wikis off but cloned: %v", clones)
	}

	s = &Scanner{C: &Client{HTTP: srv.Client(), Base: srv.URL, token: "wrong"}, M: m}
	_, err = s.Run(context.Background(), Options{Owner: "acme", Repo: "app", Wikis: true})
	if err == nil || !strings.Contains(err.Error(), "app.wiki.git") {
		t.Errorf("a wiki the token cannot read should stop the sweep: %v", err)
	}
}
