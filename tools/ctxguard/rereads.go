package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"syscall"
)

type readStats struct {
	Reads       int   `json:"reads"`
	CrossReads  int   `json:"cross_session_reads"`
	Bytes       int64 `json:"bytes"`
	WithinBytes int64 `json:"within_session_bytes"`
	CrossBytes  int64 `json:"cross_session_bytes"`
}

type fileStats struct {
	Path string `json:"path"`
	readStats
}

type readReport struct {
	Sessions int `json:"sessions"`
	readStats
	Files []fileStats `json:"files"`
}

// Coverage holds sorted, non-overlapping byte intervals. Add returns only the
// number of bytes seen for the first time at this level of aggregation.
type coverage []readRange

func (c *coverage) add(r readRange) int64 {
	ranges := *c
	i := sort.Search(len(ranges), func(i int) bool { return ranges[i].End >= r.Start })
	j := i
	previous := 0
	for j < len(ranges) && ranges[j].Start <= r.End {
		s := ranges[j]
		previous += s.End - s.Start
		r.Start = min(r.Start, s.Start)
		r.End = max(r.End, s.End)
		j++
	}
	*c = slices.Replace(ranges, i, j, r)
	return int64(r.End - r.Start - previous)
}

func summarizeReads(src io.Reader) (readReport, error) {
	type version struct{ path, hash string }
	type history struct {
		all      coverage
		sessions map[string]coverage
	}
	versions := map[version]*history{}
	calls := map[string]bool{}
	sessions := map[string]bool{}
	files := map[string]readStats{}
	dec := json.NewDecoder(src)
	for {
		var ev readEvent
		err := dec.Decode(&ev)
		if err == io.EOF {
			break
		}
		if err != nil {
			return readReport{}, err
		}
		if ev.Call != "" && calls[ev.Call] {
			continue
		}
		calls[ev.Call] = true
		sessions[ev.Session] = true
		for _, r := range ev.Reads {
			k := version{r.Path, r.SHA256}
			h := versions[k]
			if h == nil {
				h = &history{sessions: map[string]coverage{}}
				versions[k] = h
			}
			// Bytes new to this session but already seen globally are
			// exactly the overlap attributable to a different session.
			local := h.sessions[ev.Session]
			fresh := local.add(r)
			h.sessions[ev.Session] = local
			cross := fresh - h.all.add(r)
			size := int64(r.End - r.Start)
			s := files[r.Path]
			s.Reads++
			if cross > 0 {
				s.CrossReads++
			}
			s.Bytes += size
			s.WithinBytes += size - fresh
			s.CrossBytes += cross
			files[r.Path] = s
		}
	}
	report := readReport{Sessions: len(sessions), Files: []fileStats{}}
	for path, s := range files {
		report.Files = append(report.Files, fileStats{path, s})
		report.Reads += s.Reads
		report.CrossReads += s.CrossReads
		report.Bytes += s.Bytes
		report.WithinBytes += s.WithinBytes
		report.CrossBytes += s.CrossBytes
	}
	sort.Slice(report.Files, func(i, j int) bool {
		a, b := report.Files[i], report.Files[j]
		if a.CrossBytes != b.CrossBytes {
			return a.CrossBytes > b.CrossBytes
		}
		if a.Bytes != b.Bytes {
			return a.Bytes > b.Bytes
		}
		return a.Path < b.Path
	})
	return report, nil
}

func repoReads(root string) (readReport, error) {
	path := readLog(root)
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return readReport{Files: []fileStats{}}, nil
	}
	if err != nil {
		return readReport{}, err
	}
	defer f.Close()
	lock, err := os.Open(filepath.Join(filepath.Dir(path), "."+filepath.Base(path)+".lock"))
	if err != nil {
		return readReport{}, err
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_SH); err != nil {
		return readReport{}, err
	}
	return summarizeReads(f)
}

func runRereads(args []string, stdout, stderr io.Writer) int {
	if len(args) > 1 || len(args) == 1 && args[0] != "--json" {
		fmt.Fprintln(stderr, "usage: ctxguard rereads [--json]")
		return 2
	}
	root, _ := ResolveRepoInfo("")
	report, err := repoReads(root)
	if err != nil {
		fmt.Fprintln(stderr, "ctxguard rereads:", err)
		return 1
	}
	if len(args) == 1 {
		if err := json.NewEncoder(stdout).Encode(report); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		return 0
	}
	fmt.Fprintf(stdout, "Verified reads: %d in %d sessions, %d bytes\n", report.Reads, report.Sessions, report.Bytes)
	if report.Bytes == 0 {
		return 0
	}
	fmt.Fprintf(stdout, "Cross-session rereads: %d\nCross-session overlap: %d bytes (%.1f%%)\nWithin-session overlap: %d bytes\n",
		report.CrossReads, report.CrossBytes, 100*float64(report.CrossBytes)/float64(report.Bytes), report.WithinBytes)
	fmt.Fprintln(stdout, "   CROSS (B)    TOTAL (B)  READS        REREADS  FILE")
	for _, row := range report.Files[:min(15, len(report.Files))] {
		fmt.Fprintf(stdout, "%12d %12d %6d %15d  %q\n", row.CrossBytes, row.Bytes, row.Reads, row.CrossReads, row.Path)
	}
	return 0
}
