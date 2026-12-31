package book

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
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
	StartAt            int    `yaml:"startAt,omitempty"`
	HideOnTitle        *bool  `yaml:"hideOnTitle,omitempty"`
	HideOnTOC          *bool  `yaml:"hideOnTOC,omitempty"`
	HideOnChapterStart *bool  `yaml:"hideOnChapterStart,omitempty"`
	HideOnBlank        *bool  `yaml:"hideOnBlank,omitempty"`
	Position           string `yaml:"position,omitempty"`
	EvenPosition       string `yaml:"evenPosition,omitempty"`
	OddPosition        string `yaml:"oddPosition,omitempty"`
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
	Chapters []Chapter `yaml:"chapters"`
}

type Chapter struct {
	Title     string   `yaml:"title"`
	Directory string   `yaml:"directory,omitempty"`
	Files     []string `yaml:"files,omitempty"`
}

type Output struct {
	Directory string `yaml:"directory,omitempty"`
	Filename  string `yaml:"filename,omitempty"`
}

type Project struct {
	Root     string
	Manifest Manifest
	Files    []MarkdownFile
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
	files, err := resolveMarkdownFiles(absRoot, manifest.Source.Chapters)
	if err != nil {
		return nil, err
	}
	return &Project{Root: absRoot, Manifest: manifest, Files: files}, nil
}

func validateManifest(manifest *Manifest) error {
	manifest.Title = strings.TrimSpace(manifest.Title)
	if manifest.Title == "" {
		return errors.New("title is required")
	}
	if len(manifest.Source.Chapters) == 0 {
		return errors.New("source.chapters must contain at least one chapter")
	}
	if manifest.Language == "" {
		manifest.Language = "en-US"
	}
	for i, chapter := range manifest.Source.Chapters {
		if strings.TrimSpace(chapter.Title) == "" {
			return fmt.Errorf("source.chapters[%d].title is required", i)
		}
		if chapter.Directory == "" && len(chapter.Files) == 0 {
			return fmt.Errorf("source.chapters[%d] must define directory or files", i)
		}
		if chapter.Directory != "" && len(chapter.Files) > 0 {
			return fmt.Errorf("source.chapters[%d] cannot define both directory and files", i)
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

func resolveMarkdownFiles(root string, chapters []Chapter) ([]MarkdownFile, error) {
	files := make([]MarkdownFile, 0)
	for chapterIndex, chapter := range chapters {
		if len(chapter.Files) > 0 {
			for _, name := range chapter.Files {
				path, err := projectPath(root, name)
				if err != nil {
					return nil, fmt.Errorf("chapter %q: %w", chapter.Title, err)
				}
				info, err := os.Stat(path)
				if err != nil {
					return nil, fmt.Errorf("chapter %q file %q: %w", chapter.Title, name, err)
				}
				if info.IsDir() || !strings.EqualFold(filepath.Ext(path), ".md") {
					return nil, fmt.Errorf("chapter %q entry is not a Markdown file: %s", chapter.Title, name)
				}
				files = append(files, MarkdownFile{Path: path, ChapterTitle: chapter.Title, ChapterIndex: chapterIndex})
			}
			continue
		}
		directory, err := projectPath(root, chapter.Directory)
		if err != nil {
			return nil, fmt.Errorf("chapter %q: %w", chapter.Title, err)
		}
		chapterFiles := make([]string, 0)
		err = filepath.WalkDir(directory, func(path string, entry os.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if entry.IsDir() || !strings.EqualFold(filepath.Ext(entry.Name()), ".md") {
				return nil
			}
			rel, err := filepath.Rel(directory, path)
			if err != nil {
				return err
			}
			chapterFiles = append(chapterFiles, rel)
			return nil
		})
		if err != nil {
			return nil, fmt.Errorf("chapter %q directory %q: %w", chapter.Title, chapter.Directory, err)
		}
		if len(chapterFiles) == 0 {
			return nil, fmt.Errorf("chapter %q has no Markdown files in %s", chapter.Title, chapter.Directory)
		}
		if err := sortMarkdownNames(chapterFiles); err != nil {
			return nil, fmt.Errorf("chapter %q: %w", chapter.Title, err)
		}
		for _, name := range chapterFiles {
			candidate := filepath.Join(directory, name)
			rel, err := filepath.Rel(root, candidate)
			if err != nil {
				return nil, fmt.Errorf("chapter %q file %q: %w", chapter.Title, name, err)
			}
			path, err := projectPath(root, filepath.ToSlash(rel))
			if err != nil {
				return nil, fmt.Errorf("chapter %q file %q: %w", chapter.Title, name, err)
			}
			files = append(files, MarkdownFile{Path: path, ChapterTitle: chapter.Title, ChapterIndex: chapterIndex})
		}
	}
	if len(files) == 0 {
		return nil, errors.New("book has no Markdown files")
	}
	return files, nil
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
