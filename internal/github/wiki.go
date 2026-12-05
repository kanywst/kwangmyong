package github

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"strings"

	"github.com/kanywst/kwangmyong/internal/scan"
)

// webURL derives the web host from the REST base:
// https://api.github.com -> https://github.com,
// https://api.acme.ghe.com -> https://acme.ghe.com,
// https://ghe.example/api/v3 -> https://ghe.example.
func (c *Client) webURL() string {
	if b, ok := strings.CutSuffix(c.Base, "/api/v3"); ok {
		return b
	}
	u, err := url.Parse(c.Base)
	if err != nil {
		return c.Base
	}
	if h, ok := strings.CutPrefix(u.Host, "api."); ok && (h == "github.com" || strings.HasSuffix(h, ".ghe.com")) {
		u.Host = h
	}
	return u.String()
}

// errNoWiki is a wiki that is turned on but has no pages yet: GitHub
// answers a clone of it with "repository not found".
var errNoWiki = errors.New("no wiki")

// wiki clones the repository's wiki and scans it the way `scan --history`
// scans a local repository: pages, page names, commit metadata and every
// blob still reachable.
func (s *Scanner) wiki(ctx context.Context, fullName string) error {
	dir, err := os.MkdirTemp("", "kwangmyong-wiki-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	if err := s.C.cloneWiki(ctx, fullName, dir); err != nil {
		return err
	}
	fs, err := scan.Run(s.M, scan.Options{Root: dir, Tree: true, Meta: true, History: true})
	if err != nil {
		return fmt.Errorf("wiki: %w", err)
	}
	loc := fullName + ".wiki "
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, f := range fs {
		switch f.Surface {
		case scan.SurfaceCommit, scan.SurfaceTag:
			f.Location = loc + f.Surface + " " + f.Location
			f.Field = "wiki." + f.Field
		default:
			f.Location = loc + f.Location
			f.Field = "wiki." + f.Surface
		}
		f.Surface = Surface
		s.out = append(s.out, f)
	}
	return nil
}

// dropEnv is what the clone must not inherit: askpass helpers would prompt,
// and inherited GIT_CONFIG_* entries would clash with ours.
func dropEnv(k string) bool {
	switch k {
	case "GIT_ASKPASS", "SSH_ASKPASS", "GIT_CONFIG_COUNT", "GIT_CONFIG_PARAMETERS":
		return true
	}
	return strings.HasPrefix(k, "GIT_CONFIG_KEY_") || strings.HasPrefix(k, "GIT_CONFIG_VALUE_")
}

// repoNotFound is how a git server answers a clone of a repository that
// does not exist (git's own line is read with LC_ALL=C).
var repoNotFound = regexp.MustCompile(`(?mi)^(?:remote: )?repository not found\.?$|^fatal: repository '.*' not found$`)

func (c *Client) cloneWiki(ctx context.Context, fullName, dir string) error {
	web := c.webURL()
	u := web + "/" + fullName + ".wiki.git"
	cmd := exec.CommandContext(ctx, "git", "clone", "--quiet", "--", u, dir)
	// The token goes in through the environment, not argv, and only to
	// the host it belongs to: redirects are not followed, since git would
	// send the header on to wherever it was sent. No prompt, no credential
	// helper, no LFS download.
	cfg := [][2]string{{"credential.helper", ""}, {"http.followRedirects", "false"}}
	if c.token != "" {
		basic := base64.StdEncoding.EncodeToString([]byte("x-access-token:" + c.token))
		cfg = append(cfg, [2]string{"http." + web + "/.extraHeader", "Authorization: Basic " + basic})
	}
	var env []string
	for _, kv := range os.Environ() {
		if k, _, _ := strings.Cut(kv, "="); !dropEnv(k) {
			env = append(env, kv)
		}
	}
	env = append(env, "GIT_TERMINAL_PROMPT=0", "GIT_LFS_SKIP_SMUDGE=1", "LC_ALL=C", fmt.Sprintf("GIT_CONFIG_COUNT=%d", len(cfg)))
	for i, kv := range cfg {
		env = append(env, fmt.Sprintf("GIT_CONFIG_KEY_%d=%s", i, kv[0]), fmt.Sprintf("GIT_CONFIG_VALUE_%d=%s", i, kv[1]))
	}
	cmd.Env = env
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return errors.New("scanning wikis needs git on PATH; --wikis=false skips them")
		}
		msg := strings.TrimSpace(stderr.String())
		if repoNotFound.MatchString(msg) {
			return errNoWiki
		}
		return fmt.Errorf("git clone %s: %w: %s", redactURL(u), err, msg)
	}
	return nil
}
