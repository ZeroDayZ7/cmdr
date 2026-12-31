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
var titleMarkerPattern = regexp.MustCompile(`CMDRPAGE:title`)

type SpecialPages struct {
	Title   map[int]bool
	TOC     map[int]bool
	Part    map[int]bool
	Chapter map[int]bool
	Blank   map[int]bool
}

type SpecialPageKind string

const (
	SpecialPageNormal       SpecialPageKind = "normal"
	SpecialPageTitle        SpecialPageKind = "title"
	SpecialPageTOC          SpecialPageKind = "toc"
	SpecialPagePartStart    SpecialPageKind = "partStart"
	SpecialPageChapterStart SpecialPageKind = "chapterStart"
	SpecialPageBlank        SpecialPageKind = "blank"
)

func applyPageNumberOverlay(project *Project, inputPath, outputPath string) error {
	pagination := project.Manifest.Pagination
	if !boolValue(pagination.Enabled, true) {
		return copyPDFFile(inputPath, outputPath)
	}

	pageCount, err := api.PageCountFile(inputPath)
	if err != nil {
		return fmt.Errorf("count PDF pages for page-number overlay: %w", err)
	}

	specialPages, err := detectSpecialPageMap(project, inputPath)
	if err != nil {
		return err
	}

	stamps := make(map[int][]*model.Watermark)
	startAt := pagination.StartAt
	if startAt < 1 {
		startAt = 1
	}

	for physicalPage := 1; physicalPage <= pageCount; physicalPage++ {
		kind := classifySpecialPage(project, physicalPage, specialPages)
		if pageKindHidden(project, kind) {
			continue
		}

		visibleNumber := startAt + physicalPage - 1
		pageStamps := overlayStampsForSpecialPage(project, physicalPage, visibleNumber, kind)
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

func classifySpecialPage(project *Project, physicalPage int, pages SpecialPages) SpecialPageKind {
	if pages.Title[physicalPage] {
		return SpecialPageTitle
	}
	if pages.Blank[physicalPage] {
		return SpecialPageBlank
	}
	if pages.Part[physicalPage] {
		return SpecialPagePartStart
	}
	if pages.Chapter[physicalPage] {
		return SpecialPageChapterStart
	}
	if pages.TOC[physicalPage] {
		return SpecialPageTOC
	}
	_ = project
	return SpecialPageNormal
}

func pageKindHidden(project *Project, kind SpecialPageKind) bool {
	pagination := project.Manifest.Pagination
	switch kind {
	case SpecialPageTitle:
		return boolValue(pagination.HideOnTitle, true)
	case SpecialPageTOC:
		return boolValue(pagination.HideOnTOC, false)
	case SpecialPageChapterStart:
		return boolValue(pagination.HideOnChapterStart, false)
	case SpecialPagePartStart:
		return boolValue(pagination.HideOnPartStart, false)
	case SpecialPageBlank:
		return boolValue(pagination.HideOnBlank, true)
	default:
		return false
	}
}

func overlayStampsForSpecialPage(project *Project, physicalPage, visibleNumber int, kind SpecialPageKind) []*model.Watermark {
	result := make([]*model.Watermark, 0, 2)
	for _, headerFooterKind := range []string{"header", "footer"} {
		config := project.Manifest.Footers
		if headerFooterKind == "header" {
			config = project.Manifest.Headers
		}
		if !boolValue(config.Enabled, false) {
			continue
		}

		content, found := specialPageContent(config, kind)
		if found {
			result = append(result, pageNumberStamps(project, visibleNumber, headerFooterKind, content)...)
			continue
		}

		var parityContent MarginContentConfig
		if physicalPage%2 == 0 {
			parityContent = config.Even
		} else {
			parityContent = config.Odd
		}
		result = append(result, pageNumberStamps(project, visibleNumber, headerFooterKind, parityContent)...)
	}

	if len(result) > 0 {
		return result
	}

	pagination := project.Manifest.Pagination
	position := pagination.Position
	if physicalPage%2 == 0 && pagination.EvenPosition != "" {
		position = pagination.EvenPosition
	} else if physicalPage%2 == 1 && pagination.OddPosition != "" {
		position = pagination.OddPosition
	}
	if position == "" {
		position = "bottom-center"
	}
	footer := strings.HasPrefix(position, "bottom-")
	if wm := watermarkForPosition(strconv.Itoa(visibleNumber), position, footer, project); wm != nil {
		return []*model.Watermark{wm}
	}
	return nil
}

func specialPageContent(config HeaderFooterConfig, kind SpecialPageKind) (MarginContentConfig, bool) {
	switch kind {
	case SpecialPageTitle:
		return config.Title, config.Title != (MarginContentConfig{})
	case SpecialPageTOC:
		return config.TOC, config.TOC != (MarginContentConfig{})
	case SpecialPageChapterStart:
		return config.ChapterStart, config.ChapterStart != (MarginContentConfig{})
	case SpecialPagePartStart:
		return config.PartStart, config.PartStart != (MarginContentConfig{})
	case SpecialPageBlank:
		return config.Blank, config.Blank != (MarginContentConfig{})
	default:
		return MarginContentConfig{}, false
	}
}

func pageNumberStamps(project *Project, visibleNumber int, kind string, content MarginContentConfig) []*model.Watermark {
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
		dy = footerOffsetPoints(project)
	} else {
		dy = measureToPoints(project.Manifest.Page.Margins.Top, "22mm")
		gap := measureToPoints(project.Manifest.Headers.TopGap, "2mm")
		if gap < measureToPoints("2mm", "2mm") {
			gap = measureToPoints("2mm", "2mm")
		}
		dy += gap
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

func footerOffsetPoints(project *Project) float64 {
	dy := measureToPoints(project.Manifest.Page.Margins.Bottom, "22mm")
	gap := measureToPoints(project.Manifest.Footers.BottomGap, "2mm")
	minimumGap := measureToPoints("2mm", "2mm")
	if gap < minimumGap {
		gap = minimumGap
	}
	return dy + gap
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

func detectSpecialPageMap(project *Project, pdfPath string) (SpecialPages, error) {
	tocPages, blankPages, err := detectSpecialPDFPages(pdfPath)
	if err != nil {
		return SpecialPages{}, err
	}
	chapterPages, err := extractHeadingMarkerPages(pdfPath)
	if err != nil {
		return SpecialPages{}, fmt.Errorf("map chapter pages for page-number overlay: %w", err)
	}

	pageMap := SpecialPages{
		Title: make(map[int]bool), TOC: tocPages, Part: make(map[int]bool), Chapter: make(map[int]bool), Blank: blankPages,
	}
	pdftotext, err := exec.LookPath("pdftotext")
	if err == nil {
		output, runErr := exec.Command(pdftotext, "-layout", pdfPath, "-").Output()
		if runErr == nil {
			for pageNumber, pageText := range strings.Split(string(output), "\f") {
				if titleMarkerPattern.MatchString(pageText) {
					pageMap.Title[pageNumber+1] = true
				}
			}
		}
	}
	if len(pageMap.Title) == 0 {
		pageMap.Title[1] = true
	}
	used := make(map[string]int)
	for chapterIndex, chapter := range project.Manifest.Source.Chapters {
		chapterID := project.ChapterIDs[chapterIndex]
		if chapterID == "" {
			chapterID = uniqueHeadingID(slug(chapter.Title), used)
		}
		markerKey := hexMarkerKey(chapterID)
		if physicalPage := chapterPages[markerKey]; physicalPage > 0 {
			pageMap.Chapter[physicalPage] = true
		}
	}
	for _, physicalPage := range chapterPages {
		if pageIsChapterStart(project, physicalPage, chapterPages) {
			pageMap.Chapter[physicalPage] = true
		}
	}
	for _, partID := range project.PartIDs {
		markerKey := hexMarkerKey(partID)
		if physicalPage := chapterPages[markerKey]; physicalPage > 0 {
			pageMap.Part[physicalPage] = true
		}
	}
	return pageMap, nil
}

func pageIsChapterStart(project *Project, physicalPage int, chapterPages map[string]int) bool {
	used := make(map[string]int)
	for chapterIndex, chapter := range project.Manifest.Source.Chapters {
		chapterID := project.ChapterIDs[chapterIndex]
		if chapterID == "" {
			chapterID = uniqueHeadingID(slug(chapter.Title), used)
		}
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

func applySimplePageNumberOverlay(project *Project, inputPath, outputPath string) error {
	pageCount, err := api.PageCountFile(inputPath)
	if err != nil {
		return fmt.Errorf("count PDF pages for fast page-number overlay: %w", err)
	}
	startAt := project.Manifest.Pagination.StartAt
	if startAt < 1 {
		startAt = 1
	}
	position := project.Manifest.Pagination.Position
	if position == "" {
		position = "bottom-center"
	}
	stamps := make(map[int][]*model.Watermark, pageCount)
	for physicalPage := 1; physicalPage <= pageCount; physicalPage++ {
		pagePosition := position
		if physicalPage%2 == 0 && project.Manifest.Pagination.EvenPosition != "" {
			pagePosition = project.Manifest.Pagination.EvenPosition
		} else if physicalPage%2 == 1 && project.Manifest.Pagination.OddPosition != "" {
			pagePosition = project.Manifest.Pagination.OddPosition
		}
		if wm := watermarkForPosition(strconv.Itoa(startAt+physicalPage-1), pagePosition, strings.HasPrefix(pagePosition, "bottom-"), project); wm != nil {
			stamps[physicalPage] = []*model.Watermark{wm}
		}
	}
	if len(stamps) == 0 {
		return copyPDFFile(inputPath, outputPath)
	}
	if err := api.AddWatermarksSliceMapFile(inputPath, outputPath, stamps, nil); err != nil {
		return fmt.Errorf("apply fast page-number overlay: %w", err)
	}
	return nil
}

func copyPDFFile(inputPath, outputPath string) error {
	data, err := os.ReadFile(inputPath)
	if err != nil {
		return err
	}
	return os.WriteFile(outputPath, data, 0o600)
}
