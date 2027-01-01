package book

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/zerodayz7/cmdr/internal/pdfstyle"
)

type CreateOptions struct {
	Name      string
	Title     string
	Subtitle  string
	Author    string
	Language  string
	Template  string
	Directory string
}

func Create(options CreateOptions) (string, error) {
	name := strings.TrimSpace(options.Name)
	if name == "" {
		return "", errors.New("project name is required")
	}
	if filepath.Base(name) != name || name == "." || name == ".." {
		return "", fmt.Errorf("project name must be a single directory name: %q", name)
	}
	parent := options.Directory
	if parent == "" {
		parent = "."
	}
	root := filepath.Join(parent, name)
	if _, err := os.Stat(root); err == nil {
		return "", fmt.Errorf("book project already exists: %s", root)
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("check project path %s: %w", root, err)
	}
	title := strings.TrimSpace(options.Title)
	if title == "" {
		title = strings.ReplaceAll(strings.ReplaceAll(name, "-", " "), "_", " ")
	}
	language := strings.TrimSpace(options.Language)
	if language == "" {
		language = "en-US"
	}
	template := strings.ToLower(strings.TrimSpace(options.Template))
	if template == "" {
		template = "technical"
	}
	if template != "technical" && template != "academic" && template != "history" && template != "classic" && template != "modern" && template != "minimal" {
		return "", fmt.Errorf("unsupported book profile %q (supported: technical, academic, history, classic, modern)", template)
	}
	options.Template = template
	if err := os.MkdirAll(root, 0o755); err != nil {
		return "", fmt.Errorf("create project directory: %w", err)
	}
	created := false
	defer func() {
		if !created {
			_ = os.RemoveAll(root)
		}
	}()

	files := map[string]string{
		"README.md":  readmeTemplate,
		".gitignore": "# Generated artifacts\noutput/*.pdf\noutput/*.html\n",
		"chapters/01-introduction/01-getting-started.md": introductionTemplate,
		"chapters/02-main-content/01-first-topic.md":     topicTemplate,
		"styles/base.css":      pdfstyle.BaseProfileCSS,
		"styles/technical.css": technicalCSSTemplate,
		"styles/academic.css":  pdfstyle.PublicationProfileCSS("academic"),
		"styles/history.css":   pdfstyle.PublicationProfileCSS("history"),
		"styles/classic.css":   pdfstyle.PublicationProfileCSS("classic"),
		"styles/modern.css":    pdfstyle.PublicationProfileCSS("modern"),
		"styles/minimal.css":   minimalCSSTemplate,
		"styles/code.css":      codeCSSTemplate,
		ManifestName:           makeManifest(options, title, language),
	}
	for _, dir := range []string{"assets/images", "assets/diagrams", "assets/fonts", "output"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
			return "", fmt.Errorf("create project directory %s: %w", dir, err)
		}
	}
	for name, content := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return "", fmt.Errorf("create directory for %s: %w", name, err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			return "", fmt.Errorf("write starter file %s: %w", name, err)
		}
	}
	created = true
	return root, nil
}

func InitExisting(root, title string) (string, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return "", fmt.Errorf("resolve project directory: %w", err)
	}
	info, err := os.Stat(abs)
	if err != nil {
		return "", fmt.Errorf("access project directory: %w", err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("project path is not a directory: %s", root)
	}
	manifestPath := filepath.Join(abs, ManifestName)
	if _, err := os.Stat(manifestPath); err == nil {
		return "", fmt.Errorf("book manifest already exists: %s", manifestPath)
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("check manifest path: %w", err)
	}
	chapterDir := "chapters"
	if _, err := os.Stat(filepath.Join(abs, chapterDir)); err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return "", fmt.Errorf("check chapters directory: %w", err)
		}
		chapterDir = "."
	}
	if title == "" {
		title = filepath.Base(abs)
	}
	manifest := renderManifestTemplate(ManifestTemplateOptions{
		Title: title, Language: "pl-PL", Theme: "technical",
		Filename: fileSlug(title) + ".pdf",
		Chapters: []Chapter{{Title: title, Directory: chapterDir}},
	})
	if err := os.WriteFile(manifestPath, []byte(manifest), 0o644); err != nil {
		return "", fmt.Errorf("write book manifest: %w", err)
	}
	styleDir := filepath.Join(abs, "styles")
	if err := os.MkdirAll(styleDir, 0o755); err != nil {
		_ = os.Remove(manifestPath)
		return "", fmt.Errorf("create styles directory: %w", err)
	}
	for name, content := range map[string]string{
		"base.css":      pdfstyle.BaseProfileCSS,
		"technical.css": technicalCSSTemplate,
		"academic.css":  pdfstyle.PublicationProfileCSS("academic"),
		"history.css":   pdfstyle.PublicationProfileCSS("history"),
		"classic.css":   pdfstyle.PublicationProfileCSS("classic"),
		"modern.css":    pdfstyle.PublicationProfileCSS("modern"),
		"minimal.css":   minimalCSSTemplate,
		"code.css":      codeCSSTemplate,
	} {
		path := filepath.Join(styleDir, name)
		if _, err := os.Stat(path); err == nil {
			continue
		} else if !errors.Is(err, os.ErrNotExist) {
			_ = os.Remove(manifestPath)
			return "", fmt.Errorf("check stylesheet %s: %w", name, err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			_ = os.Remove(manifestPath)
			return "", fmt.Errorf("write starter stylesheet %s: %w", name, err)
		}
	}
	return manifestPath, nil
}

type ManifestTemplateOptions struct {
	Title    string
	Subtitle string
	Author   string
	Language string
	Theme    string
	Filename string
	Chapters []Chapter
}

func renderManifestTemplate(options ManifestTemplateOptions) string {
	if options.Language == "" {
		options.Language = "en-US"
	}
	if options.Theme == "" {
		options.Theme = "technical"
	}
	if options.Filename == "" {
		options.Filename = fileSlug(options.Title) + ".pdf"
	}
	var chapters strings.Builder
	for i, chapter := range options.Chapters {
		if i > 0 {
			chapters.WriteByte('\n')
		}
		fmt.Fprintf(&chapters, "    - title: %q\n", chapter.Title)
		if chapter.Directory != "" {
			fmt.Fprintf(&chapters, "      directory: %q\n", filepath.ToSlash(chapter.Directory))
		} else {
			chapters.WriteString("      files:\n")
			for _, name := range chapter.Files {
				fmt.Fprintf(&chapters, "        - %q\n", filepath.ToSlash(name))
			}
		}
	}
	if chapters.Len() == 0 {
		chapters.WriteString("    - title: Introduction\n      directory: \"chapters\"\n")
	}
	return fmt.Sprintf(`# CMDR Book manifest
# All paths below are relative to this project's directory.
# Profile: technical, academic, history, classic, modern
# Compatibility alias: minimal -> modern
# Change theme to use a different publication profile.
title: %q
subtitle: %q
author: %q
language: %q
theme: %q

# Add project-local stylesheets in styles/. code.css is included by default.
styles:
  - styles/code.css

# Page defaults. Remove or change these values to use your own layout.
page:
  size: A4
  orientation: portrait
  mirrorMargins: true
  binding: 0mm
  margins:
    top: 22mm
    bottom: 22mm
    inside: 25mm
    outside: 18mm

# Markdown sources. Directory files are sorted naturally when names start with numbers.
# Alternative: replace directory with an explicit files list.
source:
  chapters:
%s

# Relative output directory and PDF filename.
output:
  directory: output
  filename: %q
`, options.Title, options.Subtitle, options.Author, options.Language, options.Theme, chapters.String(), options.Filename)
}

func fileSlug(value string) string {
	value = slug(strings.TrimSpace(value))
	if value == "" {
		return "book"
	}
	return value
}

const readmeTemplate = `# Your book

This is a starter project for CMDR Book. Edit book.yaml to set book metadata and the chapter order.

## Workflow

1. Write Markdown files in chapters/; numbered filenames are automatically sorted numerically.
2. Run ` + "`cmdr book check .`" + ` to validate sources, images, and styles.
3. Run ` + "`cmdr book preview . --open`" + ` to review the complete HTML.
4. Run ` + "`cmdr book build .`" + ` to create output/your-book.pdf (install Chrome/Chromium first).

Change typography and print layout in styles/base.css or the selected profile stylesheet: technical, academic, history, classic, or modern. Images and fonts can be kept under assets/.
`

const introductionTemplate = `<!-- Replace this starter outline with your own material. -->

# Getting started

<!-- Add an introduction here. This HTML comment is not shown in the rendered book. -->

## Goals

<!-- Describe the goals of this section. -->

## Prerequisites

<!-- List any prerequisites. -->
`

const topicTemplate = `<!-- Starter outline: replace or remove these headings as needed. -->

# First topic

<!-- Write your content here. -->

## Overview

## Example

` + "```c\n/* Add a short, compilable example here. */\nint main(void) {\n    return 0;\n}\n```\n" + `

## Summary

`

const technicalCSSTemplate = `/* Technical book theme. Edit this file to customize screen and print output. */
:root {
  --book-ink: #20252b;
  --book-muted: #68727d;
  --book-accent: #176b87;
  --book-rule: #d8e0e5;
}

* { box-sizing: border-box; }
html { color: var(--book-ink); background: #eef2f4; }
body {
  max-width: 900px;
  margin: 32px auto;
  padding: 64px 78px;
  background: #fff;
  font-family: "Source Serif 4", "Noto Serif", Georgia, serif;
  font-size: 11pt;
  line-height: 1.62;
  text-align: justify;
  hyphens: auto;
}
.title-page {
  min-height: 80vh;
  display: flex;
  flex-direction: column;
  justify-content: center;
  border-bottom: 1px solid var(--book-rule);
  page-break-after: always;
  text-align: left;
}
.title-page h1 { max-width: 15ch; margin: 0; font-size: 38pt; line-height: 1.08; }
.eyebrow { color: var(--book-accent); font: 700 9pt/1.4 sans-serif; letter-spacing: .14em; }
.subtitle { color: var(--book-muted); font-size: 17pt; }
.author { margin-top: 3em; font: 11pt sans-serif; }
.toc { page-break-after: always; text-align: left; }
.toc ul { list-style: none; padding: 0; }
.toc li { margin: .35em 0; }
.toc-level-1 { font-weight: 700; }
.toc-level-3, .toc-level-4, .toc-level-5, .toc-level-6 { margin-left: 1.5em !important; font-size: 10pt; }
.toc a { color: inherit; text-decoration: none; }
.toc-pagination-note { color: var(--book-muted); font: italic 9pt sans-serif; }
.chapter { break-before: page; }
.chapter:first-child { break-before: auto; }
.chapter-title { padding-bottom: .35em; border-bottom: 2px solid var(--book-accent); color: var(--book-accent); font-size: 25pt; text-align: left; }
h1, h2, h3, h4, h5, h6 { break-after: avoid-page; text-align: left; line-height: 1.22; }
h2 { margin-top: 1.8em; }
p, li { orphans: 3; widows: 3; }
pre, blockquote, table, figure, img { break-inside: avoid; }
pre { overflow-wrap: anywhere; white-space: pre-wrap; }
blockquote { margin: 1.4em 0; padding: .2em 1em; border-left: 3px solid var(--book-accent); color: var(--book-muted); }
table { width: 100%; border-collapse: collapse; font-size: 9.5pt; }
th, td { padding: .45em .6em; border: 1px solid var(--book-rule); }
th { background: #f1f5f7; }
img { display: block; max-width: 100%; height: auto; margin: 1.5em auto; }
a { color: var(--book-accent); }
@media screen {
  .chapter { padding-top: 1em; }
}
@media print {
  html { background: #fff; }
  body { max-width: none; margin: 0; padding: 0; font-size: 10.5pt; }
  a { color: inherit; }
}
`

const minimalCSSTemplate = `/* Minimal theme. Customize this file independently from the technical theme. */
html { color: #252525; background: #fff; }
body {
	max-width: 760px;
	margin: 40px auto;
	padding: 48px 64px;
	font-family: "Noto Serif", Georgia, serif;
	font-size: 11pt;
	line-height: 1.7;
	color: #252525;
}
.title-page { min-height: 80vh; display: flex; flex-direction: column; justify-content: center; page-break-after: always; }
.title-page h1 { font-size: 34pt; line-height: 1.1; }
.subtitle, .toc-pagination-note { color: #666; }
.toc { page-break-after: always; }
.toc ul { list-style: none; padding: 0; }
.toc-level-3, .toc-level-4, .toc-level-5, .toc-level-6 { margin-left: 1.5em; }
.chapter { break-before: page; }
.chapter:first-child { break-before: auto; }
.chapter-title { border-bottom: 1px solid #aaa; padding-bottom: .4em; }
h1, h2, h3, h4, h5, h6 { break-after: avoid-page; }
p, li { orphans: 3; widows: 3; }
pre, blockquote, table, img { break-inside: avoid; }
img { display: block; max-width: 100%; height: auto; margin: 1em auto; }
table { width: 100%; border-collapse: collapse; }
th, td { padding: .4em; border: 1px solid #ccc; }
@page { size: A4 portrait; margin: 22mm; }
@media print { body { max-width: none; margin: 0; padding: 0; } }
`

const codeCSSTemplate = `/* Code block defaults. Goldmark preserves the declared language class. */
pre, code, kbd, samp { font-family: "Cascadia Code", "DejaVu Sans Mono", Consolas, monospace; }
code { font-size: .88em; }
pre {
  padding: .9em 1em;
  border: 1px solid #dbe3e8;
  border-radius: 4px;
  background: #f5f7f8;
  color: #20252b;
  font-size: 8.5pt;
  line-height: 1.45;
  text-align: left;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
`

func makeManifest(options CreateOptions, title, language string) string {
	return renderManifestTemplate(ManifestTemplateOptions{
		Title: title, Subtitle: options.Subtitle, Author: options.Author,
		Language: language, Theme: options.Template,
		Chapters: []Chapter{
			{Title: "Introduction", Directory: "chapters/01-introduction"},
			{Title: "Main content", Directory: "chapters/02-main-content"},
		},
	})
}
