package cleanup

import (
	"errors"
	"time"

	system "github.com/zerodayz7/cmdr/internal/system"
)

const ReportSchemaVersion = "1.0"

var (
	ErrWindowsOnly = errors.New("windows cache cleanup is supported only on Windows")
	ErrPlanChanged = errors.New("cache contents changed after confirmation; no files were deleted")
)

type LargestFile struct {
	Path string `json:"path"`
	Size int64  `json:"size_bytes"`
}

// FileIdentity binds a deletion candidate to the file observed by the fresh scan.
type FileIdentity struct {
	VolumeSerial uint32    `json:"-"`
	FileIndex    uint64    `json:"-"`
	Size         int64     `json:"-"`
	ModifiedAt   time.Time `json:"-"`
}

type FileCandidate struct {
	Path     string       `json:"-"`
	Relative string       `json:"-"`
	Size     int64        `json:"-"`
	Identity FileIdentity `json:"-"`
}

type TargetReport struct {
	Target            Target             `json:"target"`
	Status            string             `json:"status"`
	Exists            bool               `json:"exists"`
	Files             int                `json:"files"`
	Directories       int                `json:"directories"`
	Skipped           int                `json:"skipped"`
	SkippedFiles      int                `json:"skipped_files"`
	TotalBytes        int64              `json:"total_bytes"`
	EligibleFiles     int                `json:"eligible_files"`
	EligibleBytes     int64              `json:"eligible_bytes"`
	Cleanable         bool               `json:"cleanable"`
	EligibilityReason string             `json:"eligibility_reason,omitempty"`
	Errors            []system.ScanError `json:"errors"`
	LargestFiles      []LargestFile      `json:"largest_files,omitempty"`
	Duration          time.Duration      `json:"duration_ns"`
	candidates        []FileCandidate
}

type ScanReport struct {
	SchemaVersion  string         `json:"schema_version"`
	GeneratedAt    time.Time      `json:"generated_at"`
	Duration       time.Duration  `json:"duration_ns"`
	Targets        []TargetReport `json:"targets"`
	TotalBytes     int64          `json:"total_bytes"`
	EligibleBytes  int64          `json:"eligible_bytes"`
	ProtectedBytes int64          `json:"protected_bytes"`
	Files          int            `json:"files"`
	Directories    int            `json:"directories"`
	Skipped        int            `json:"skipped"`
	SkippedFiles   int            `json:"skipped_files"`
	Errors         int            `json:"errors"`
}

type TargetCleanResult struct {
	ID           string   `json:"id"`
	DeletedFiles int      `json:"deleted_files"`
	DeletedBytes int64    `json:"deleted_bytes"`
	FailedFiles  int      `json:"failed_files"`
	FailedBytes  int64    `json:"failed_bytes"`
	Errors       []string `json:"errors,omitempty"`
}

type CleanReport struct {
	ScannedBefore ScanReport          `json:"scanned_before"`
	FinalScan     *ScanReport         `json:"final_scan,omitempty"`
	Targets       []TargetCleanResult `json:"targets"`
	DeletedFiles  int                 `json:"deleted_files"`
	DeletedBytes  int64               `json:"deleted_bytes"`
	FailedFiles   int                 `json:"failed_files"`
	FailedBytes   int64               `json:"failed_bytes"`
	Canceled      bool                `json:"canceled"`
}
