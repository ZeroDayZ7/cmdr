KaTeX assets bundled by CMDR
=============================

- Upstream release: KaTeX v0.19.8
- Official prepared archive: https://github.com/KaTeX/KaTeX/releases/download/v0.19.8/katex.zip
- Verified archive SHA-256: 516f54f0acdac48746a5828e197b8a660025fbc12735c02ec9702327d5064996
- Bundled files: `katex.min.js`, `katex.min.css`, and the 20 WOFF2 font files referenced by the stylesheet.
- The stylesheet is converted at runtime to inline WOFF2 data URIs; older WOFF/TTF fallbacks are not bundled because Chromium supports WOFF2.
- Upstream MIT license: `LICENSE`.

The archive was verified before extraction and is intentionally not kept in the source tree.
