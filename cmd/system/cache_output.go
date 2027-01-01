package system

import (
	"fmt"
	"io"
	"time"

	"github.com/zerodayz7/cmdr/internal/system/cleanup"
)

func writeCacheReport(writer io.Writer, report cleanup.ScanReport) error {
	if _, err := fmt.Fprintln(writer, "CMDR WINDOWS CLEANER"); err != nil {
		return err
	}
	if _, err := fmt.Fprintln(writer, "=============================================================="); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(writer, "%-5s %-12s %-10s %-8s %-8s %s\n", "ID", "SAFETY", "SIZE", "FILES", "DIRS", "LOCATION"); err != nil {
		return err
	}
	if _, err := fmt.Fprintln(writer, "--------------------------------------------------------------"); err != nil {
		return err
	}
	for _, target := range report.Targets {
		if _, err := fmt.Fprintf(writer, "%-5s %-12s %-10s %-8d %-8d %s\n", target.Target.ID, target.Target.Safety, humanSize(target.TotalBytes), target.Files, target.Directories, target.Target.Path); err != nil {
			return err
		}
		if _, err := fmt.Fprintf(writer, "      %-12s status=%s eligible=%d/%s skipped=%d skipped_files=%d errors=%d", "", target.Status, target.EligibleFiles, humanSize(target.EligibleBytes), target.Skipped, target.SkippedFiles, len(target.Errors)); err != nil {
			return err
		}
		if target.EligibilityReason != "" {
			if _, err := fmt.Fprintf(writer, " | %s", target.EligibilityReason); err != nil {
				return err
			}
		}
		if target.Target.CleanupPolicy != "" {
			if _, err := fmt.Fprintf(writer, " | policy: %s", target.Target.CleanupPolicy); err != nil {
				return err
			}
		}
		if _, err := fmt.Fprintln(writer); err != nil {
			return err
		}
		for i, scanErr := range target.Errors {
			if i >= 3 {
				if _, err := fmt.Fprintf(writer, "      ... %d additional errors omitted\n", len(target.Errors)-i); err != nil {
					return err
				}
				break
			}
			if _, err := fmt.Fprintf(writer, "      ERROR %s: %s\n", scanErr.Path, scanErr.Message); err != nil {
				return err
			}
		}
		for i, largest := range target.LargestFiles {
			if i >= 3 {
				break
			}
			if _, err := fmt.Fprintf(writer, "      largest: %s  %s\n", humanSize(largest.Size), largest.Path); err != nil {
				return err
			}
		}
	}
	if _, err := fmt.Fprintln(writer, "--------------------------------------------------------------"); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(writer, "TOTAL DETECTED:       %s\n", humanSize(report.TotalBytes)); err != nil {
		return err
	}
	var safeBytes, conditionalBytes int64
	for _, target := range report.Targets {
		if !target.Cleanable {
			continue
		}
		switch target.Target.Safety {
		case cleanup.SafetySafe:
			safeBytes += target.EligibleBytes
		case cleanup.SafetyConditional:
			conditionalBytes += target.EligibleBytes
		}
	}
	if _, err := fmt.Fprintf(writer, "SAFE TO CLEAN:       %s\n", humanSize(safeBytes)); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(writer, "CONDITIONAL:         %s\n", humanSize(conditionalBytes)); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(writer, "PROTECTED:           %s\n", humanSize(report.ProtectedBytes)); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(writer, "ELIGIBLE FILES:      %d\n", eligibleFiles(report)); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(writer, "FILES / DIRECTORIES: %d / %d\n", report.Files, report.Directories); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(writer, "SKIPPED FILES:       %d\n", report.SkippedFiles); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(writer, "ACCESS/SCAN ERRORS:  %d\n", report.Errors); err != nil {
		return err
	}
	_, err := fmt.Fprintf(writer, "Scan completed in %s\n", report.Duration.Round(time.Millisecond))
	return err
}

func humanSize(size int64) string {
	if size < 0 {
		return "0 B"
	}
	value := float64(size)
	units := []string{"B", "KB", "MB", "GB", "TB"}
	unit := 0
	for value >= 1024 && unit < len(units)-1 {
		value /= 1024
		unit++
	}
	if unit == 0 {
		return fmt.Sprintf("%d %s", size, units[unit])
	}
	return fmt.Sprintf("%.2f %s", value, units[unit])
}

func eligibleFiles(report cleanup.ScanReport) int {
	total := 0
	for _, target := range report.Targets {
		total += target.EligibleFiles
	}
	return total
}

func writeCleanReport(writer io.Writer, report cleanup.CleanReport) error {
	if _, err := fmt.Fprintf(writer, "\nCLEANUP RESULT\nDeleted files: %d (%s)\nFailed files: %d (%s)\n",
		report.DeletedFiles, humanSize(report.DeletedBytes), report.FailedFiles, humanSize(report.FailedBytes)); err != nil {
		return err
	}
	for _, target := range report.Targets {
		for _, message := range target.Errors {
			if _, err := fmt.Fprintf(writer, "[%s] %s\n", target.ID, message); err != nil {
				return err
			}
		}
	}
	if report.FinalScan != nil {
		if _, err := fmt.Fprintln(writer, "\nFINAL SCAN"); err != nil {
			return err
		}
		return writeCacheReport(writer, *report.FinalScan)
	}
	return nil
}
