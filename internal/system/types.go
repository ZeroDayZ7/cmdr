package system

import "time"

const SchemaVersion = "1.2"

type EntryType string

const (
	EntryFile         EntryType = "file"
	EntryDirectory    EntryType = "directory"
	EntrySymlink      EntryType = "symlink"
	EntryReparsePoint EntryType = "reparse_point"
	EntryUnknown      EntryType = "unknown"
)

type FileAttributes struct {
	Hidden    *bool `json:"hidden,omitempty"`
	System    *bool `json:"system,omitempty"`
	ReadOnly  *bool `json:"read_only,omitempty"`
	Archive   *bool `json:"archive,omitempty"`
	Temporary *bool `json:"temporary,omitempty"`
}

type Entry struct {
	Path           string          `json:"path"`
	RelativePath   string          `json:"relative_path"`
	Name           string          `json:"name"`
	Type           EntryType       `json:"type"`
	Size           int64           `json:"size"`
	ModifiedAt     *time.Time      `json:"modified_at,omitempty"`
	CreatedAt      *time.Time      `json:"created_at,omitempty"`
	Mode           string          `json:"mode,omitempty"`
	Attributes     *FileAttributes `json:"attributes,omitempty"`
	IsReparsePoint bool            `json:"is_reparse_point"`
	ReparseType    string          `json:"reparse_type,omitempty"`
}

// Finding is reserved for future detector implementations. The Stage 1 scanner
// does not generate findings and never interprets ordinary filesystem entries.
type Finding struct {
	Type       string `json:"type"`
	EntryPath  string `json:"entry_path"`
	Confidence string `json:"confidence"`
	Details    string `json:"details,omitempty"`
}

type ErrorType string

const (
	ErrorRootDirectory ErrorType = "root_directory"
	ErrorReadDirectory ErrorType = "read_directory"
	ErrorMetadata      ErrorType = "metadata"
	ErrorCanceled      ErrorType = "canceled"
)

type ScanError struct {
	Type    ErrorType `json:"type"`
	Path    string    `json:"path"`
	Message string    `json:"message"`
	Details string    `json:"details,omitempty"`
}

type Summary struct {
	DirectoriesScanned int   `json:"directories_scanned"`
	FilesScanned       int   `json:"files_scanned"`
	TotalSize          int64 `json:"total_size"`
	SkippedEntries     int   `json:"skipped_entries"`
	ErrorsCount        int   `json:"errors_count"`
	// pola opisujące ograniczenie listy szczegółowych błędów
	DetailsLimitHit bool `json:"details_limit_hit"`
}

type ScanInfo struct {
	Root       string `json:"root"`
	StartedAt  string `json:"started_at"`
	FinishedAt string `json:"finished_at"`
	Duration   string `json:"duration"`
}
