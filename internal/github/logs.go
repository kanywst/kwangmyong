package github

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

type workflowRun struct {
	ID int64 `json:"id"`
}

// logs reads the logs of the n most recent workflow runs. Runs whose logs
// have expired or were deleted are skipped.
func (s *Scanner) logs(ctx context.Context, fullName string, n int) error {
	base := "/repos/" + fullName + "/actions/runs"
	per := min(n, 100)
	var runs []workflowRun
	next := fmt.Sprintf("%s?per_page=%d", base, per)
	for next != "" && len(runs) < n {
		body, nx, err := s.C.get(ctx, next)
		if err != nil {
			return err
		}
		var page struct {
			Runs []workflowRun `json:"workflow_runs"`
		}
		if err := json.Unmarshal(body, &page); err != nil {
			return fmt.Errorf("%s: %w", base, err)
		}
		if len(page.Runs) == 0 {
			break
		}
		runs = append(runs, page.Runs...)
		next = nx
	}
	if len(runs) > n {
		runs = runs[:n]
	}
	for _, r := range runs {
		// The API answers with a redirect to a short-lived archive URL;
		// net/http drops the Authorization header on the way there.
		body, _, err := s.C.get(ctx, fmt.Sprintf("%s/%d/logs", base, r.ID))
		if isStatus(err, http.StatusNotFound, http.StatusGone) {
			continue
		}
		if err != nil {
			return err
		}
		if len(body) >= maxBody {
			return fmt.Errorf("run %d logs: archive over %d MiB", r.ID, maxBody>>20)
		}
		if err := s.logArchive(fmt.Sprintf("%s run %d", fullName, r.ID), body); err != nil {
			return fmt.Errorf("run %d logs: %w", r.ID, err)
		}
	}
	return nil
}

// logArchive scans a run's log archive. Each job's full log sits at the top
// level (1_build.txt); the folders beside them repeat parts of it, so they
// are read only when there is no top-level log.
func (s *Scanner) logArchive(loc string, body []byte) error {
	zr, err := zip.NewReader(bytes.NewReader(body), int64(len(body)))
	if err != nil {
		return err
	}
	var top, nested []*zip.File
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		if strings.Contains(f.Name, "/") {
			nested = append(nested, f)
		} else {
			top = append(top, f)
		}
	}
	if len(top) == 0 {
		top = nested
	}
	for _, f := range top {
		rc, err := f.Open()
		if err != nil {
			return err
		}
		text, err := io.ReadAll(io.LimitReader(rc, 256<<20))
		_ = rc.Close()
		if err != nil {
			return err
		}
		s.text(loc+" "+f.Name, "actions.log", string(text))
	}
	return nil
}
