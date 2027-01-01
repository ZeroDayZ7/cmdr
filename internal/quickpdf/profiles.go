package quickpdf

const DefaultQuickCSS = quickProfileCSSTemplate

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
h1 { margin: 0 0 .8em; padding-bottom: 0; font-size: 25pt; }
h2 { margin: 1.7em 0 .65em; padding-bottom: 0; font-size: 19pt; }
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
table { width: 100%; margin: 0.85em 0; border-collapse: collapse; font-size: 9pt; break-inside: auto; }
thead { display: table-header-group; }
tr { break-inside: avoid; page-break-inside: avoid; }
th, td { padding: 3px 6px; border: 1px solid #d7e0e7; text-align: left; vertical-align: middle; }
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
