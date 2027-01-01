package book

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

const ManifestName = "book.yaml"

type Manifest struct {
	Title      string             `yaml:"title"`
	Subtitle   string             `yaml:"subtitle,omitempty"`
	Author     string             `yaml:"author,omitempty"`
	Language   string             `yaml:"language,omitempty"`
	Theme      string             `yaml:"theme,omitempty"`
	Styles     []string           `yaml:"styles,omitempty"`
	Format     PageFormat         `yaml:"format,omitempty"`
	Page       PageConfig         `yaml:"page,omitempty"`
	Typography TypographyConfig   `yaml:"typography,omitempty"`
	Layout     LayoutConfig       `yaml:"layout,omitempty"`
	Pagination PaginationConfig   `yaml:"pagination,omitempty"`
	PDF        PDFConfig          `yaml:"pdf,omitempty"`
	TOC        TOCConfig          `yaml:"toc,omitempty"`
	Headers    HeaderFooterConfig `yaml:"headers,omitempty"`
	Footers    HeaderFooterConfig `yaml:"footers,omitempty"`
	Source     Source             `yaml:"source"`
	Output     Output             `yaml:"output,omitempty"`
}

type PageConfig struct {
	Size          string  `yaml:"size,omitempty"`
	Width         string  `yaml:"width,omitempty"`
	Height        string  `yaml:"height,omitempty"`
	Orientation   string  `yaml:"orientation,omitempty"`
	MirrorMargins bool    `yaml:"mirrorMargins,omitempty"`
	Binding       string  `yaml:"binding,omitempty"`
	Margins       Margins `yaml:"margins,omitempty"`
}

type TypographyConfig struct {
	Body     BodyTypography    `yaml:"body,omitempty"`
	Headings HeadingTypography `yaml:"headings,omitempty"`
	Code     CodeTypography    `yaml:"code,omitempty"`
}

type BodyTypography struct {
	Font             string `yaml:"font,omitempty"`
	Size             string `yaml:"size,omitempty"`
	LineHeight       string `yaml:"lineHeight,omitempty"`
	Alignment        string `yaml:"alignment,omitempty"`
	ParagraphSpacing string `yaml:"paragraphSpacing,omitempty"`
	FirstLineIndent  string `yaml:"firstLineIndent,omitempty"`
	Hyphenation      *bool  `yaml:"hyphenation,omitempty"`
}

type HeadingTypography struct {
	Font          string `yaml:"font,omitempty"`
	Size          string `yaml:"size,omitempty"`
	LineHeight    string `yaml:"lineHeight,omitempty"`
	Color         string `yaml:"color,omitempty"`
	SpacingBefore string `yaml:"spacingBefore,omitempty"`
	SpacingAfter  string `yaml:"spacingAfter,omitempty"`
}

type CodeTypography struct {
	Font       string `yaml:"font,omitempty"`
	Size       string `yaml:"size,omitempty"`
	LineHeight string `yaml:"lineHeight,omitempty"`
}

type LayoutConfig struct {
	BreakBeforeChapter   bool `yaml:"breakBeforeChapter,omitempty"`
	KeepHeadingsTogether bool `yaml:"keepHeadingsTogether,omitempty"`
	Widows               int  `yaml:"widows,omitempty"`
	Orphans              int  `yaml:"orphans,omitempty"`
}

type PaginationConfig struct {
	Enabled            *bool  `yaml:"enabled,omitempty"`
	PageNumbers        *bool  `yaml:"pageNumbers,omitempty"`
	StartAt            int    `yaml:"startAt,omitempty"`
	HideOnTitle        *bool  `yaml:"hideOnTitle,omitempty"`
	HideOnTOC          *bool  `yaml:"hideOnTOC,omitempty"`
	HideOnChapterStart *bool  `yaml:"hideOnChapterStart,omitempty"`
	HideOnPartStart    *bool  `yaml:"hideOnPartStart,omitempty"`
	HideOnBlank        *bool  `yaml:"hideOnBlank,omitempty"`
	Position           string `yaml:"position,omitempty"`
	EvenPosition       string `yaml:"evenPosition,omitempty"`
	OddPosition        string `yaml:"oddPosition,omitempty"`
}

type PDFConfig struct {
	PageNumbers *bool `yaml:"pageNumbers,omitempty"`
}

type TOCConfig struct {
	Enabled     *bool `yaml:"enabled,omitempty"`
	Depth       int   `yaml:"depth,omitempty"`
	PageNumbers *bool `yaml:"pageNumbers,omitempty"`
	DotLeader   *bool `yaml:"dotLeader,omitempty"`
}

type HeaderFooterConfig struct {
	Enabled      *bool               `yaml:"enabled,omitempty"`
	TopGap       string              `yaml:"topGap,omitempty"`
	BottomGap    string              `yaml:"bottomGap,omitempty"`
	Even         MarginContentConfig `yaml:"even,omitempty"`
	Odd          MarginContentConfig `yaml:"odd,omitempty"`
	Title        MarginContentConfig `yaml:"title,omitempty"`
	TOC          MarginContentConfig `yaml:"toc,omitempty"`
	ChapterStart MarginContentConfig `yaml:"chapterStart,omitempty"`
	PartStart    MarginContentConfig `yaml:"partStart,omitempty"`
	Blank        MarginContentConfig `yaml:"blank,omitempty"`
}

type MarginContentConfig struct {
	Left   string `yaml:"left,omitempty"`
	Center string `yaml:"center,omitempty"`
	Right  string `yaml:"right,omitempty"`
}

type PageFormat struct {
	PageSize      string  `yaml:"pageSize,omitempty"`
	Orientation   string  `yaml:"orientation,omitempty"`
	MirrorMargins bool    `yaml:"mirrorMargins,omitempty"`
	Margins       Margins `yaml:"margins,omitempty"`
}

type Margins struct {
	Top     string `yaml:"top,omitempty"`
	Bottom  string `yaml:"bottom,omitempty"`
	Inside  string `yaml:"inside,omitempty"`
	Outside string `yaml:"outside,omitempty"`
	Left    string `yaml:"left,omitempty"`
	Right   string `yaml:"right,omitempty"`
}

type Source struct {
	Chapters []Chapter    `yaml:"chapters,omitempty"`
	Parts    []Chapter    `yaml:"parts,omitempty"`
	Items    []SourceNode `yaml:"items,omitempty"`
	Nodes    []SourceNode `yaml:"nodes,omitempty"`
	Root     []SourceNode `yaml:"root,omitempty"`
	Tree     []SourceNode `yaml:"tree,omitempty"`
}

// SourceNode is the recursive source representation. A node is a part, chapter,
// or Markdown file. Kind and Type are aliases to keep the manifest tolerant.
type SourceNode struct {
	Type      string       `yaml:"type,omitempty"`
	Kind      string       `yaml:"kind,omitempty"`
	Title     string       `yaml:"title,omitempty"`
	Number    string       `yaml:"number,omitempty"`
	StartPage *bool        `yaml:"startPage,omitempty"`
	Directory string       `yaml:"directory,omitempty"`
	Files     []string     `yaml:"files,omitempty"`
	File      string       `yaml:"file,omitempty"`
	Path      string       `yaml:"path,omitempty"`
	Sort      string       `yaml:"sort,omitempty"`
	Order     []string     `yaml:"order,omitempty"`
	Children  []SourceNode `yaml:"children,omitempty"`
	Chapters  []Chapter    `yaml:"chapters,omitempty"`
	Parts     []Chapter    `yaml:"parts,omitempty"`
	Items     []SourceNode `yaml:"items,omitempty"`
	Nodes     []SourceNode `yaml:"nodes,omitempty"`
}

// Chapter is a compatibility alias for SourceNode.
type Chapter = SourceNode

// UnmarshalYAML accepts both the existing mapping form and a direct ordered list
// of source nodes under source.
func (source *Source) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind == yaml.SequenceNode {
		if err := node.Decode(&source.Items); err != nil {
			return err
		}
		return nil
	}
	if node.Kind != yaml.MappingNode {
		return errors.New("source must be a mapping or a sequence of source nodes")
	}
	allowed := map[string]bool{"chapters": true, "parts": true, "items": true, "nodes": true, "root": true, "tree": true}
	for i := 0; i < len(node.Content); i += 2 {
		key := node.Content[i].Value
		if !allowed[key] {
			return fmt.Errorf("source: unknown field %q", key)
		}
	}
	type sourcePlain Source
	var plain sourcePlain
	if err := node.Decode(&plain); err != nil {
		return err
	}
	*source = Source(plain)
	return nil
}

type Output struct {
	Directory string `yaml:"directory,omitempty"`
	Filename  string `yaml:"filename,omitempty"`
}

type Project struct {
	Root       string
	Manifest   Manifest
	Files      []MarkdownFile
	ChapterIDs map[int]string
	PartIDs    []string
}

type MarkdownFile struct {
	Path         string
	ChapterTitle string
	ChapterIndex int
}

func LoadProject(root string) (*Project, error) {
	if strings.TrimSpace(root) == "" {
		root = "."
	}
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("resolve book directory: %w", err)
	}
	info, err := os.Stat(absRoot)
	if err != nil {
		return nil, fmt.Errorf("access book directory %q: %w", root, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("book path is not a directory: %s", root)
	}

	manifestPath := filepath.Join(absRoot, ManifestName)
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("book manifest not found: %s (run `cmdr book init` in an existing project or `cmdr book create`)", manifestPath)
		}
		return nil, fmt.Errorf("read book manifest %s: %w", manifestPath, err)
	}
	var manifest Manifest
	decoder := yaml.NewDecoder(strings.NewReader(string(data)))
	decoder.KnownFields(true)
	if err := decoder.Decode(&manifest); err != nil {
		return nil, fmt.Errorf("parse %s: %w", manifestPath, err)
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		if err == nil {
			return nil, fmt.Errorf("parse %s: multiple YAML documents are not supported", manifestPath)
		}
		return nil, fmt.Errorf("parse %s: %w", manifestPath, err)
	}
	if err := validateManifest(&manifest); err != nil {
		return nil, fmt.Errorf("invalid %s: %w", manifestPath, err)
	}
	if _, err := projectPath(absRoot, manifest.Output.Directory); err != nil {
		return nil, fmt.Errorf("invalid output.directory: %w", err)
	}
	if filepath.Base(manifest.Output.Filename) != manifest.Output.Filename || strings.ContainsAny(manifest.Output.Filename, `/\`) {
		return nil, fmt.Errorf("invalid output.filename: must be a filename, not a path: %q", manifest.Output.Filename)
	}
	files, flattenedChapters, err := resolveSourceFiles(absRoot, manifest.Source)
	if err != nil {
		return nil, err
	}
	manifest.Source.Chapters = flattenedChapters
	return &Project{Root: absRoot, Manifest: manifest, Files: files}, nil
}

func validateManifest(manifest *Manifest) error {
	manifest.Title = strings.TrimSpace(manifest.Title)
	if manifest.Title == "" {
		return errors.New("title is required")
	}
	if !sourceHasAnyNode(manifest.Source) {
		return errors.New("source must contain at least one chapter or source node")
	}
	newSourceForms := countSourceForms(manifest.Source)
	if len(manifest.Source.Chapters) > 0 && newSourceForms > 0 {
		return errors.New("source.chapters cannot be combined with recursive source fields; use one source representation")
	}
	if newSourceForms > 1 {
		return errors.New("source must use only one recursive field: parts, items, nodes, root, or tree")
	}
	if manifest.Language == "" {
		manifest.Language = "en-US"
	}
	if len(manifest.Source.Chapters) > 0 {
		for i, chapter := range manifest.Source.Chapters {
			if err := validateLegacyChapter(chapter, fmt.Sprintf("source.chapters[%d]", i)); err != nil {
				return err
			}
		}
	} else {
		var roots []SourceNode
		switch {
		case len(manifest.Source.Parts) > 0:
			roots = append(roots, manifest.Source.Parts...)
		case len(manifest.Source.Items) > 0:
			roots = append(roots, manifest.Source.Items...)
		case len(manifest.Source.Nodes) > 0:
			roots = append(roots, manifest.Source.Nodes...)
		case len(manifest.Source.Root) > 0:
			roots = append(roots, manifest.Source.Root...)
		case len(manifest.Source.Tree) > 0:
			roots = append(roots, manifest.Source.Tree...)
		}
		for i, node := range roots {
			base := fmt.Sprintf("source.items[%d]", i)
			if len(manifest.Source.Parts) > 0 {
				base = fmt.Sprintf("source.parts[%d]", i)
			} else if len(manifest.Source.Nodes) > 0 {
				base = fmt.Sprintf("source.nodes[%d]", i)
			} else if len(manifest.Source.Root) > 0 {
				base = fmt.Sprintf("source.root[%d]", i)
			} else if len(manifest.Source.Tree) > 0 {
				base = fmt.Sprintf("source.tree[%d]", i)
			}
			if err := validateSourceNode(node, base); err != nil {
				return err
			}
		}
	}
	if manifest.Output.Directory == "" {
		manifest.Output.Directory = "output"
	}
	if manifest.Output.Filename == "" {
		manifest.Output.Filename = "book.pdf"
	}
	if !strings.EqualFold(filepath.Ext(manifest.Output.Filename), ".pdf") {
		return fmt.Errorf("output.filename must end with .pdf: %q", manifest.Output.Filename)
	}
	if manifest.Theme == "" {
		manifest.Theme = "technical"
	}
	if err := normalizePublicationConfig(manifest); err != nil {
		return err
	}
	return nil
}

// ValidateProjectPath resolves name relative to root and rejects absolute paths,
// escaped paths, and paths that resolve outside the project through symlinks.
func ValidateProjectPath(root, name string) (string, error) {
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return "", fmt.Errorf("resolve book directory: %w", err)
	}
	return projectPath(absRoot, name)
}

func projectPath(root, name string) (string, error) {
	if strings.TrimSpace(name) == "" {
		return "", errors.New("path must not be empty")
	}
	portableName := strings.ReplaceAll(name, `\`, "/")
	clean := filepath.Clean(filepath.FromSlash(portableName))
	if filepath.IsAbs(clean) || (len(portableName) >= 3 && ((portableName[0] >= 'A' && portableName[0] <= 'Z') || (portableName[0] >= 'a' && portableName[0] <= 'z')) && portableName[1] == ':' && portableName[2] == '/') {
		return "", fmt.Errorf("absolute paths are not allowed: %s", name)
	}
	full := filepath.Join(root, clean)
	rel, err := filepath.Rel(root, full)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("path escapes the book directory: %s", name)
	}
	if err := verifyWithinRoot(root, full); err != nil {
		return "", fmt.Errorf("path %q: %w", name, err)
	}
	return full, nil
}

func verifyWithinRoot(root, path string) error {
	resolvedRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return fmt.Errorf("resolve book directory: %w", err)
	}
	probe := path
	for {
		resolved, resolveErr := filepath.EvalSymlinks(probe)
		if resolveErr == nil {
			if !pathWithin(resolvedRoot, resolved) {
				return errors.New("path resolves outside the book directory through a symbolic link")
			}
			return nil
		}
		if !errors.Is(resolveErr, fs.ErrNotExist) {
			return resolveErr
		}
		parent := filepath.Dir(probe)
		if parent == probe {
			return nil
		}
		probe = parent
	}
}

func pathWithin(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func sourceHasAnyNode(source Source) bool {
	return len(source.Chapters) > 0 || len(source.Parts) > 0 || len(source.Items) > 0 || len(source.Nodes) > 0 || len(source.Root) > 0 || len(source.Tree) > 0
}

func countSourceForms(source Source) int {
	count := 0
	if len(source.Parts) > 0 {
		count++
	}
	if len(source.Items) > 0 {
		count++
	}
	if len(source.Nodes) > 0 {
		count++
	}
	if len(source.Root) > 0 {
		count++
	}
	if len(source.Tree) > 0 {
		count++
	}
	return count
}

func validateLegacyChapter(chapter Chapter, location string) error {
	if strings.TrimSpace(chapter.Title) == "" {
		return fmt.Errorf("%s.title is required", location)
	}
	if chapter.Directory == "" && len(chapter.Files) == 0 {
		return fmt.Errorf("%s must define directory or files", location)
	}
	if chapter.Directory != "" && len(chapter.Files) > 0 {
		return fmt.Errorf("%s cannot define both directory and files", location)
	}
	if chapter.Directory != "" {
		return nil
	}
	for i, name := range chapter.Files {
		if strings.TrimSpace(name) == "" {
			return fmt.Errorf("%s.files[%d] must not be empty", location, i)
		}
	}
	return nil
}

func nodeType(node SourceNode) string {
	kind := strings.ToLower(strings.TrimSpace(node.Type))
	if kind == "" {
		kind = strings.ToLower(strings.TrimSpace(node.Kind))
	}
	if kind != "" {
		return kind
	}
	if node.File != "" || node.Path != "" {
		return "file"
	}
	if len(node.Children) > 0 || len(node.Chapters) > 0 || len(node.Parts) > 0 || len(node.Items) > 0 || len(node.Nodes) > 0 {
		return "part"
	}
	if node.Directory != "" || len(node.Files) > 0 {
		return "chapter"
	}
	return ""
}

func validateSourceNode(node SourceNode, location string) error {
	kind := nodeType(node)
	if kind != "part" && kind != "chapter" && kind != "file" && kind != "markdown" {
		if kind == "" {
			return fmt.Errorf("%s must define type/kind or chapter source fields", location)
		}
		return fmt.Errorf("%s has unsupported type/kind %q (supported: part, chapter, file)", location, kind)
	}

	collections := 0
	if len(node.Children) > 0 {
		collections++
	}
	if len(node.Chapters) > 0 {
		collections++
	}
	if len(node.Parts) > 0 {
		collections++
	}
	if len(node.Items) > 0 {
		collections++
	}
	if len(node.Nodes) > 0 {
		collections++
	}
	if collections > 1 {
		return fmt.Errorf("%s cannot combine children, chapters, parts, items, and nodes; use one ordered child collection", location)
	}
	if kind == "part" {
		if strings.TrimSpace(node.Title) == "" {
			return fmt.Errorf("%s.title is required for a part", location)
		}
		if node.Directory != "" || len(node.Files) > 0 || node.File != "" || node.Path != "" {
			return fmt.Errorf("%s is a part and cannot define directory or Markdown files", location)
		}
		children, childBase := sourceNodeChildren(node)
		if len(children) == 0 {
			return fmt.Errorf("%s must contain at least one child", location)
		}
		for i, child := range children {
			if err := validateSourceNode(child, fmt.Sprintf("%s.%s[%d]", location, childBase, i)); err != nil {
				return err
			}
		}
		return nil
	}

	if kind == "file" || kind == "markdown" {
		if node.File != "" && node.Path != "" {
			return fmt.Errorf("%s cannot define both file and path", location)
		}
		name := node.File
		if name == "" {
			name = node.Path
		}
		if strings.TrimSpace(name) == "" {
			return fmt.Errorf("%s must define file or path", location)
		}
		if collections > 0 || node.Directory != "" || len(node.Files) > 0 {
			return fmt.Errorf("%s is a file node and cannot contain children or chapter sources", location)
		}
		return nil
	}

	if strings.TrimSpace(node.Title) == "" {
		return fmt.Errorf("%s.title is required for a chapter", location)
	}
	if node.Directory != "" && len(node.Files) > 0 {
		return fmt.Errorf("%s cannot define both directory and files", location)
	}
	if node.File != "" || node.Path != "" {
		return fmt.Errorf("%s is a chapter and must use files or directory, not file/path", location)
	}
	if node.Directory == "" && len(node.Files) == 0 {
		return fmt.Errorf("%s must define directory or files", location)
	}
	if node.Directory != "" {
		sortName := strings.ToLower(strings.TrimSpace(node.Sort))
		if sortName != "" && sortName != "natural" && sortName != "lexical" && sortName != "explicit" {
			return fmt.Errorf("%s.sort must be natural, lexical, or explicit", location)
		}
		if sortName == "explicit" && len(node.Order) == 0 {
			return fmt.Errorf("%s.sort=explicit requires a non-empty order list", location)
		}
		if sortName == "" {
			return fmt.Errorf("%s.directory requires explicit sort (natural, lexical, or explicit)", location)
		}
	}
	if len(node.Order) > 0 && node.Directory == "" {
		return fmt.Errorf("%s.order can only be used with directory", location)
	}
	for i, name := range node.Files {
		if strings.TrimSpace(name) == "" {
			return fmt.Errorf("%s.files[%d] must not be empty", location, i)
		}
	}
	children, childBase := sourceNodeChildren(node)
	if len(children) > 0 {
		return fmt.Errorf("%s is a chapter and cannot contain %s", location, childBase)
	}
	return nil
}

func sourceNodeChildren(node SourceNode) ([]SourceNode, string) {
	switch {
	case len(node.Children) > 0:
		return node.Children, "children"
	case len(node.Chapters) > 0:
		children := make([]SourceNode, len(node.Chapters))
		copy(children, node.Chapters)
		return children, "chapters"
	case len(node.Parts) > 0:
		children := make([]SourceNode, len(node.Parts))
		copy(children, node.Parts)
		return children, "parts"
	case len(node.Items) > 0:
		return node.Items, "items"
	case len(node.Nodes) > 0:
		return node.Nodes, "nodes"
	default:
		return nil, "children"
	}
}

func resolveSourceFiles(root string, source Source) ([]MarkdownFile, []Chapter, error) {
	if len(source.Chapters) > 0 {
		files, err := resolveMarkdownFiles(root, source.Chapters)
		return files, source.Chapters, err
	}

	var roots []SourceNode
	switch {
	case len(source.Parts) > 0:
		roots = append(roots, source.Parts...)
	case len(source.Items) > 0:
		roots = append(roots, source.Items...)
	case len(source.Nodes) > 0:
		roots = append(roots, source.Nodes...)
	case len(source.Root) > 0:
		roots = append(roots, source.Root...)
	case len(source.Tree) > 0:
		roots = append(roots, source.Tree...)
	}

	files := make([]MarkdownFile, 0)
	chapters := make([]Chapter, 0)
	seen := make(map[string]string)
	for i, rootNode := range roots {
		location := fmt.Sprintf("source.items[%d]", i)
		if len(source.Parts) > 0 {
			location = fmt.Sprintf("source.parts[%d]", i)
		} else if len(source.Nodes) > 0 {
			location = fmt.Sprintf("source.nodes[%d]", i)
		} else if len(source.Root) > 0 {
			location = fmt.Sprintf("source.root[%d]", i)
		} else if len(source.Tree) > 0 {
			location = fmt.Sprintf("source.tree[%d]", i)
		}
		if err := flattenSourceNode(root, rootNode, location, &files, &chapters, seen); err != nil {
			return nil, nil, err
		}
	}
	if len(files) == 0 {
		return nil, nil, errors.New("book has no Markdown files")
	}
	return files, chapters, nil
}

func flattenSourceNode(root string, node SourceNode, location string, files *[]MarkdownFile, chapters *[]Chapter, seen map[string]string) error {
	kind := nodeType(node)
	if kind == "file" || kind == "markdown" {
		name := node.File
		if name == "" {
			name = node.Path
		}
		chapterTitle := "Document"
		if strings.TrimSpace(node.Title) != "" {
			chapterTitle = strings.TrimSpace(node.Title)
		}
		chapterIndex := len(*chapters)
		*chapters = append(*chapters, Chapter{Kind: "file", Title: chapterTitle, Files: []string{name}})
		return resolveExplicitFiles(root, []string{name}, chapterTitle, chapterIndex, location, files, seen)
	}
	if kind == "part" {
		children, childBase := sourceNodeChildren(node)
		for i, child := range children {
			childLocation := fmt.Sprintf("%s.%s[%d]", location, childBase, i)
			if err := flattenSourceNode(root, child, childLocation, files, chapters, seen); err != nil {
				return err
			}
		}
		return nil
	}

	chapterIndex := len(*chapters)
	chapterTitle := strings.TrimSpace(node.Title)
	chapterCopy := Chapter{Title: chapterTitle, Directory: node.Directory, Files: append([]string(nil), node.Files...), Sort: node.Sort, Order: append([]string(nil), node.Order...)}
	*chapters = append(*chapters, chapterCopy)
	if len(node.Files) > 0 {
		return resolveExplicitFiles(root, node.Files, chapterTitle, chapterIndex, location, files, seen)
	}

	if node.Directory != "" {
		directoryFiles, err := resolveDirectoryFiles(root, node.Directory, node.Sort, node.Order, location)
		if err != nil {
			return err
		}
		for _, name := range directoryFiles {
			path, err := projectPath(root, name)
			if err != nil {
				return fmt.Errorf("%s: %w", location, err)
			}
			if err := appendMarkdownFile(path, name, chapterTitle, chapterIndex, location, files, seen); err != nil {
				return err
			}
		}
	}
	return nil
}

func resolveMarkdownFiles(root string, chapters []Chapter) ([]MarkdownFile, error) {
	files := make([]MarkdownFile, 0)
	seen := make(map[string]string)
	for chapterIndex, chapter := range chapters {
		location := fmt.Sprintf("source.chapters[%d]", chapterIndex)
		if len(chapter.Files) > 0 {
			if err := resolveExplicitFiles(root, chapter.Files, chapter.Title, chapterIndex, location, &files, seen); err != nil {
				return nil, err
			}
			continue
		}
		directoryFiles, err := resolveDirectoryFiles(root, chapter.Directory, "natural", nil, location)
		if err != nil {
			return nil, err
		}
		for _, name := range directoryFiles {
			path, err := projectPath(root, name)
			if err != nil {
				return nil, fmt.Errorf("%s.directory: %w", location, err)
			}
			if err := appendMarkdownFile(path, name, chapter.Title, chapterIndex, location, &files, seen); err != nil {
				return nil, err
			}
		}
	}
	if len(files) == 0 {
		return nil, errors.New("book has no Markdown files")
	}
	return files, nil
}

func resolveExplicitFiles(root string, names []string, chapterTitle string, chapterIndex int, location string, files *[]MarkdownFile, seen map[string]string) error {
	for i, name := range names {
		path, err := projectPath(root, name)
		if err != nil {
			return fmt.Errorf("%s.files[%d] %q: %w", location, i, name, err)
		}
		if err := appendMarkdownFile(path, name, chapterTitle, chapterIndex, fmt.Sprintf("%s.files[%d]", location, i), files, seen); err != nil {
			return err
		}
	}
	return nil
}

func resolveDirectoryFiles(root, directory, sortName string, order []string, location string) ([]string, error) {
	dirPath, err := projectPath(root, directory)
	if err != nil {
		return nil, fmt.Errorf("%s.directory %q: %w", location, directory, err)
	}
	info, err := os.Stat(dirPath)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("%s.directory %q does not exist", location, directory)
		}
		return nil, fmt.Errorf("%s.directory %q: %w", location, directory, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%s.directory %q is not a directory", location, directory)
	}

	if strings.EqualFold(strings.TrimSpace(sortName), "explicit") {
		resolved := make([]string, 0, len(order))
		for i, name := range order {
			candidateRel := name
			candidate, candidateErr := projectPath(root, name)
			if candidateErr == nil {
				if _, statErr := os.Stat(candidate); statErr == nil {
					rel, relErr := filepath.Rel(root, candidate)
					if relErr == nil {
						candidateRel = filepath.ToSlash(rel)
					}
				}
			}
			dirCandidateRel := filepath.ToSlash(filepath.Join(directory, filepath.FromSlash(name)))
			cleanCandidate, cleanErr := projectPath(root, dirCandidateRel)
			if cleanErr == nil {
				if _, statErr := os.Stat(cleanCandidate); statErr == nil {
					candidateRel = dirCandidateRel
				}
			}
			full, err := projectPath(root, candidateRel)
			if err != nil {
				return nil, fmt.Errorf("%s.order[%d] %q: %w", location, i, name, err)
			}
			info, err := os.Stat(full)
			if err != nil {
				if errors.Is(err, fs.ErrNotExist) {
					return nil, fmt.Errorf("%s.order[%d] file %q does not exist", location, i, name)
				}
				return nil, fmt.Errorf("%s.order[%d] file %q: %w", location, i, name, err)
			}
			if info.IsDir() || !strings.EqualFold(filepath.Ext(full), ".md") {
				return nil, fmt.Errorf("%s.order[%d] entry is not a Markdown file: %s", location, i, name)
			}
			resolved = append(resolved, candidateRel)
		}
		return resolved, nil
	}

	chapterFiles := make([]string, 0)
	err = filepath.WalkDir(dirPath, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() || !strings.EqualFold(filepath.Ext(entry.Name()), ".md") {
			return nil
		}
		rel, err := filepath.Rel(dirPath, path)
		if err != nil {
			return err
		}
		chapterFiles = append(chapterFiles, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("%s.directory %q: %w", location, directory, err)
	}
	if len(chapterFiles) == 0 {
		return nil, fmt.Errorf("%s.directory %q has no Markdown files", location, directory)
	}

	switch strings.ToLower(strings.TrimSpace(sortName)) {
	case "lexical":
		sort.Slice(chapterFiles, func(i, j int) bool { return strings.ToLower(chapterFiles[i]) < strings.ToLower(chapterFiles[j]) })
	case "", "natural":
		if err := sortMarkdownNames(chapterFiles); err != nil {
			return nil, fmt.Errorf("%s.directory %q: %w", location, directory, err)
		}
	default:
		return nil, fmt.Errorf("%s.directory %q has unsupported sort %q", location, directory, sortName)
	}

	resolved := make([]string, 0, len(chapterFiles))
	for _, name := range chapterFiles {
		candidate := filepath.Join(dirPath, filepath.FromSlash(name))
		rel, err := filepath.Rel(root, candidate)
		if err != nil {
			return nil, fmt.Errorf("%s.directory %q file %q: %w", location, directory, name, err)
		}
		resolved = append(resolved, filepath.ToSlash(rel))
	}
	return resolved, nil
}

func appendMarkdownFile(path, manifestName, chapterTitle string, chapterIndex int, location string, files *[]MarkdownFile, seen map[string]string) error {
	info, err := os.Stat(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("%s file %q does not exist", location, manifestName)
		}
		return fmt.Errorf("%s file %q: %w", location, manifestName, err)
	}
	if info.IsDir() {
		return fmt.Errorf("%s entry %q is a directory, not a Markdown file", location, manifestName)
	}
	if !strings.EqualFold(filepath.Ext(path), ".md") {
		return fmt.Errorf("%s entry %q is not a Markdown file", location, manifestName)
	}
	canonical := filepath.Clean(path)
	if key, exists := seen[canonical]; exists {
		return fmt.Errorf("duplicate Markdown file %q at %s; first referenced by %s", manifestName, location, key)
	}
	seen[canonical] = location
	*files = append(*files, MarkdownFile{Path: path, ChapterTitle: chapterTitle, ChapterIndex: chapterIndex})
	return nil
}
