package book

import (
	"encoding/base64"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

var (
	publicationMeasurePattern = regexp.MustCompile(`^[0-9]+(?:\.[0-9]+)?(?:mm|cm|in|pt|px)$`)
	publicationNumberPattern  = regexp.MustCompile(`^(?:0|[1-9][0-9]*)(?:\.[0-9]+)?$`)
	publicationColorPattern   = regexp.MustCompile(`^#[0-9A-Fa-f]{3,4}$|^#[0-9A-Fa-f]{6}$|^#[0-9A-Fa-f]{8}$`)
)

func normalizePublicationConfig(manifest *Manifest) error {
	if pageConfigIsSet(manifest.Page) {
		// The new page section intentionally takes precedence over legacy format.
	} else if pageFormatIsSet(manifest.Format) {
		manifest.Page = PageConfig{
			Size:          manifest.Format.PageSize,
			Orientation:   manifest.Format.Orientation,
			MirrorMargins: manifest.Format.MirrorMargins,
			Margins:       manifest.Format.Margins,
		}
	}

	if manifest.Page.Size == "" {
		manifest.Page.Size = "A4"
	}
	if manifest.Page.Orientation == "" {
		manifest.Page.Orientation = "portrait"
	}
	manifest.Page.Size = strings.TrimSpace(manifest.Page.Size)
	manifest.Page.Orientation = strings.ToLower(strings.TrimSpace(manifest.Page.Orientation))

	switch strings.ToUpper(manifest.Page.Size) {
	case "A4", "A5", "B5", "LETTER":
		manifest.Page.Size = strings.ToUpper(manifest.Page.Size)
		if manifest.Page.Width != "" || manifest.Page.Height != "" {
			return fmt.Errorf("page.width and page.height must only be used with page.size: custom")
		}
	case "CUSTOM":
		manifest.Page.Size = "custom"
		if manifest.Page.Width == "" || manifest.Page.Height == "" {
			return fmt.Errorf("page.width and page.height are required when page.size is custom")
		}
	default:
		return fmt.Errorf("unsupported page.size %q (supported: A4, A5, B5, Letter, custom)", manifest.Page.Size)
	}
	if manifest.Page.Orientation != "portrait" && manifest.Page.Orientation != "landscape" {
		return fmt.Errorf("unsupported page.orientation %q (supported: portrait, landscape)", manifest.Page.Orientation)
	}

	if err := validatePublicationMeasure("page.width", manifest.Page.Width, false); err != nil {
		return err
	}
	if err := validatePublicationMeasure("page.height", manifest.Page.Height, false); err != nil {
		return err
	}
	if err := validatePublicationMeasure("page.binding", manifest.Page.Binding, false); err != nil {
		return err
	}
	marginFields := []struct {
		name  string
		value *string
	}{
		{"page.margins.top", &manifest.Page.Margins.Top},
		{"page.margins.bottom", &manifest.Page.Margins.Bottom},
		{"page.margins.inside", &manifest.Page.Margins.Inside},
		{"page.margins.outside", &manifest.Page.Margins.Outside},
		{"page.margins.left", &manifest.Page.Margins.Left},
		{"page.margins.right", &manifest.Page.Margins.Right},
	}
	for _, field := range marginFields {
		if err := validatePublicationMeasure(field.name, *field.value, false); err != nil {
			return err
		}
	}

	if err := validateTypography(manifest.Typography); err != nil {
		return err
	}
	if manifest.Layout.Widows < 0 || manifest.Layout.Widows > 10 {
		return fmt.Errorf("layout.widows must be between 0 and 10")
	}
	if manifest.Layout.Orphans < 0 || manifest.Layout.Orphans > 10 {
		return fmt.Errorf("layout.orphans must be between 0 and 10")
	}
	// pdf.pageNumbers is the public PDF-wide setting. pagination.pageNumbers
	// and pagination.enabled remain accepted compatibility aliases.
	if manifest.PDF.PageNumbers != nil {
		manifest.Pagination.Enabled = manifest.PDF.PageNumbers
		manifest.Pagination.PageNumbers = manifest.PDF.PageNumbers
	} else if manifest.Pagination.PageNumbers != nil {
		manifest.Pagination.Enabled = manifest.Pagination.PageNumbers
	}
	if err := normalizePaginationConfig(&manifest.Pagination, &manifest.TOC, &manifest.Headers, &manifest.Footers); err != nil {
		return err
	}
	if !boolValue(manifest.Pagination.Enabled, true) {
		manifest.TOC.PageNumbers = boolPtr(false)
	}

	manifest.Format = PageFormat{
		PageSize:      manifest.Page.Size,
		Orientation:   manifest.Page.Orientation,
		MirrorMargins: manifest.Page.MirrorMargins,
		Margins:       manifest.Page.Margins,
	}
	return nil
}

func pageConfigIsSet(page PageConfig) bool {
	return page.Size != "" || page.Width != "" || page.Height != "" || page.Orientation != "" || page.MirrorMargins || page.Binding != "" || page.Margins != (Margins{})
}

func pageFormatIsSet(format PageFormat) bool {
	return format.PageSize != "" || format.Orientation != "" || format.MirrorMargins || format.Margins != (Margins{})
}

func validatePublicationMeasure(name, value string, required bool) error {
	value = strings.TrimSpace(value)
	if value == "" {
		if required {
			return fmt.Errorf("%s is required", name)
		}
		return nil
	}
	if !publicationMeasurePattern.MatchString(value) {
		return fmt.Errorf("invalid %s %q (use a CSS length such as 22mm)", name, value)
	}
	number := strings.TrimSuffix(strings.TrimSuffix(strings.TrimSuffix(strings.TrimSuffix(strings.TrimSuffix(value, "mm"), "cm"), "in"), "pt"), "px")
	parsed, err := strconv.ParseFloat(number, 64)
	if err != nil || parsed < 0 {
		return fmt.Errorf("invalid %s %q (value must not be negative)", name, value)
	}
	return nil
}

func validateTypography(typography TypographyConfig) error {
	for name, value := range map[string]string{
		"typography.body.size":              typography.Body.Size,
		"typography.headings.size":          typography.Headings.Size,
		"typography.code.size":              typography.Code.Size,
		"typography.body.paragraphSpacing":  typography.Body.ParagraphSpacing,
		"typography.body.firstLineIndent":   typography.Body.FirstLineIndent,
		"typography.headings.spacingBefore": typography.Headings.SpacingBefore,
		"typography.headings.spacingAfter":  typography.Headings.SpacingAfter,
	} {
		if err := validatePublicationMeasure(name, value, false); err != nil {
			return err
		}
	}
	for name, value := range map[string]string{
		"typography.body.lineHeight":     typography.Body.LineHeight,
		"typography.headings.lineHeight": typography.Headings.LineHeight,
		"typography.code.lineHeight":     typography.Code.LineHeight,
	} {
		if value == "" {
			continue
		}
		if !publicationNumberPattern.MatchString(value) && !publicationMeasurePattern.MatchString(value) {
			return fmt.Errorf("invalid %s %q (use a multiplier or CSS length)", name, value)
		}
	}
	if typography.Body.Alignment != "" {
		switch strings.ToLower(typography.Body.Alignment) {
		case "left", "right", "center", "justify":
			typography.Body.Alignment = strings.ToLower(typography.Body.Alignment)
		default:
			return fmt.Errorf("unsupported typography.body.alignment %q", typography.Body.Alignment)
		}
	}
	if typography.Headings.Color != "" && !publicationColorPattern.MatchString(typography.Headings.Color) {
		return fmt.Errorf("invalid typography.headings.color %q (use a hexadecimal color)", typography.Headings.Color)
	}
	for name, font := range map[string]string{
		"typography.body.font":     typography.Body.Font,
		"typography.headings.font": typography.Headings.Font,
		"typography.code.font":     typography.Code.Font,
	} {
		if err := validateFontValue(name, font); err != nil {
			return err
		}
	}
	return nil
}

func validateFontValue(name, font string) error {
	font = strings.TrimSpace(font)
	if font == "" {
		return nil
	}
	if strings.ContainsAny(font, "{};<>") || strings.Contains(font, "\\") && !strings.ContainsAny(font, `/\\`) {
		return fmt.Errorf("invalid %s %q", name, font)
	}
	parsed, err := url.Parse(font)
	if err != nil {
		return fmt.Errorf("invalid %s %q: %w", name, font, err)
	}
	if parsed.Scheme != "" || strings.HasPrefix(font, "//") {
		return fmt.Errorf("external font is not allowed: %s", font)
	}
	return nil
}

func pageRulesForPublication(page PageConfig) (string, error) {
	orientation := strings.ToLower(page.Orientation)
	var size string
	switch strings.ToUpper(page.Size) {
	case "A4":
		size = "A4"
	case "A5":
		size = "A5"
	case "B5":
		size = "B5"
	case "LETTER":
		size = "Letter"
	case "CUSTOM":
		size = page.Width + " " + page.Height
	}
	if size == "" {
		return "", fmt.Errorf("unsupported page size %q", page.Size)
	}

	if err := validatePublicationMeasure("page.width", page.Width, false); err != nil {
		return "", err
	}
	if err := validatePublicationMeasure("page.height", page.Height, false); err != nil {
		return "", err
	}

	get := func(value, fallback string) string {
		if value == "" {
			return fallback
		}
		return value
	}
	top := get(page.Margins.Top, "22mm")
	bottom := get(page.Margins.Bottom, "22mm")
	binding := page.Binding
	if page.MirrorMargins {
		inside := get(page.Margins.Inside, "25mm")
		outside := get(page.Margins.Outside, "18mm")
		inside = addBindingMeasure(inside, binding)
		return fmt.Sprintf("@page { size: %s %s; margin: %s %s %s %s; }\n@page :left { margin-left: %s; margin-right: %s; }\n@page :right { margin-left: %s; margin-right: %s; }\n", size, orientation, top, outside, bottom, inside, outside, inside, inside, outside), nil
	}
	left := get(page.Margins.Left, "25mm")
	right := get(page.Margins.Right, "18mm")
	left = addBindingMeasure(left, binding)
	return fmt.Sprintf("@page { size: %s %s; margin: %s %s %s %s; }\n", size, orientation, top, right, bottom, left), nil
}

func addBindingMeasure(margin, binding string) string {
	if binding == "" {
		return margin
	}
	return fmt.Sprintf("calc(%s + %s)", margin, binding)
}

func generateTypographyCSS(project *Project) (string, error) {
	typography := project.Manifest.Typography
	var rules strings.Builder

	bodyFont, bodyFontFace, err := resolveManifestFont(project.Root, typography.Body.Font, "CMDR Body")
	if err != nil {
		return "", err
	}
	rules.WriteString(bodyFontFace)
	if bodyFont != "" {
		fmt.Fprintf(&rules, "body { font-family: %s; }\n", bodyFont)
	}
	if typography.Body.Size != "" {
		fmt.Fprintf(&rules, "body { font-size: %s; }\n", typography.Body.Size)
	}
	if typography.Body.LineHeight != "" {
		fmt.Fprintf(&rules, "body { line-height: %s; }\n", typography.Body.LineHeight)
	}
	if typography.Body.Alignment != "" {
		fmt.Fprintf(&rules, "body { text-align: %s; }\n", strings.ToLower(typography.Body.Alignment))
	}
	if typography.Body.ParagraphSpacing != "" {
		fmt.Fprintf(&rules, "p { margin-top: 0; margin-bottom: %s; }\n", typography.Body.ParagraphSpacing)
	}
	if typography.Body.FirstLineIndent != "" {
		fmt.Fprintf(&rules, "p { text-indent: %s; }\n", typography.Body.FirstLineIndent)
	}
	if typography.Body.Hyphenation != nil {
		value := "none"
		if *typography.Body.Hyphenation {
			value = "auto"
		}
		fmt.Fprintf(&rules, "body { hyphens: %s; }\n", value)
	}

	headingFont, headingFontFace, err := resolveManifestFont(project.Root, typography.Headings.Font, "CMDR Heading")
	if err != nil {
		return "", err
	}
	rules.WriteString(headingFontFace)
	if headingFont != "" {
		rules.WriteString("h1, h2, h3, h4, h5, h6 { font-family: ")
		rules.WriteString(headingFont)
		rules.WriteString("; }\n")
	}
	if typography.Headings.Size != "" {
		fmt.Fprintf(&rules, "h1, h2, h3, h4, h5, h6 { font-size: %s; }\n", typography.Headings.Size)
	}
	if typography.Headings.LineHeight != "" {
		fmt.Fprintf(&rules, "h1, h2, h3, h4, h5, h6 { line-height: %s; }\n", typography.Headings.LineHeight)
	}
	if typography.Headings.Color != "" {
		fmt.Fprintf(&rules, "h1, h2, h3, h4, h5, h6 { color: %s; }\n", typography.Headings.Color)
	}
	if typography.Headings.SpacingBefore != "" || typography.Headings.SpacingAfter != "" {
		before := typography.Headings.SpacingBefore
		after := typography.Headings.SpacingAfter
		if before != "" {
			fmt.Fprintf(&rules, "h1, h2, h3, h4, h5, h6 { margin-top: %s; }\n", before)
		}
		if after != "" {
			fmt.Fprintf(&rules, "h1, h2, h3, h4, h5, h6 { margin-bottom: %s; }\n", after)
		}
	}

	codeFont, codeFontFace, err := resolveManifestFont(project.Root, typography.Code.Font, "CMDR Code")
	if err != nil {
		return "", err
	}
	rules.WriteString(codeFontFace)
	if codeFont != "" {
		rules.WriteString("pre, code, kbd, samp { font-family: ")
		rules.WriteString(codeFont)
		rules.WriteString("; }\n")
	}
	if typography.Code.Size != "" {
		fmt.Fprintf(&rules, "pre, code, kbd, samp { font-size: %s; }\n", typography.Code.Size)
	}
	if typography.Code.LineHeight != "" {
		fmt.Fprintf(&rules, "pre, code, kbd, samp { line-height: %s; }\n", typography.Code.LineHeight)
	}

	layout := project.Manifest.Layout
	if layout.BreakBeforeChapter {
		rules.WriteString(".chapter { break-before: page; }\n")
	}
	if layout.KeepHeadingsTogether {
		rules.WriteString("h1, h2, h3, h4, h5, h6 { break-after: avoid-page; }\n")
	}
	if layout.Widows > 0 {
		fmt.Fprintf(&rules, "p, li { widows: %d; }\n", layout.Widows)
	}
	if layout.Orphans > 0 {
		fmt.Fprintf(&rules, "p, li { orphans: %d; }\n", layout.Orphans)
	}
	return rules.String(), nil
}

func resolveManifestFont(root, font, alias string) (string, string, error) {
	font = strings.TrimSpace(font)
	if font == "" {
		return "", "", nil
	}
	ext := strings.ToLower(filepath.Ext(font))
	if ext != ".ttf" && ext != ".otf" {
		return cssFontFamily(font), "", nil
	}
	path, err := projectPath(root, font)
	if err != nil {
		return "", "", fmt.Errorf("typography font %q: %w", font, err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", "", fmt.Errorf("read typography font %q: %w", font, err)
	}
	mediaType := "font/ttf"
	if ext == ".otf" {
		mediaType = "font/otf"
	}
	face := fmt.Sprintf("@font-face { font-family: %s; src: url(data:%s;base64,%s) format(%q); font-display: block; }\n", cssFontFamily(alias), mediaType, base64.StdEncoding.EncodeToString(data), ext[1:])
	return cssFontFamily(alias), face, nil
}

func cssFontFamily(font string) string {
	escaped := strings.ReplaceAll(font, "\\", "\\\\")
	escaped = strings.ReplaceAll(escaped, "\"", "\\\"")
	return fmt.Sprintf("%q", escaped)
}

func normalizePaginationConfig(pagination *PaginationConfig, toc *TOCConfig, headers *HeaderFooterConfig, footers *HeaderFooterConfig) error {
	if pagination.Enabled == nil {
		pagination.Enabled = boolPtr(true)
	}
	if pagination.HideOnTitle == nil {
		pagination.HideOnTitle = boolPtr(true)
	}
	if pagination.HideOnTOC == nil {
		pagination.HideOnTOC = boolPtr(false)
	}
	if pagination.HideOnChapterStart == nil {
		pagination.HideOnChapterStart = boolPtr(false)
	}
	if pagination.HideOnPartStart == nil {
		pagination.HideOnPartStart = boolPtr(false)
	}
	if pagination.HideOnBlank == nil {
		pagination.HideOnBlank = boolPtr(true)
	}
	if pagination.StartAt == 0 {
		pagination.StartAt = 1
	}
	if pagination.StartAt < 1 {
		return fmt.Errorf("pagination.startAt must be greater than zero")
	}
	for name, position := range map[string]string{"pagination.position": pagination.Position, "pagination.evenPosition": pagination.EvenPosition, "pagination.oddPosition": pagination.OddPosition} {
		if position != "" && !validMarginPosition(position) {
			return fmt.Errorf("unsupported %s %q", name, position)
		}
	}
	if pagination.Position == "" {
		pagination.Position = "bottom-center"
	}
	if toc.Enabled == nil {
		toc.Enabled = boolPtr(true)
	}
	if toc.Depth == 0 {
		toc.Depth = 3
	}
	if toc.Depth < 1 || toc.Depth > 6 {
		return fmt.Errorf("toc.depth must be between 1 and 6")
	}
	if toc.PageNumbers == nil {
		toc.PageNumbers = boolPtr(true)
	}
	if toc.DotLeader == nil {
		toc.DotLeader = boolPtr(true)
	}
	if headers.Enabled == nil {
		headers.Enabled = boolPtr(false)
	}
	if footers.Enabled == nil {
		footers.Enabled = boolPtr(false)
	}
	for name, config := range map[string]HeaderFooterConfig{"headers": *headers, "footers": *footers} {
		if err := validatePublicationMeasure(name+".topGap", config.TopGap, false); err != nil {
			return err
		}
		if err := validatePublicationMeasure(name+".bottomGap", config.BottomGap, false); err != nil {
			return err
		}
		if config.Enabled != nil && *config.Enabled {
			for sideName, content := range map[string]MarginContentConfig{
				"even": config.Even, "odd": config.Odd,
				"title": config.Title, "toc": config.TOC,
				"chapterStart": config.ChapterStart, "partStart": config.PartStart, "blank": config.Blank,
			} {
				for positionName, value := range map[string]string{"left": content.Left, "center": content.Center, "right": content.Right} {
					if value != "" && !validRunningToken(value) {
						return fmt.Errorf("unsupported %s.%s.%s %q", name, sideName, positionName, value)
					}
				}
			}
		}
	}
	return nil
}

func boolPtr(value bool) *bool {
	return &value
}

func validMarginPosition(position string) bool {
	switch strings.ToLower(position) {
	case "top-left", "top-center", "top-right", "bottom-left", "bottom-center", "bottom-right":
		return true
	default:
		return false
	}
}

func validRunningToken(token string) bool {
	switch strings.TrimSpace(token) {
	case "bookTitle", "chapterTitle", "pageNumber":
		return true
	default:
		return false
	}
}

func generatePaginationCSS(project *Project) (string, error) {
	var rules strings.Builder
	toc := project.Manifest.TOC
	if boolValue(toc.Enabled, true) {
		rules.WriteString(".toc ul { list-style: none; }\n.toc li.toc-node { display: block; }\n.toc .toc-entry { display: flex; align-items: baseline; gap: .5em; min-width: 0; overflow-wrap: anywhere; }\n.toc .toc-entry > a { flex: 1 1 auto; min-width: 0; overflow-wrap: anywhere; }\n.toc li.toc-node > ul { margin: .15em 0 .35em 1.25em; }\n.toc li.toc-kind-part > .toc-entry > a { font-size: 1.08em; font-weight: 700; }\n.toc li.toc-kind-chapter > .toc-entry > a, .toc li.toc-kind-file > .toc-entry > a { font-weight: 650; }\n.toc li.toc-level-2 > .toc-entry { margin-left: 1.25em; }\n.toc li.toc-level-3 > .toc-entry { margin-left: 2.5em; }\n.toc li.toc-level-4 > .toc-entry { margin-left: 3.75em; }\n.toc li.toc-level-5 > .toc-entry { margin-left: 5em; }\n.toc li.toc-level-6 > .toc-entry { margin-left: 6.25em; }\n")
		if boolValue(toc.DotLeader, true) {
			rules.WriteString(".toc .toc-entry > a { border-bottom: 1px dotted currentColor; }\n")
		}
		if boolValue(toc.PageNumbers, true) {
			rules.WriteString(".toc-page-number { margin-left: .5em; min-width: 2.5em; text-align: right; }\n")
		}
	}
	rules.WriteString(".title-page { page: title; }\n.toc { page: toc; }\n.part-start { page: part; break-before: page; break-after: page; min-height: 75vh; display: flex; flex-direction: column; justify-content: center; align-items: center; text-align: center; }\n.part-number { margin: 0 0 1.25em; font-size: .9em; font-weight: 700; letter-spacing: .08em; text-transform: uppercase; }\n.part-start-title { max-width: 18ch; margin: 0; }\n.chapter { page: chapter; }\n.chapter-title { string-set: chapter content(text); }\n.cmdr-page-marker { display: inline; font-size: 1pt; color: transparent; }\n")
	usedChapterIDs := make(map[string]int)
	for chapterIndex, chapter := range project.Manifest.Source.Chapters {
		chapterID := project.ChapterIDs[chapterIndex]
		if chapterID == "" {
			chapterID = uniqueHeadingID(slug(chapter.Title), usedChapterIDs)
		}
		fmt.Fprintf(&rules, ".chapter-%s { page: chapter-%s; }\n", chapterID, chapterID)
		generateChapterHeaderFooterRules(&rules, "header", project.Manifest.Headers, chapter.Title, chapterID)
		generateChapterHeaderFooterRules(&rules, "footer", project.Manifest.Footers, chapter.Title, chapterID)
	}

	pagination := project.Manifest.Pagination

	clearTitle := boolValue(pagination.HideOnTitle, true)
	clearTOC := boolValue(pagination.HideOnTOC, false)
	clearChapterStart := boolValue(pagination.HideOnChapterStart, false)
	clearPartStart := boolValue(pagination.HideOnPartStart, false)
	clearBlank := boolValue(pagination.HideOnBlank, true)
	if clearTitle {
		writeClearMarginBoxes(&rules, "title")
	}
	if clearTOC {
		writeClearMarginBoxes(&rules, "toc")
	}
	if clearChapterStart {
		writeClearChapterStartBoxes(&rules)
	}
	if clearPartStart {
		writeClearMarginBoxes(&rules, "part")
	}
	if clearBlank {
		writeClearBlankBoxes(&rules)
	}

	generateHeaderFooterPageRules(&rules, "header", project.Manifest.Headers, project.Manifest.Title, clearTitle, clearTOC, clearChapterStart, clearPartStart, clearBlank)
	generateHeaderFooterPageRules(&rules, "footer", project.Manifest.Footers, project.Manifest.Title, clearTitle, clearTOC, clearChapterStart, clearPartStart, clearBlank)
	return rules.String(), nil
}

func writeClearMarginBoxes(rules *strings.Builder, pageName string) {
	fmt.Fprintf(rules, "@page %s { ", pageName)
	for _, box := range []string{"top-left", "top-center", "top-right", "bottom-left", "bottom-center", "bottom-right"} {
		fmt.Fprintf(rules, "@%s { content: none; } ", box)
	}
	rules.WriteString("}\n")
}

func writeClearChapterStartBoxes(rules *strings.Builder) {
	rules.WriteString("@page chapter:first { ")
	for _, box := range []string{"top-left", "top-center", "top-right", "bottom-left", "bottom-center", "bottom-right"} {
		fmt.Fprintf(rules, "@%s { content: none; } ", box)
	}
	rules.WriteString("}\n")
}

func writeClearBlankBoxes(rules *strings.Builder) {
	rules.WriteString("@page :blank { ")
	for _, box := range []string{"top-left", "top-center", "top-right", "bottom-left", "bottom-center", "bottom-right"} {
		fmt.Fprintf(rules, "@%s { content: none; } ", box)
	}
	rules.WriteString("}\n")
}

func generateHeaderFooterPageRules(rules *strings.Builder, kind string, config HeaderFooterConfig, bookTitle string, clearTitle, clearTOC, clearChapterStart, clearPartStart, clearBlank bool) {
	if !boolValue(config.Enabled, false) {
		return
	}
	generateMarginContentRules(rules, kind, ":left", config.Even, config, bookTitle)
	generateMarginContentRules(rules, kind, ":right", config.Odd, config, bookTitle)
	generateNamedMarginContentRules(rules, kind, "title", config.Title, config, bookTitle, clearTitle, clearTOC, clearChapterStart, clearPartStart, clearBlank)
	generateNamedMarginContentRules(rules, kind, "toc", config.TOC, config, bookTitle, clearTitle, clearTOC, clearChapterStart, clearPartStart, clearBlank)
	generateNamedMarginContentRules(rules, kind, "chapter", config.ChapterStart, config, bookTitle, clearTitle, clearTOC, clearChapterStart, clearPartStart, clearBlank)
	generateNamedMarginContentRules(rules, kind, "part", config.PartStart, config, bookTitle, clearTitle, clearTOC, clearChapterStart, clearPartStart, clearBlank)
	generateNamedMarginContentRules(rules, kind, "blank", config.Blank, config, bookTitle, clearTitle, clearTOC, clearChapterStart, clearPartStart, clearBlank)
}

func generateMarginContentRules(rules *strings.Builder, kind, pageSide string, content MarginContentConfig, config HeaderFooterConfig, bookTitle string) {
	fmt.Fprintf(rules, "@page%s { ", pageSide)
	writeMarginContent(rules, kind, content, config, bookTitle)
	rules.WriteString("}\n")
}

func generateNamedMarginContentRules(rules *strings.Builder, kind, pageName string, content MarginContentConfig, config HeaderFooterConfig, bookTitle string, clearTitle, clearTOC, clearChapterStart, clearPartStart, clearBlank bool) {
	if content == (MarginContentConfig{}) {
		return
	}
	switch pageName {
	case "title":
		if clearTitle {
			return
		}
	case "toc":
		if clearTOC {
			return
		}
	case "chapter":
		if clearChapterStart {
			return
		}
	case "part":
		if clearPartStart {
			return
		}
	case "blank":
		if clearBlank {
			return
		}
	}
	selector := pageName
	switch pageName {
	case "chapter":
		selector = "chapter:first"
	case "blank":
		selector = ":blank"
	}
	fmt.Fprintf(rules, "@page %s { ", selector)
	writeMarginContent(rules, kind, content, config, bookTitle)
	rules.WriteString("}\n")
}

func writeMarginContent(rules *strings.Builder, kind string, content MarginContentConfig, config HeaderFooterConfig, bookTitle string) {
	for positionName, token := range map[string]string{"left": content.Left, "center": content.Center, "right": content.Right} {
		if token == "" {
			continue
		}
		box := "top-" + positionName
		gap := config.TopGap
		if kind == "footer" {
			box = "bottom-" + positionName
			gap = config.BottomGap
		}
		if gap == "" {
			gap = "2mm"
		}
		fmt.Fprintf(rules, "@%s { content: %s; padding-%s: %s; } ", box, runningTokenCSS(token, bookTitle), strings.Split(box, "-")[0], gap)
	}
}

func runningTokenCSS(token, title string) string {
	switch strings.TrimSpace(token) {
	case "bookTitle":
		return cssStringLiteral(title)
	case "chapterTitle":
		return "string(chapter)"
	case "pageNumber":
		return "none"
	default:
		return "none"
	}
}

func cssStringLiteral(value string) string {
	escaped := strings.ReplaceAll(value, "\\", "\\\\")
	escaped = strings.ReplaceAll(escaped, "\"", "\\\"")
	return fmt.Sprintf("%q", escaped)
}

func generateChapterHeaderFooterRules(rules *strings.Builder, kind string, config HeaderFooterConfig, chapterTitle, chapterID string) {
	if !boolValue(config.Enabled, false) {
		return
	}
	for sideName, content := range map[string]MarginContentConfig{"left": config.Even, "right": config.Odd} {
		for positionName, token := range map[string]string{"left": content.Left, "center": content.Center, "right": content.Right} {
			if token != "chapterTitle" {
				continue
			}
			box := "top-" + positionName
			gap := config.TopGap
			if kind == "footer" {
				box = "bottom-" + positionName
				gap = config.BottomGap
			}
			if gap == "" {
				gap = "2mm"
			}
			fmt.Fprintf(rules, "@page chapter-%s:%s { @%s { content: %s; padding-%s: %s; } }\n", chapterID, sideName, box, cssStringLiteral(chapterTitle), strings.Split(box, "-")[0], gap)
		}
	}
}
