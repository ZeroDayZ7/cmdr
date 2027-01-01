package cleanup

import (
	"context"
	"fmt"
)

// Clean rescans after user review, verifies the candidate set is unchanged,
// rechecks target policy for each file, and then deletes candidates by identity.
func (engine *Engine) Clean(ctx context.Context, reviewed ScanReport) (CleanReport, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	cleanReport := CleanReport{ScannedBefore: reviewed, Targets: make([]TargetCleanResult, 0)}
	fresh, err := engine.Scan(ctx)
	if err != nil {
		cleanReport.FinalScan = &fresh
		return cleanReport, err
	}
	cleanReport.FinalScan = &fresh
	if !sameCandidates(reviewed, fresh) {
		return cleanReport, ErrPlanChanged
	}

	for _, targetResult := range fresh.Targets {
		if err := ctx.Err(); err != nil {
			cleanReport.Canceled = true
			return cleanReport, err
		}
		if !targetResult.Cleanable || len(targetResult.candidates) == 0 {
			continue
		}
		result := TargetCleanResult{ID: targetResult.Target.ID}
		for _, candidate := range targetResult.candidates {
			if err := ctx.Err(); err != nil {
				cleanReport.Canceled = true
				cleanReport.Targets = append(cleanReport.Targets, result)
				return cleanReport, err
			}
			if engine.condition == nil {
				result.FailedFiles++
				result.FailedBytes += candidate.Size
				result.Errors = append(result.Errors, "safety condition could not be rechecked")
				continue
			}
			if err := engine.condition(ctx, targetResult.Target); err != nil {
				result.FailedFiles++
				result.FailedBytes += candidate.Size
				result.Errors = append(result.Errors, fmt.Sprintf("%s: %v", candidate.Path, err))
				continue
			}
			if engine.delete == nil {
				result.FailedFiles++
				result.FailedBytes += candidate.Size
				result.Errors = append(result.Errors, ErrWindowsOnly.Error())
				continue
			}
			if err := engine.delete(ctx, targetResult.Target.Path, candidate); err != nil {
				result.FailedFiles++
				result.FailedBytes += candidate.Size
				result.Errors = append(result.Errors, fmt.Sprintf("%s: %v", candidate.Path, err))
				continue
			}
			result.DeletedFiles++
			result.DeletedBytes += candidate.Size
		}
		cleanReport.DeletedFiles += result.DeletedFiles
		cleanReport.DeletedBytes += result.DeletedBytes
		cleanReport.FailedFiles += result.FailedFiles
		cleanReport.FailedBytes += result.FailedBytes
		cleanReport.Targets = append(cleanReport.Targets, result)
	}

	if ctx.Err() == nil {
		final, scanErr := engine.Scan(ctx)
		cleanReport.FinalScan = &final
		if scanErr != nil {
			return cleanReport, scanErr
		}
	}
	return cleanReport, nil
}

func sameCandidates(first, second ScanReport) bool {
	firstSet := candidateSet(first)
	secondSet := candidateSet(second)
	if len(firstSet) != len(secondSet) {
		return false
	}
	for key, identity := range firstSet {
		if other, ok := secondSet[key]; !ok || other != identity {
			return false
		}
	}
	return true
}

func candidateSet(report ScanReport) map[string]FileIdentity {
	result := make(map[string]FileIdentity)
	for _, target := range report.Targets {
		for _, candidate := range target.candidates {
			key := target.Target.ID + "\x00" + candidate.Path
			result[key] = candidate.Identity
		}
	}
	return result
}
