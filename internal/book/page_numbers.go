package book

import (
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

var tocMarkerPattern = regexp.MustCompile(`CMDRPAGE:toc`)

func applyPageNumberOverlay(project *Project, inputPath, outputPath string) error {
	pagination := project.Manifest.Pagination
	if !boolValue(pagination.Enabled, true) {
		return copyPDFFile(inputPath, outputPath)
	}

	pageCount, err := api.PageCountFile(inputPath)
	if err != nil {
		return fmt.Errorf("count PDF pages for page-number overlay: %w", err)
	}

	tocPages, blankPages, err := detectSpecialPDFPages(inputPath)
	if err != nil {
		return err
	}
	chapterPages, err := extractHeadingMarkerPages(inputPath)
	if err != nil {
		return fmt.Errorf("map chapter pages for page-number overlay: %w", err)
	}

	stamps := make(map[int][]*model.Watermark)
	startAt := pagination.StartAt
	if startAt < 1 {
		startAt = 1
	}

	for physicalPage := 1; physicalPage <= pageCount; physicalPage++ {
		if physicalPage == 1 && boolValue(pagination.HideOnTitle, true) {
			continue
		}
		if boolValue(pagination.HideOnTOC, false) && tocPages[physicalPage] {
			continue
		}
		if boolValue(pagination.HideOnChapterStart, false) && pageIsChapterStart(project, physicalPage, chapterPages) {
			continue
		}
		if boolValue(pagination.HideOnBlank, true) && blankPages[physicalPage] {
			continue
		}

		visibleNumber := startAt + physicalPage - 1
		pageStamps := overlayStampsForPage(project, physicalPage, visibleNumber)
		if len(pageStamps) > 0 {
			stamps[physicalPage] = pageStamps
		}
	}

	if len(stamps) == 0 {
		return copyPDFFile(inputPath, outputPath)
	}
	if err := api.AddWatermarksSliceMapFile(inputPath, outputPath, stamps, nil); err != nil {
		return fmt.Errorf("apply page-number overlay: %w", err)
	}
	return nil
}

func overlayStampsForPage(project *Project, physicalPage, visibleNumber int) []*model.Watermark {
	result := make([]*model.Watermark, 0, 2)
	pagination := project.Manifest.Pagination

	if wm := explicitOverlayStamps(project, physicalPage, visibleNumber, "header"); len(wm) > 0 {
		result = append(result, wm...)
	}
	if wm := explicitOverlayStamps(project, physicalPage, visibleNumber, "footer"); len(wm) > 0 {
		result = append(result, wm...)
	}

	if len(result) > 0 {
		return result
	}

	position := pagination.Position
	if physicalPage%2 == 0 && pagination.EvenPosition != "" {
		position = pagination.EvenPosition
	} else if physicalPage%2 == 1 && pagination.OddPosition != "" {
		position = pagination.OddPosition
	}
	if position == "" {
		position = "bottom-center"
	}
	if wm := watermarkForPosition(strconv.Itoa(visibleNumber), position, false, project); wm != nil {
		return []*model.Watermark{wm}
	}
	return nil
}

func explicitOverlayStamps(project *Project, physicalPage, visibleNumber int, kind string) []*model.Watermark {
	var config HeaderFooterConfig
	if kind == "header" {
		config = project.Manifest.Headers
	} else {
		config = project.Manifest.Footers
	}
	if !boolValue(config.Enabled, false) {
		return nil
	}

	var content MarginContentConfig
	if physicalPage%2 == 0 {
		content = config.Even
	} else {
		content = config.Odd
	}

	result := make([]*model.Watermark, 0, 1)
	for positionName, token := range map[string]string{"left": content.Left, "center": content.Center, "right": content.Right} {
		if token != "pageNumber" {
			continue
		}
		boxPosition := "top-" + positionName
		if kind == "footer" {
			boxPosition = "bottom-" + positionName
		}
		if wm := watermarkForPosition(strconv.Itoa(visibleNumber), boxPosition, kind == "footer", project); wm != nil {
			result = append(result, wm)
		}
	}
	return result
}

func watermarkForPosition(text, position string, footer bool, project *Project) *model.Watermark {
	parts := strings.Split(position, "-")
	if len(parts) != 2 {
		return nil
	}

	pos := ""
	if parts[0] == "top" {
		switch parts[1] {
		case "left":
			pos = "tl"
		case "center":
			pos = "tc"
		case "right":
			pos = "tr"
		}
	} else {
		switch parts[1] {
		case "left":
			pos = "bl"
		case "center":
			pos = "bc"
		case "right":
			pos = "br"
		}
	}
	if pos == "" {
		return nil
	}

	dx, dy := 0.0, 0.0
	if footer {
		dy = measureToPoints(project.Manifest.Page.Margins.Bottom, "22mm")
		dy += measureToPoints(project.Manifest.Footers.BottomGap, "2mm")
	} else {
		dy = measureToPoints(project.Manifest.Page.Margins.Top, "22mm")
		dy += measureToPoints(project.Manifest.Headers.TopGap, "2mm")
	}
	if strings.Contains(pos, "l") {
		dx = measureToPoints(project.Manifest.Page.Margins.Left, "25mm")
	} else if strings.Contains(pos, "r") {
		dx = -measureToPoints(project.Manifest.Page.Margins.Right, "18mm")
	} else {
		dx = 0
	}

	desc := fmt.Sprintf("font:Helvetica, points:10, scale:1 abs, pos:%s, off:%.0f %.0f, rot:0", pos, dx, dy)
	wm, err := api.TextWatermark(text, desc, true, false, types.POINTS)
	if err != nil {
		return nil
	}
	return wm
}

func measureToPoints(value, fallback string) float64 {
	value = strings.TrimSpace(value)
	if value == "" {
		value = fallback
	}
	value = strings.TrimSpace(value)
	var unit string
	for _, candidate := range []string{"mm", "cm", "in", "pt", "px"} {
		if strings.HasSuffix(value, candidate) {
			unit = candidate
			value = strings.TrimSpace(strings.TrimSuffix(value, candidate))
			break
		}
	}
	parsed, err := strconv.ParseFloat(value, 64)
	if err != nil {
		return 0
	}
	switch unit {
	case "cm":
		return parsed * 72 / 2.54
	case "in":
		return parsed * 72
	case "pt":
		return parsed
	case "px":
		return parsed * 72 / 96
	default:
		return parsed * 72 / 25.4
	}
}

func detectSpecialPDFPages(pdfPath string) (map[int]bool, map[int]bool, error) {
	tocPages := make(map[int]bool)
	blankPages := make(map[int]bool)
	pdftotext, err := exec.LookPath("pdftotext")
	if err != nil {
		return nil, nil, fmt.Errorf("pdftotext is required for page-number special-page detection: %w", err)
	}
	output, err := exec.Command(pdftotext, "-layout", pdfPath, "-").Output()
	if err != nil {
		return nil, nil, fmt.Errorf("extract PDF text for special-page detection: %w", err)
	}
	for pageNumber, pageText := range strings.Split(string(output), "\f") {
		physicalPage := pageNumber + 1
		trimmed := strings.TrimSpace(pageText)
		if tocMarkerPattern.MatchString(pageText) {
			tocPages[physicalPage] = true
		}
		if trimmed == "" {
			blankPages[physicalPage] = true
		}
	}
	return tocPages, blankPages, nil
}

func pageIsChapterStart(project *Project, physicalPage int, chapterPages map[string]int) bool {
	used := make(map[string]int)
	for _, chapter := range project.Manifest.Source.Chapters {
		chapterID := uniqueHeadingID(slug(chapter.Title), used)
		markerKey := hexMarkerKey(chapterID)
		if chapterPages[markerKey] == physicalPage {
			return true
		}
	}
	return false
}

func hexMarkerKey(value string) string {
	return hex.EncodeToString([]byte(value))
}

func copyPDFFile(inputPath, outputPath string) error {
	data, err := os.ReadFile(inputPath)
	if err != nil {
		return err
	}
	return os.WriteFile(outputPath, data, 0o600)
}
