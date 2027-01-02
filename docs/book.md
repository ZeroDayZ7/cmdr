# Markdown book publishing

CMDR Book builds one HTML document and, optionally, a PDF from a project manifest. Markdown parsing, ordering, resource validation, themes, and Chromium invocation all live in CMDR. The existing `cmdr assets pdf` image-sequence command is independent and unchanged.

## Create a project

```sh
cmdr book create c-embedded --title "C Embedded" --subtitle "A technical guide" --author "Author Name" --language pl-PL --template technical --dir ./books
cmdr book check ./books/c-embedded
cmdr book preview ./books/c-embedded --open
cmdr book build ./books/c-embedded
```

The starter project contains a manifest, a README, outline-only Markdown examples, editable CSS, asset directories, an output directory, and a `.gitignore`. Choose `--template technical` (default), `academic`, `history`, `classic`, or `modern`; `minimal` remains accepted as a compatibility alias for `modern`. All profile styles and shared base CSS are included so the theme can be switched in `book.yaml`. It intentionally does not generate a fake cover image or impose a fixed chapter structure.

Useful operations:

- `cmdr book create [name]` creates a new project (bare invocation defaults to `my-book`). Options: `--title`, `--subtitle`, `--author`, `--language`, `--template`, and `--dir` (parent directory).
- `cmdr book init [directory]` adds a starter `book.yaml` to an existing project, preserving Markdown locations and existing styles. Review its chapter title/order and change the generated theme/style files if needed.
- `cmdr book check <directory>` validates the manifest, source files, images, and styles without producing a PDF.
- `cmdr book preview <directory> [--output file.html] [--theme name-or-css] [--open]` writes one self-contained HTML preview.
- `cmdr book build <directory> [--output file.pdf] [--force] [--browser path] [--theme name-or-css]` invokes headless Chrome/Chromium.
- `cmdr book info <directory>` displays metadata and source counts.

## Quick single-file PDF export

`cmdr pdf <document.md>` independently renders one Markdown file to PDF through the shared Goldmark and headless Chromium components. It does not load `book.yaml`, create a table of contents, add page numbers, or run the multi-pass Book pipeline. By default it writes a sibling PDF with the same base filename; use `-o` to choose another output path and `--force` to replace an existing PDF.

The quick-export stylesheet is the default. Choose any existing built-in publication profile for an individual export, or provide a CSS file relative to the Markdown file:

```powershell
cmdr pdf notes.md
cmdr pdf notes.md --theme academic
cmdr pdf notes.md --theme styles/custom.css -o output/notes.pdf
cmdr config set quick.theme modern
cmdr config get quick.theme
```

`--theme` overrides `quick.theme` in `<user-home>/.cmdr/quick-config.yaml`. Quick PDF has one configuration file, independent of `book.yaml` and Book's publication profiles. Configure its browser with `quick.browser` in this file; the priority is `--browser`, `quick.browser`, the legacy `book.browser` fallback, `CHROME_BIN`, then automatic discovery.

Relative output paths are resolved from the current working directory. Existing PDF files are not replaced unless `--force` is set. Configure a Quick-specific browser once rather than on every invocation:

```powershell
cmdr config set quick.browser "C:\Program Files\BraveSoftware\Brave-Browser\Application\brave.exe"
cmdr config get quick.browser
```

Previously configured `book.browser` values remain a fallback for Quick PDF. Book builds continue to use their own `book.browser` setting:

```powershell
cmdr config set book.browser "C:\Program Files\BraveSoftware\Brave-Browser\Application\brave.exe"
cmdr config get book.browser
cmdr config path
```

The file is `<user-home>/.cmdr/book-config.yaml` on every supported platform (for example, `C:\Users\Neo\.cmdr\book-config.yaml` on Windows). `cmdr config path` prints the existing CMDR configuration directory. Dotted keys are routed to the owning module file: `book.browser` is stored as the module-local `browser` property, without a redundant `book` mapping. The YAML is:

```yaml
browser: 'C:\Program Files\BraveSoftware\Brave-Browser\Application\brave.exe'
```

Browser priority is `book build --browser`, the user-level `book.browser` module setting, `CHROME_BIN`, then automatic discovery in this order: Google Chrome, Brave, Microsoft Edge, Chromium. A configured path must refer to a regular executable file. If it is invalid, CMDR reports which setting failed and how to correct it rather than silently selecting another browser. When no path is configured, CMDR searches `PATH` and common platform installation locations; install one of the supported browsers if discovery fails. Linux headless execution keeps Chromium sandboxing enabled; CMDR does not disable sandboxing for convenience.

## Manifest

`book.yaml` uses camelCase field names for print options and has this shape:

```yaml
title: "C Embedded"
subtitle: "A technical guide"
author: "Author Name"
language: "pl-PL"
theme: technical
styles:
  - styles/code.css
format:
  pageSize: A4
  orientation: portrait
  mirrorMargins: true
  margins:
    top: 22mm
    bottom: 22mm
    inside: 25mm
    outside: 18mm
source:
  chapters:
    - title: "Introduction"
      directory: chapters/01-introduction
    - title: "Language basics"
      files:
        - chapters/02-basics/01-types.md
        - chapters/02-basics/02-variables.md
output:
  directory: output
  filename: c-embedded.pdf
```

Chapter order is the manifest list order. Files found below each `directory` are naturally sorted; every Markdown basename must start with numeric components (for example, `2.2-types.md`, `2.10-arrays.md`). If filenames cannot establish order, validation fails instead of silently omitting or guessing. Use a `files` list for explicit file order; paths in that list are relative to the project root. A chapter cannot define both `directory` and `files`.

Paths are project-relative, and paths that escape the project (including through symlinks) are rejected for sources and referenced local resources. Markdown image destinations are resolved relative to the Markdown file, then embedded as data URLs in the generated HTML so merged content and temporary PDF rendering preserve images. PNG, JPG/JPEG, SVG, and WebP are accepted. CSS `url(...)` resources are similarly embedded; `@import` is rejected so preview/PDF share one deterministic style document.

## HTML, CSS, and PDF details

- Markdown uses Goldmark with GFM (tables, task lists, strikethrough, autolinks), footnotes, and Chroma syntax highlighting for fenced code.
- The generated HTML contains a title page, chapter headings, and linked headings in a table of contents. Page numbers are deliberately not fabricated; accurate TOC page numbering requires a separate pagination pass and is not implemented yet.
- Theme names resolve to `styles/<name>.css`; CSS file paths can also be provided directly. Additional stylesheets are loaded from `styles` in manifest order. The `--theme` flag overrides the theme stylesheet for that invocation.
- The starter technical stylesheet includes screen and print rules, `@page` size/margins, mirrored inside/outside margins, typographic defaults, page breaks, widow/orphan control, tables, quotes, and code blocks. Edit CSS without rebuilding CMDR. System serif/monospace fonts are used as fallbacks; projects may add licensed font files under `assets/fonts` and reference them from CSS.
- `cmdr book build` passes the HTML to headless Chromium’s print-to-PDF implementation. It does not use the image-only fpdf generator, Pandoc, or LaTeX.

### Mathematics

Both `cmdr pdf` and `cmdr book build` render LaTeX math delimiters with the KaTeX v0.19.8 assets bundled inside CMDR. No project-local installation, Node.js, npm, CDN, or Internet connection is required. Inline math uses `\(...\)` and display math uses `\[...\]`:

```markdown
Energy: \(E = mc^2\).

\[
\begin{aligned}
a^2 + b^2 &= c^2 \\
E &= mc^2
\end{aligned}
\]
```

Math delimiters inside inline code and fenced code blocks remain code. Invalid or unclosed expressions remain visible in the output with their Markdown source and line number; PDF generation also reports a warning. Long display equations can use KaTeX alignment environments such as `aligned`, `split`, and `gathered`; equations that still exceed the available width are reported instead of silently clipped.

## Existing C Embedded project

No content migration is needed. Run `cmdr book init "C:\\Users\\Neo\\Desktop\\WWW\\C" --title "C Embedded"`, then review the generated `book.yaml`, add/adjust chapter titles, and run `cmdr book check` on that directory. Its numbered files under `chapters/` will be assembled in natural numeric order; image links continue to resolve relative to their original Markdown files. The initializer adds default styles only when those files are missing and does not change Markdown or image files.

## Future work

Page-numbered table-of-contents entries, bibliography/citation conventions, figure captions, additional theme presets, and direct VS Code commands can be developed later. The CMDR Tools extension can forward `book` arguments through its existing CLI resolver and process runner; rendering logic should remain in Go.

## Page and typography manifest sections

The new `page` and `typography` sections in the manifest allow for detailed control over the output PDF's layout and text styling. Here is an example configuration:

```yaml
page:
  size: A4
  orientation: portrait
  mirrorMargins: true
  binding: 5mm
  margins:
    top: 22mm
    bottom: 22mm
    inside: 25mm
    outside: 18mm
typography:
  body:
    font: Georgia
    size: 10.5pt
    lineHeight: 1.55
    alignment: justify
    paragraphSpacing: 6pt
    firstLineIndent: 7mm
  headings:
    font: Arial
    size: 20pt
    color: "#176b87"
  code:
    font: "Cascadia Code"
    size: 8.5pt
layout:
  breakBeforeChapter: true
  keepHeadingsTogether: true
  widows: 3
  orphans: 3
pagination:
  enabled: true
  startAt: 1
  hideOnTitle: true
  position: bottom-center
  evenPosition: bottom-left
  oddPosition: bottom-right
toc:
  enabled: true
  depth: 3
  pageNumbers: true
  dotLeader: true
headers:
  enabled: true
  even:
    center: chapterTitle
  odd:
    center: chapterTitle
footers:
  enabled: true
  bottomGap: 2mm
  even:
    left: pageNumber
  odd:
    right: pageNumber
  title:
    center: pageNumber
  toc:
    right: pageNumber
  chapterStart:
    right: pageNumber
  blank:
    center: pageNumber
source:
```

### Compatibility with legacy format

The legacy manifest format used a flat `format` section for page size and margins. The new structure is more flexible and separates concerns:

- `page`: Controls page size, orientation, margins, and binding.
- `typography`: Defines font styles and sizes for body text, headings, and code.
- `layout`: Manages chapter breaks and heading visibility.

Legacy projects using the `format` section continue to work. If `page` is also present, `page` takes precedence; otherwise `format` is normalized into the new page model.

## Build modes and page numbers

Build a book in FULL mode (default) with accurate TOC and visible page numbering:

```sh
cmdr book build . --mode full
# shorthand alias
cmdr build . --mode full
```

Use FAST mode for a one-pass Chromium print without PDF text analysis, TOC page-number discovery, or stability passes:

```sh
cmdr book build . --mode fast
cmdr build . --mode fast
```

FAST remains suitable for regular printing and preserves styles, margins, fonts, images, page breaks, and Polish characters. It may use a simple PDF-page overlay for visible page numbers; FULL is required for hidden heading markers, TOC page-number accuracy, and special-page numbering rules.

Disable all visible page numbering and prevent the pagination pipeline from running:

```yaml
pdf:
  pageNumbers: false
```

The compatibility aliases `pagination.enabled: false` and `pagination.pageNumbers: false` are also accepted. Omitting the setting preserves the existing behavior (page numbers enabled).

## Single Markdown file

Generate a standalone PDF without a manifest or TOC:

```sh
cmdr pdf rozdzial.md
cmdr pdf docs/rozdzial-01.md -o rozdzial-01.pdf
```

The default output is a `.pdf` next to the Markdown file. Standalone generation uses FAST behavior and does not run TOC or heading-page analysis. Local PNG, JPEG, SVG, and WebP images are embedded.

## Table of contents pagination

Accurate table of contents (TOC) pagination requires an additional PDF pass to map heading locations. CMDR performs a discovery PDF pass, maps hidden heading markers to actual PDF pages, rewrites the TOC, and performs a final stability pass. `pdftotext` is used when available to decode Chromium text reliably. Without `pdftotext`, CMDR does not publish an unverified TOC and reports the missing dependency.

## Publication profiles

The `theme` field accepts `technical`, `academic`, `history`, `classic`, or `modern`. `technical` is the default. `minimal` remains a compatibility alias for `modern`. CMDR loads a shared base stylesheet first, then the selected profile, then user stylesheets. Pipeline, pagination, TOC, headers, footers, overlays and PDF integrity remain shared by every profile.

- `technical`: documentation-oriented typography, clear code and table presentation.
- `academic`: formal serif typography, structured headings and restrained rules.
- `history`: narrative serif typography, warm colors and source-oriented quotations.
- `classic`: traditional book typography, centered chapter presentation and formal rules.
- `modern`: sans-serif typography, strong hierarchy and restrained minimalist decoration.

## Standalone PDF image-fit behavior

The `--image-fit` option controls how images are resized to fit the page in standalone PDF exports. It accepts the following values:

- `cover`: Resize the image to cover the entire page, potentially cropping the image.
- `contain`: Resize the image to fit within the page margins, maintaining its aspect ratio.

Examples:

```sh
cmdr pdf cover.md --image-fit cover
cmdr pdf gallery.md --image-fit contain --force
```

## Standalone PDF page margins

Use `--margin` or `-m` with a millimeter value to set equal margins on all four sides:

```sh
cmdr pdf dokument.md -m 10
cmdr pdf dokument.md --margin 15
cmdr pdf dokument.md --margin 0
```

When omitted, existing theme margins remain unchanged. `--image-fit cover` always uses zero margins for full-bleed output, regardless of `--margin`. The accepted range is 0–100 mm.

## External Quick PDF configuration and CSS editing locations

`--theme` overrides persistent standalone theme settings. Quick PDF configuration is stored in `<user-home>/.cmdr/quick-config.yaml`; the default stylesheet is `<user-home>/.cmdr/quick/quick.css`. Editing `quick.css` does not require recompiling or reinstalling CMDR.

```powershell
cmdr config set quick.css.path "quick/custom.css"
cmdr config set quick.theme quick
```

Relative CSS paths are resolved from `<user-home>/.cmdr`. The config is validated when loaded. If a custom `css.path` does not point to a readable regular file, PDF generation stops with a path-specific error; it does not silently substitute another stylesheet. The default `quick/quick.css` is created only when absent and is never overwritten. Explicit `--theme` values take precedence; otherwise `quick.theme` is used, then `quick`.

## PDF Connection

Use `cmdr pdf connection init` to create `connection.yaml` in the current directory. The `conn` spelling remains a compatible alias. The `files` list controls merge order; optional names become the top-level PDF bookmarks:

```yaml
extension: pdf
output: combined.pdf
files:
  - name: Wprowadzenie
    file: "00"
  - name: Dokumentacja techniczna
    file: "01"
  - file: "02"
```

The legacy scalar entries (`- "00"`) remain supported and may be mixed with named entries. If `name` is omitted, the PDF file name is used as the bookmark label. Existing bookmarks in each source PDF remain nested below its document bookmark. Paths and `output` are resolved relative to `connection.yaml`. Merge with `cmdr pdf connection build` or `cmdr pdf connection build --force`. This functionality does not use Chromium or modify `cmdr book`.
