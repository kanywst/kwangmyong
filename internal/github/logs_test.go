package github

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/kanywst/kwangmyong/internal/identity"
	"github.com/kanywst/kwangmyong/internal/rules"
)

func logZip(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte(body))
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func logsServer(t *testing.T, logs func(id string, w http.ResponseWriter, r *http.Request)) (*httptest.Server, *[]string) {
	t.Helper()
	mux := http.NewServeMux()
	j := func(w http.ResponseWriter, v any) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(v)
	}
	var mu sync.Mutex
	var fetched []string
	var srv *httptest.Server
	mux.HandleFunc("/user", func(w http.ResponseWriter, _ *http.Request) { j(w, map[string]string{"login": "x"}) })
	mux.HandleFunc("/repos/acme/app", func(w http.ResponseWriter, _ *http.Request) { j(w, map[string]any{"full_name": "acme/app"}) })
	for _, p := range []string{"issues", "issues/comments", "pulls/comments", "releases"} {
		mux.HandleFunc("/repos/acme/app/"+p, func(w http.ResponseWriter, _ *http.Request) { j(w, []any{}) })
	}
	mux.HandleFunc("/repos/acme/app/actions/runs", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("page") == "" {
			w.Header().Set("Link", fmt.Sprintf(`<%s/repos/acme/app/actions/runs?page=2>; rel="next"`, srv.URL))
			j(w, map[string]any{"workflow_runs": []map[string]any{{"id": 30}, {"id": 29}}})
			return
		}
		j(w, map[string]any{"workflow_runs": []map[string]any{{"id": 28}, {"id": 27}}})
	})
	mux.HandleFunc("/repos/acme/app/actions/runs/{id}/logs", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		fetched = append(fetched, r.PathValue("id"))
		mu.Unlock()
		logs(r.PathValue("id"), w, r)
	})
	mux.HandleFunc("/archive/{id}", func(w http.ResponseWriter, r *http.Request) {
		logs("archive/"+r.PathValue("id"), w, r)
	})
	srv = httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv, &fetched
}

func logsMatcher(t *testing.T) *rules.Matcher {
	t.Helper()
	m, err := rules.New(identity.Expand(identity.Identity{
		Names: []string{"Taro Yamada"}, Logins: []string{"tyamada"}, Emails: []string{"taro@example.com"},
	}), nil)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestScanActionsLogs(t *testing.T) {
	full := logZip(t, map[string]string{
		"0_build.txt":          "2026-12-01T00:00:00.0000000Z Run make\n2026-12-01T00:00:01.0000000Z cp /Users/tyamada/.config/app.toml .\n",
		"build/1_Run make.txt": "2026-12-01T00:00:01.0000000Z cp /Users/tyamada/.config/app.toml .\n",
		"build/system.txt":     "runner: /home/runner/work/app\n",
		"1_test.txt":           "2026-12-01T00:00:02.0000000Z Author: Taro Yamada <taro@example.com>\n",
	})
	nested := logZip(t, map[string]string{"lint/1_Run lint.txt": "ok\nsigned off by tyamada\n"})
	srv, fetched := logsServer(t, func(id string, w http.ResponseWriter, r *http.Request) {
		switch id {
		case "30":
			http.Redirect(w, r, "/archive/30", http.StatusFound)
		case "archive/30":
			_, _ = w.Write(full)
		case "29":
			http.Error(w, "expired", http.StatusGone)
		case "28":
			_, _ = w.Write(nested)
		default:
			t.Errorf("run %s should not be read", id)
		}
	})
	s := &Scanner{C: &Client{HTTP: srv.Client(), Base: srv.URL}, M: logsMatcher(t)}
	got, err := s.Run(context.Background(), Options{Owner: "acme", Repo: "app", Logs: 3})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(*fetched, ",") != "30,29,28" {
		t.Errorf("fetched runs %v, want the 3 most recent", *fetched)
	}
	var where []string
	for _, f := range got {
		if f.Field != "actions.log" {
			t.Errorf("field %q, want actions.log", f.Field)
		}
		where = append(where, fmt.Sprintf("%s:%d %s", f.Location, f.Line, f.RuleID))
	}
	joined := strings.Join(where, "\n")
	for _, want := range []string{
		"acme/app run 30 0_build.txt:2 ",
		"acme/app run 30 1_test.txt:1 identity.email",
		"acme/app run 28 lint/1_Run lint.txt:2 ",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("missing %q in\n%s", want, joined)
		}
	}
	if strings.Contains(joined, "build/") || strings.Contains(joined, "run 29") {
		t.Errorf("step logs that repeat the job log, or an expired run, were read:\n%s", joined)
	}
}

func TestLogsOffByDefault(t *testing.T) {
	srv, fetched := logsServer(t, func(id string, _ http.ResponseWriter, _ *http.Request) {
		t.Errorf("run %s read with Logs 0", id)
	})
	s := &Scanner{C: &Client{HTTP: srv.Client(), Base: srv.URL}, M: logsMatcher(t)}
	if _, err := s.Run(context.Background(), Options{Owner: "acme", Repo: "app"}); err != nil {
		t.Fatal(err)
	}
	if len(*fetched) != 0 {
		t.Errorf("fetched %v", *fetched)
	}
}

func TestLogsForbiddenStops(t *testing.T) {
	srv, _ := logsServer(t, func(_ string, w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "Resource not accessible by integration", http.StatusForbidden)
	})
	s := &Scanner{C: &Client{HTTP: srv.Client(), Base: srv.URL}, M: logsMatcher(t)}
	_, err := s.Run(context.Background(), Options{Owner: "acme", Repo: "app", Logs: 1})
	if !isStatus(err, http.StatusForbidden) {
		t.Fatalf("err %v, want the 403 instead of an empty report", err)
	}
}

func TestBadLogArchive(t *testing.T) {
	srv, _ := logsServer(t, func(_ string, w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("not a zip"))
	})
	s := &Scanner{C: &Client{HTTP: srv.Client(), Base: srv.URL}, M: logsMatcher(t)}
	_, err := s.Run(context.Background(), Options{Owner: "acme", Repo: "app", Logs: 1})
	if err == nil || !strings.Contains(err.Error(), "run 30 logs") {
		t.Fatalf("err %v, want it to name the run", err)
	}
}
