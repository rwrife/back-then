package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rwrife/back-then/internal/store"
)

func TestDoctorJSONReportsFreshIndex(t *testing.T) {
	root := writeFixture(t)
	db := filepath.Join(t.TempDir(), "index.db")
	if _, err := execute(t, "--db", db, "index", root); err != nil {
		t.Fatal(err)
	}

	out, err := execute(t, "--db", db, "doctor", "--json")
	if err != nil {
		t.Fatalf("doctor: %v", err)
	}
	var report doctorReport
	if err := json.Unmarshal([]byte(out), &report); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, out)
	}
	if report.Files != 3 || report.MissingFiles.Count != 0 || report.StaleFiles.Count != 0 {
		t.Fatalf("unexpected report: %+v", report)
	}
	if report.LastIndexed == "" || report.IndexAge == "unknown" {
		t.Fatalf("index run time missing: %+v", report)
	}
	if report.Coverage.Sessions == 0 || report.Coverage.Earliest == "" || report.Coverage.Latest == "" {
		t.Fatalf("coverage missing: %+v", report.Coverage)
	}
	if report.Verdict != "Index looks fresh." {
		t.Fatalf("verdict = %q", report.Verdict)
	}
}

func TestDoctorDetectsMissingAndStaleFiles(t *testing.T) {
	root := writeFixture(t)
	db := filepath.Join(t.TempDir(), "index.db")
	if _, err := execute(t, "--db", db, "index", root); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(root, "a.txt")); err != nil {
		t.Fatal(err)
	}
	future := time.Now().Add(2 * time.Hour)
	if err := os.Chtimes(filepath.Join(root, "b.txt"), future, future); err != nil {
		t.Fatal(err)
	}

	out, err := execute(t, "--db", db, "doctor", "--json", "--full")
	if err != nil {
		t.Fatalf("doctor --full: %v", err)
	}
	var report doctorReport
	if err := json.Unmarshal([]byte(out), &report); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, out)
	}
	if report.MissingFiles.Count != 1 || report.StaleFiles.Count != 1 {
		t.Fatalf("missing/stale counts = %d/%d, want 1/1", report.MissingFiles.Count, report.StaleFiles.Count)
	}
	if report.MissingFiles.Sampled || report.StaleFiles.Sampled || report.Verdict != "Index may be stale." {
		t.Fatalf("full-check report is inconsistent: %+v", report)
	}
}

func TestDoctorDoesNotCreateMissingIndex(t *testing.T) {
	db := filepath.Join(t.TempDir(), "missing.db")
	if _, err := execute(t, "--db", db, "doctor"); err == nil {
		t.Fatal("doctor should fail when the index does not exist")
	}
	if _, err := os.Stat(db); !os.IsNotExist(err) {
		t.Fatalf("doctor created an index at %q", db)
	}
}

func TestDoctorTableShowsReport(t *testing.T) {
	root := writeFixture(t)
	db := filepath.Join(t.TempDir(), "index.db")
	if _, err := execute(t, "--db", db, "index", root); err != nil {
		t.Fatal(err)
	}
	out, err := execute(t, "--db", db, "doctor")
	if err != nil {
		t.Fatalf("doctor: %v", err)
	}
	for _, want := range []string{"Index age:", "Missing files:", "Stale files:", "Coverage:", "Verdict:", "Suggested action:"} {
		if !strings.Contains(out, want) {
			t.Errorf("doctor output missing %q: %s", want, out)
		}
	}
}

func TestRootHelpListsDoctor(t *testing.T) {
	out, err := execute(t, "--help")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "doctor") {
		t.Fatalf("root help doesn't list doctor: %q", out)
	}
}

func TestFilesForCheckSamplesAcrossIndex(t *testing.T) {
	files := make([]store.FileRecord, 501)
	for i := range files {
		files[i].Path = fmt.Sprintf("file-%03d", i)
	}
	got := filesForCheck(files, false, 200)
	if len(got) != 200 || got[0].Path != files[0].Path || got[len(got)-1].Path != files[len(files)-1].Path {
		t.Fatalf("sample length or boundaries incorrect: len=%d first=%q last=%q", len(got), got[0].Path, got[len(got)-1].Path)
	}
	if len(filesForCheck(files, true, 200)) != len(files) {
		t.Fatal("--full should check all files")
	}
}
