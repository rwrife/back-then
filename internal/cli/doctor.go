package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"time"

	"github.com/spf13/cobra"

	"github.com/rwrife/back-then/internal/config"
	"github.com/rwrife/back-then/internal/render"
	"github.com/rwrife/back-then/internal/sessions"
	"github.com/rwrife/back-then/internal/store"
)

const doctorSampleSize = 200

type doctorCheck struct {
	Checked          int     `json:"checked"`
	Count            int     `json:"count"`
	EstimatedPercent float64 `json:"estimated_percent"`
	Sampled          bool    `json:"sampled"`
}

type doctorCoverage struct {
	Earliest string `json:"earliest,omitempty"`
	Latest   string `json:"latest,omitempty"`
	Sessions int    `json:"sessions"`
}

type doctorReport struct {
	LastIndexed     string         `json:"last_indexed,omitempty"`
	IndexAge        string         `json:"index_age"`
	Files           int            `json:"files"`
	TotalSizeBytes  int64          `json:"total_size_bytes"`
	MissingFiles    doctorCheck    `json:"missing_files"`
	StaleFiles      doctorCheck    `json:"stale_files"`
	Coverage        doctorCoverage `json:"coverage"`
	Verdict         string         `json:"verdict"`
	SuggestedAction string         `json:"suggested_action"`
}

func newDoctorCmd(dbPath *string, cfg config.Config) *cobra.Command {
	var asJSON bool
	var full bool

	cmd := &cobra.Command{
		Use:   "doctor",
		Short: "Check index health and freshness without changing it",
		Long: `Inspect index age, coverage, missing files, and files changed since
they were indexed. By default, missing/stale checks inspect a deterministic
sample of at most 200 files; use --full to check every indexed path. This
command is read-only.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			path, err := resolveReadOnlyDBPath(*dbPath, cfg.DB)
			if err != nil {
				return fmt.Errorf("resolve index path: %w", err)
			}
			st, err := store.OpenReadOnly(path)
			if err != nil {
				return err
			}
			defer st.Close()

			stats, err := st.Stats(0)
			if err != nil {
				return err
			}
			files, err := st.AllFiles()
			if err != nil {
				return err
			}
			lastIndexed, err := st.LastIndexRun()
			if err != nil {
				return err
			}
			report, err := buildDoctorReport(stats, files, lastIndexed, full, effectiveGap(cfg, sessions.DefaultGap))
			if err != nil {
				return err
			}

			out := cmd.OutOrStdout()
			if asJSON {
				enc := json.NewEncoder(out)
				enc.SetIndent("", "  ")
				return enc.Encode(report)
			}
			return printDoctorReport(out, report)
		},
	}

	cmd.Flags().BoolVar(&asJSON, "json", false, "emit machine-readable JSON")
	cmd.Flags().BoolVar(&full, "full", false, "check every indexed path instead of sampling")
	return cmd
}

func buildDoctorReport(stats store.Stats, files []store.FileRecord, lastIndexed time.Time, full bool, gap time.Duration) (doctorReport, error) {
	report := doctorReport{
		Files:          stats.Files,
		TotalSizeBytes: stats.TotalSize,
	}
	if !lastIndexed.IsZero() {
		report.LastIndexed = lastIndexed.Format(time.RFC3339)
		age := time.Since(lastIndexed)
		if age < 0 {
			age = 0
		}
		report.IndexAge = age.Round(time.Second).String()
	} else {
		report.IndexAge = "unknown"
	}

	checkFiles := filesForCheck(files, full, doctorSampleSize)
	report.MissingFiles = doctorCheck{Checked: len(checkFiles), Sampled: !full && len(checkFiles) < len(files)}
	report.StaleFiles = doctorCheck{Checked: len(checkFiles), Sampled: !full && len(checkFiles) < len(files)}
	for _, file := range checkFiles {
		info, err := os.Stat(file.Path)
		if os.IsNotExist(err) {
			report.MissingFiles.Count++
			continue
		}
		if err != nil {
			return doctorReport{}, fmt.Errorf("inspect indexed path %q: %w", file.Path, err)
		}
		if !file.ModTime.IsZero() && info.ModTime().After(file.ModTime) {
			report.StaleFiles.Count++
		}
	}
	report.MissingFiles.EstimatedPercent = estimatePercent(report.MissingFiles.Count, report.MissingFiles.Checked)
	report.StaleFiles.EstimatedPercent = estimatePercent(report.StaleFiles.Count, report.StaleFiles.Checked)

	if len(files) > 0 {
		report.Coverage.Earliest = files[0].EffectiveTime().Format(time.RFC3339)
		report.Coverage.Latest = files[len(files)-1].EffectiveTime().Format(time.RFC3339)
		report.Coverage.Sessions = len(sessions.Cluster(files, sessions.Options{Gap: gap, FolderAware: true}))
	}

	switch {
	case lastIndexed.IsZero():
		report.Verdict = "Index run time is unknown."
		report.SuggestedAction = "Run `back-then index <path>` to record a fresh index run."
	case stats.Files == 0:
		report.Verdict = "Index is empty."
		report.SuggestedAction = "Run `back-then index <path>` to populate it."
	case report.MissingFiles.Count > 0 || report.StaleFiles.Count > 0 || time.Since(lastIndexed) > 30*24*time.Hour:
		report.Verdict = "Index may be stale."
		report.SuggestedAction = "Run `back-then index` on your configured roots; inspect missing paths before pruning the index."
	default:
		report.Verdict = "Index looks fresh."
		report.SuggestedAction = "No action needed."
	}
	return report, nil
}

func filesForCheck(files []store.FileRecord, full bool, limit int) []store.FileRecord {
	if full || len(files) <= limit {
		return files
	}
	if limit <= 0 {
		return nil
	}
	if limit == 1 {
		return []store.FileRecord{files[len(files)/2]}
	}
	sample := make([]store.FileRecord, limit)
	for i := range sample {
		index := i * (len(files) - 1) / (limit - 1)
		sample[i] = files[index]
	}
	return sample
}

func estimatePercent(count, checked int) float64 {
	if checked == 0 {
		return 0
	}
	return math.Round(float64(count)*1000/float64(checked)) / 10
}

func printDoctorReport(out io.Writer, report doctorReport) error {
	lastIndexed := "never"
	if report.LastIndexed != "" {
		lastIndexed = report.LastIndexed
	}
	rows := []struct{ label, value string }{
		{"Index age", report.IndexAge + " (last indexed " + lastIndexed + ")"},
		{"Files", fmt.Sprintf("%d (%s)", report.Files, render.Bytes(report.TotalSizeBytes))},
		{"Missing files", formatCheck(report.MissingFiles)},
		{"Stale files", formatCheck(report.StaleFiles)},
	}
	if report.Coverage.Earliest != "" {
		rows = append(rows, struct{ label, value string }{
			"Coverage", fmt.Sprintf("%s to %s; %d sessions", report.Coverage.Earliest, report.Coverage.Latest, report.Coverage.Sessions),
		})
	}
	for _, row := range rows {
		if _, err := fmt.Fprintf(out, "%s: %s\n", row.label, row.value); err != nil {
			return err
		}
	}
	if _, err := fmt.Fprintf(out, "Verdict: %s\nSuggested action: %s\n", report.Verdict, report.SuggestedAction); err != nil {
		return err
	}
	return nil
}

func formatCheck(check doctorCheck) string {
	mode := "all"
	if check.Sampled {
		mode = "sample"
	}
	return fmt.Sprintf("%d of %d checked (%s, estimated %.1f%%)", check.Count, check.Checked, mode, check.EstimatedPercent)
}
