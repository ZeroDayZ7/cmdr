package book

import "strings"

var publicationProfiles = map[string]string{
	"technical": "technical",
	"academic":  "academic",
	"history":   "history",
	"classic":   "classic",
	"modern":    "modern",
	"minimal":   "modern",
}

func normalizePublicationProfile(name string) string {
	name = strings.ToLower(strings.TrimSpace(name))
	if profile, ok := publicationProfiles[name]; ok {
		return profile
	}
	return ""
}

func isPublicationProfile(name string) bool {
	return normalizePublicationProfile(name) != ""
}

const baseProfileCSSTemplate = `/* CMDR shared publication base. */
* { box-sizing: border-box; }
html { background: #eef2f4; }
body {
  max-width: 900px;
  margin: 32px auto;
  padding: 64px 78px;
  background: #fff;
  color: var(--book-ink, #20252b);
  font-family: var(--book-body-font, Georgia, serif);
  font-size: var(--book-body-size, 11pt);
  line-height: var(--book-line-height, 1.62);
  text-align: var(--book-text-align, justify);
  hyphens: var(--book-hyphens, auto);
}
.title-page {
  min-height: 80vh;
  display: flex;
  flex-direction: column;
  justify-content: center;
  page-break-after: always;
  text-align: left;
}
.title-page h1 { max-width: 15ch; margin: 0; }
.subtitle { color: var(--book-muted, #68727d); }
.author { margin-top: 3em; }
.toc { page-break-after: always; text-align: left; }
.toc ul { list-style: none; padding: 0; }
.toc li { margin: .35em 0; }
.toc-level-1 { font-weight: 700; }
.toc-level-3, .toc-level-4, .toc-level-5, .toc-level-6 { margin-left: 1.5em; }
.toc a { color: inherit; text-decoration: none; }
.chapter { break-before: page; }
.chapter:first-child { break-before: auto; }
.chapter-title { break-before: avoid-page; }
h1, h2, h3, h4, h5, h6 { break-after: avoid-page; text-align: left; }
p, li { orphans: var(--book-orphans, 3); widows: var(--book-widows, 3); }
pre, blockquote, table, figure, img { break-inside: avoid; }
pre { overflow-wrap: anywhere; white-space: pre-wrap; }
blockquote { margin: 1.4em 0; }
table { width: 100%; border-collapse: collapse; }
th, td { padding: .45em .6em; }
img { display: block; max-width: 100%; height: auto; margin: 1.5em auto; }
a { color: var(--book-accent, #176b87); }
@media screen { .chapter { padding-top: 1em; } }
@media print {
  html { background: #fff; }
  body { max-width: none; margin: 0; padding: 0; }
  a { color: inherit; }
}
`

const technicalProfileCSSTemplate = `/* Technical publication profile. */
:root {
  --book-ink: #20252b;
  --book-muted: #68727d;
  --book-accent: #176b87;
  --book-rule: #d8e0e5;
  --book-body-font: "Source Serif 4", "Noto Serif", Georgia, serif;
  --book-line-height: 1.62;
}
.title-page { border-bottom: 1px solid var(--book-rule); }
.title-page h1 { font-size: 38pt; line-height: 1.08; }
.eyebrow { color: var(--book-accent); font: 700 9pt/1.4 sans-serif; letter-spacing: .14em; }
.chapter-title { padding-bottom: .35em; border-bottom: 2px solid var(--book-accent); color: var(--book-accent); font-size: 25pt; }
h1, h2, h3, h4, h5, h6 { line-height: 1.22; }
h2 { margin-top: 1.8em; }
blockquote { padding: .2em 1em; border-left: 3px solid var(--book-accent); color: var(--book-muted); }
table { font-size: 9.5pt; }
th, td { border: 1px solid var(--book-rule); }
th { background: #f1f5f7; }
pre, code, kbd, samp { font-family: "Cascadia Code", "DejaVu Sans Mono", Consolas, monospace; }
`

const academicProfileCSSTemplate = `/* Academic publication profile. */
:root {
  --book-ink: #252525;
  --book-muted: #66645f;
  --book-accent: #4c5f73;
  --book-rule: #b9b5a9;
  --book-body-font: "Noto Serif", "Source Serif 4", Georgia, serif;
  --book-body-size: 11pt;
  --book-line-height: 1.68;
}
.title-page { border-bottom: 1px solid var(--book-rule); }
.title-page h1 { font-size: 32pt; line-height: 1.12; }
.eyebrow { color: var(--book-muted); font: 700 8.5pt/1.4 sans-serif; letter-spacing: .12em; }
.chapter-title { margin-top: 0; padding-bottom: .25em; border-bottom: 1px solid var(--book-rule); font-size: 22pt; }
h1, h2, h3, h4, h5, h6 { font-family: "Noto Serif", "Source Serif 4", Georgia, serif; line-height: 1.28; }
blockquote { padding: .5em 1.3em; border-left: 1px solid var(--book-rule); font-size: 10.5pt; }
table { font-size: 9pt; }
th, td { border-bottom: 1px solid var(--book-rule); }
th { border-top: 2px solid var(--book-ink); font-weight: 700; }
pre, code, kbd, samp { font-family: "DejaVu Sans Mono", Consolas, monospace; }
`

const historyProfileCSSTemplate = `/* History publication profile. */
:root {
  --book-ink: #332d26;
  --book-muted: #766e62;
  --book-accent: #8b4b35;
  --book-rule: #c7bba6;
  --book-body-font: "Crimson Text", "EB Garamond", "Noto Serif", Georgia, serif;
  --book-body-size: 11.5pt;
  --book-line-height: 1.58;
}
.title-page { border-top: 6px double var(--book-rule); border-bottom: 1px solid var(--book-rule); }
.title-page h1 { font-size: 40pt; line-height: 1.02; }
.eyebrow { color: var(--book-accent); font: 700 9pt/1.4 Georgia, serif; letter-spacing: .16em; }
.chapter-title { padding-bottom: .45em; border-bottom: 1px solid var(--book-rule); color: var(--book-accent); font-size: 27pt; }
h1, h2, h3, h4, h5, h6 { font-family: Georgia, serif; line-height: 1.18; }
blockquote { padding: .3em 1.2em; border-left: 4px double var(--book-accent); color: var(--book-muted); font-style: italic; }
table { font-size: 9.5pt; }
th, td { border: 1px solid var(--book-rule); }
th { background: #efe8dc; }
pre, code, kbd, samp { font-family: "Courier New", monospace; }
`

const classicProfileCSSTemplate = `/* Classic publication profile. */
:root {
  --book-ink: #24211d;
  --book-muted: #69645d;
  --book-accent: #6f2f29;
  --book-rule: #aaa096;
  --book-body-font: Georgia, "Times New Roman", serif;
  --book-body-size: 11pt;
  --book-line-height: 1.72;
  --book-text-align: justify;
}
.title-page { border-top: 1px solid var(--book-rule); border-bottom: 1px solid var(--book-rule); }
.title-page h1 { font-size: 36pt; line-height: 1.05; }
.eyebrow { color: var(--book-muted); font: 700 8.5pt/1.4 Georgia, serif; letter-spacing: .18em; }
.chapter-title { text-align: center; padding: .5em 0; font-size: 24pt; }
h1, h2, h3, h4, h5, h6 { font-family: Georgia, serif; line-height: 1.25; }
blockquote { padding: .2em 2.5em; border: 0; text-align: center; font-style: italic; }
table { font-size: 9.5pt; }
th, td { border-bottom: 1px solid var(--book-rule); }
th { font-variant: small-caps; }
pre, code, kbd, samp { font-family: "Courier New", Courier, monospace; }
`

const modernProfileCSSTemplate = `/* Modern publication profile. */
:root {
  --book-ink: #17191c;
  --book-muted: #6d747b;
  --book-accent: #087f8c;
  --book-rule: #dce2e5;
  --book-body-font: "Segoe UI", "Inter", "Noto Sans", Arial, sans-serif;
  --book-body-size: 10.5pt;
  --book-line-height: 1.55;
  --book-text-align: left;
}
.title-page { border-left: 6px solid var(--book-accent); padding-left: 1.2em; }
.title-page h1 { font-size: 42pt; line-height: 1.0; }
.eyebrow { color: var(--book-accent); font: 800 8pt/1.4 Arial, sans-serif; letter-spacing: .18em; }
.chapter-title { padding: .15em 0 .25em; border-bottom: 4px solid var(--book-accent); font-size: 28pt; }
h1, h2, h3, h4, h5, h6 { font-family: "Segoe UI", "Inter", Arial, sans-serif; line-height: 1.12; }
blockquote { padding: .8em 1em; border-left: 4px solid var(--book-accent); background: #f4f7f8; }
table { font-size: 9pt; }
th, td { border: 1px solid var(--book-rule); }
th { background: #edf3f5; }
pre, code, kbd, samp { font-family: "Cascadia Code", "DejaVu Sans Mono", monospace; }
`

const quickProfileCSSTemplate = `/* CMDR quick-export profile. Kept separate from book publication profiles. */
* { box-sizing: border-box; }
html { background: #fff; }
body {
  margin: 0 auto;
  padding: 0;
  color: #263445;
  font: 10.5pt/1.65 "Segoe UI", Inter, "Noto Sans", Arial, sans-serif;
  text-align: left;
  hyphens: auto;
}
main { max-width: 100%; }
h1, h2, h3, h4, h5, h6 {
  color: #203b59;
  font-weight: 750;
  line-height: 1.24;
  break-after: avoid-page;
  page-break-after: avoid;
}
h1 { margin: 0 0 .8em; padding-bottom: .28em; border-bottom: 1px solid #d5e0e9; font-size: 25pt; }
h2 { margin: 1.7em 0 .65em; padding-bottom: .22em; border-bottom: 1px solid #e1e8ee; font-size: 19pt; }
h3 { margin: 1.5em 0 .55em; font-size: 14pt; }
h4 { margin: 1.3em 0 .45em; font-size: 12pt; }
h5, h6 { margin: 1.2em 0 .4em; font-size: 10.5pt; }
p { margin: .65em 0 1em; orphans: 3; widows: 3; }
strong, b { color: #1d2e42; font-weight: 700; }
a { color: #176b9b; text-decoration: none; }
ul, ol { margin: .55em 0 1em; padding-left: 1.7em; }
li { margin: .25em 0; padding-left: .1em; }
li > ul, li > ol { margin: .25em 0; }
code, kbd, samp { font: 9pt/1.5 "Cascadia Code", "DejaVu Sans Mono", Consolas, monospace; }
:not(pre) > code, kbd, samp {
  padding: .12em .38em;
  border: 1px solid #d8e5ee;
  border-radius: 4px;
  background: #eaf2f8;
  color: #31536c;
  white-space: break-spaces;
}
pre {
  margin: 1em 0 1.25em;
  padding: 1em 1.15em;
  overflow: auto;
  border: 1px solid #d4e0e9;
  border-left: 3px solid #4b9bd1;
  border-radius: 4px;
  background: #edf3f8;
  color: #253648;
  font: 8.5pt/1.55 "Cascadia Code", "DejaVu Sans Mono", Consolas, monospace;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  break-inside: avoid-page;
  page-break-inside: avoid;
}
pre code { font: inherit; white-space: inherit; }
blockquote {
  margin: 1.2em 0;
  padding: .25em 1em;
  border-left: 3px solid #7fa8c5;
  background: #f5f8fa;
  color: #506174;
  break-inside: avoid-page;
}
blockquote > :first-child { margin-top: .35em; }
blockquote > :last-child { margin-bottom: .35em; }
table { width: 100%; margin: 1.15em 0; border-collapse: collapse; font-size: 9.5pt; break-inside: auto; }
thead { display: table-header-group; }
tr { break-inside: avoid; page-break-inside: avoid; }
th, td { padding: .5em .65em; border: 1px solid #d7e0e7; text-align: left; vertical-align: top; }
th { background: #eaf1f6; color: #263f58; font-weight: 700; }
tr:nth-child(even) td { background: #f8fafc; }
img { display: block; max-width: 100%; height: auto; margin: 1.2em auto; }
hr { height: 0; margin: 1.8em 0; border: 0; border-top: 1px solid #d5e0e9; }
@page { size: A4 portrait; margin: 20mm 18mm; }
@media print {
  html, body { background: #fff; }
  pre { overflow: visible; }
  a { color: inherit; }
}
`

func publicationProfileCSS(name string) string {
	switch normalizePublicationProfile(name) {
	case "technical":
		return technicalProfileCSSTemplate
	case "academic":
		return academicProfileCSSTemplate
	case "history":
		return historyProfileCSSTemplate
	case "classic":
		return classicProfileCSSTemplate
	case "modern":
		return modernProfileCSSTemplate
	default:
		return ""
	}
}
