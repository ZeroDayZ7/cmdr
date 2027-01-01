package cleanup

import (
	"container/heap"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	system "github.com/zerodayz7/cmdr/internal/system"
)

const largestFilesLimit = 10

type scanFunc func(context.Context, system.Options) (system.Result, error)
type identityFunc func(string) (FileIdentity, error)
type conditionFunc func(context.Context, Target) error
type deleteFunc func(context.Context, string, FileCandidate) error

// Engine is the cache scanner and controlled file cleaner. Its default scan
// function is the existing internal/system.Scanner Engine.
type Engine struct {
	Registry Registry
	Now      func() time.Time

	scan      scanFunc
	identity  identityFunc
	condition conditionFunc
	delete    deleteFunc
}

func NewEngine(registry Registry) *Engine {
	return &Engine{
		Registry:  registry,
		Now:       time.Now,
		scan:      system.Scan,
		identity:  captureFileIdentity,
		condition: checkTargetCondition,
		delete:    deleteFileByIdentity,
	}
}

func (engine *Engine) Scan(ctx context.Context) (ScanReport, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if engine.Now == nil {
		engine.Now = time.Now
	}
	if engine.scan == nil {
		engine.scan = system.Scan
	}
	started := engine.Now()
	report := ScanReport{SchemaVersion: ReportSchemaVersion, GeneratedAt: started.UTC()}
	seenPaths := make(map[string]string)

	for _, target := range engine.Registry.Targets() {
		if err := ctx.Err(); err != nil {
			report.Duration = engine.Now().Sub(started)
			return report, err
		}
		key := pathKey(target.Path)
		if key != "" {
			if priorID, exists := seenPaths[key]; exists {
				result := TargetReport{
					Target: target, Status: "duplicate_path", Exists: true,
					EligibilityReason: "same resolved path as " + priorID,
				}
				report.Targets = append(report.Targets, result)
				continue
			}
			seenPaths[key] = target.ID
		}
		result, err := engine.scanTarget(ctx, target)
		report.Targets = append(report.Targets, result)
		if err != nil {
			report.Duration = engine.Now().Sub(started)
			engine.aggregate(&report)
			return report, err
		}
	}

	sort.SliceStable(report.Targets, func(i, j int) bool {
		if report.Targets[i].TotalBytes == report.Targets[j].TotalBytes {
			return report.Targets[i].Target.ID < report.Targets[j].Target.ID
		}
		return report.Targets[i].TotalBytes > report.Targets[j].TotalBytes
	})
	report.Duration = engine.Now().Sub(started)
	engine.aggregate(&report)
	return report, nil
}

func (engine *Engine) scanTarget(ctx context.Context, target Target) (TargetReport, error) {
	started := engine.Now()
	result := TargetReport{Target: target, Status: "unresolved", Errors: make([]system.ScanError, 0)}
	if !target.Available || target.Path == "" {
		result.Target.Available = false
		result.EligibilityReason = "path could not be resolved from the Windows environment"
		result.Duration = engine.Now().Sub(started)
		return result, nil
	}

	info, err := os.Lstat(target.Path)
	if err != nil {
		if os.IsNotExist(err) {
			result.Target.Available = false
			result.Status = "not_found"
			result.EligibilityReason = "location does not exist"
			result.Duration = engine.Now().Sub(started)
			return result, nil
		}
		result.Target.Available = false
		result.Status = "access_error"
		result.Errors = append(result.Errors, system.ScanError{Type: system.ErrorRootDirectory, Path: target.Path, Message: err.Error()})
		result.Duration = engine.Now().Sub(started)
		return result, nil
	}
	result.Exists = true
	result.Target.Available = true
	if info.Mode()&os.ModeSymlink != 0 {
		result.Status = "reparse_point"
		result.Skipped = 1
		result.EligibilityReason = "root is a symbolic link or reparse point; it was not followed"
		result.Duration = engine.Now().Sub(started)
		return result, nil
	}

	if target.singleFile {
		if !info.Mode().IsRegular() {
			result.Status = "invalid_type"
			result.EligibilityReason = "expected a regular file"
			result.Duration = engine.Now().Sub(started)
			return result, nil
		}
		entry := system.EntryFromInfo(filepath.Dir(target.Path), target.Path, info)
		engine.addEntry(ctx, &result, entry)
		result.Status = "scanned"
		result.LargestFiles = []LargestFile{{Path: entry.Path, Size: entry.Size}}
	} else {
		if !info.IsDir() {
			result.Status = "invalid_type"
			result.EligibilityReason = "expected a directory"
			result.Duration = engine.Now().Sub(started)
			return result, nil
		}
		result.Status = "scanned"
		var largest fileHeap
		scanResult, scanErr := engine.scan(ctx, system.Options{
			Root: target.Path,
			OnEntry: func(entry system.Entry) error {
				if entry.Type == system.EntryFile {
					if entry.Size > 0 {
						heap.Push(&largest, LargestFile{Path: entry.Path, Size: entry.Size})
						if largest.Len() > largestFilesLimit {
							heap.Pop(&largest)
						}
					}
				}
				engine.addEntry(ctx, &result, entry)
				return nil
			},
			OnError: func(scanErr system.ScanError) error {
				result.Errors = append(result.Errors, scanErr)
				return nil
			},
			OnSkip: func(_ string, isDirectory bool) error {
				if !isDirectory {
					result.SkippedFiles++
				}
				return nil
			},
		})
		if scanErr != nil {
			result.Status = "scan_error"
			result.Errors = append(result.Errors, system.ScanError{Type: system.ErrorRootDirectory, Path: target.Path, Message: scanErr.Error()})
			if ctx.Err() != nil {
				result.Duration = engine.Now().Sub(started)
				return result, ctx.Err()
			}
		}
		result.Skipped += scanResult.Summary.SkippedEntries
		for i := largest.Len() - 1; i >= 0; i-- {
			result.LargestFiles = append(result.LargestFiles, largest[i])
		}
		sort.Slice(result.LargestFiles, func(i, j int) bool {
			return result.LargestFiles[i].Size > result.LargestFiles[j].Size
		})
	}

	if target.canDelete() {
		if engine.condition == nil {
			result.EligibilityReason = "safety condition could not be evaluated"
		} else if err := engine.condition(ctx, target); err != nil {
			result.EligibilityReason = err.Error()
		} else {
			result.Cleanable = true
			result.EligibilityReason = "only policy-approved regular files older than the target minimum age are eligible"
		}
	} else {
		result.EligibilityReason = "protected or scan-only location"
	}
	if !result.Cleanable {
		result.candidates = nil
		result.EligibleBytes = 0
		result.EligibleFiles = 0
	}
	result.Duration = engine.Now().Sub(started)
	return result, nil
}

func (engine *Engine) addEntry(ctx context.Context, result *TargetReport, entry system.Entry) {
	switch entry.Type {
	case system.EntryFile:
		result.Files++
		result.TotalBytes += entry.Size
	case system.EntryDirectory:
		result.Directories++
	case system.EntrySymlink:
		if !entry.IsReparsePoint {
			result.Skipped++
			result.SkippedFiles++
		}
	case system.EntryUnknown:
		result.Skipped++
		result.SkippedFiles++
	}
	if !result.Target.canDelete() || entry.Type != system.EntryFile || entry.ModifiedAt == nil || !result.Target.allowsFile(entry.RelativePath) {
		return
	}
	if engine.Now().Sub(*entry.ModifiedAt) < result.Target.minimumAge {
		return
	}
	if err := ctx.Err(); err != nil {
		return
	}
	identity, err := engine.identity(entry.Path)
	if err != nil {
		result.Errors = append(result.Errors, system.ScanError{
			Type: system.ErrorMetadata, Path: entry.Path, Message: "cannot capture deletion identity: " + err.Error(),
		})
		return
	}
	if identity.Size != entry.Size || !identity.ModifiedAt.Equal(*entry.ModifiedAt) {
		result.Errors = append(result.Errors, system.ScanError{
			Type: system.ErrorMetadata, Path: entry.Path, Message: "file changed while its scan metadata was being captured",
		})
		return
	}
	result.candidates = append(result.candidates, FileCandidate{
		Path: entry.Path, Relative: entry.RelativePath, Size: entry.Size, Identity: identity,
	})
	result.EligibleFiles++
	result.EligibleBytes += entry.Size
}

func (engine *Engine) aggregate(report *ScanReport) {
	*report = ScanReport{
		SchemaVersion: report.SchemaVersion,
		GeneratedAt:   report.GeneratedAt,
		Duration:      report.Duration,
		Targets:       report.Targets,
	}
	for _, target := range report.Targets {
		report.TotalBytes += target.TotalBytes
		report.EligibleBytes += target.EligibleBytes
		report.Files += target.Files
		report.Directories += target.Directories
		report.Skipped += target.Skipped
		report.SkippedFiles += target.SkippedFiles
		report.Errors += len(target.Errors)
		if target.Target.Safety == SafetyProtected {
			report.ProtectedBytes += target.TotalBytes
		}
	}
}

func pathKey(path string) string {
	if path == "" {
		return ""
	}
	clean := filepath.Clean(path)
	if filepath.Separator == '\\' {
		return strings.ToLower(clean)
	}
	return clean
}

type fileHeap []LargestFile

func (files fileHeap) Len() int           { return len(files) }
func (files fileHeap) Less(i, j int) bool { return files[i].Size < files[j].Size }
func (files fileHeap) Swap(i, j int)      { files[i], files[j] = files[j], files[i] }
func (files *fileHeap) Push(value any)    { *files = append(*files, value.(LargestFile)) }
func (files *fileHeap) Pop() any {
	old := *files
	last := old[len(old)-1]
	*files = old[:len(old)-1]
	return last
}

func (target Target) String() string {
	return fmt.Sprintf("%s %s (%s)", target.ID, target.Name, target.Path)
}
