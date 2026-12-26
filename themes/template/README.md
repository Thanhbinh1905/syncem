# Making a syncem theme

A theme changes how every syncem page looks: the file list, the account and admin pages, sign-in, invite, setup and the hand-off page. It holds CSS, fonts and pictures only. It cannot change the HTML or run code, so a theme from a stranger is safe to install.

Start with the working Starter theme in this folder. You can preview your changes locally before publishing the theme on GitHub.

Contents:

1. [Quick start](#quick-start)
2. [Files](#files)
3. [theme.json](#themejson)
4. [theme.css](#themecss)
5. [Tokens](#tokens)
6. [CSS hooks](#css-hooks)
7. [Icons](#icons)
8. [Assets and limits](#assets-and-limits)
9. [Validation errors](#validation-errors)
10. [Preview locally](#preview-locally)
11. [Publish and install](#publish-and-install)
12. [List your theme in the README](#list-your-theme-in-the-readme)
13. [For AI agents](#for-ai-agents)

## Quick start

1. [Install syncem](../../README.md). Download and extract the [syncem source ZIP](https://github.com/Thanhbinh1905/syncem/archive/refs/heads/main.zip), or use an existing clone.
2. From the repository folder, copy the template and start a separate preview node:

   ```sh
   cp -r themes/template ~/my-theme
   syncem serve --theme-dir ~/my-theme --addr 127.0.0.1:7461 \
     --root ~/syncem-preview/files --state-dir ~/syncem-preview/state
   ```

3. On the first run, open [http://127.0.0.1:7461/setup](http://127.0.0.1:7461/setup) and use the setup code from the terminal. Sign in and choose **Account → Theme → Starter**. Select **Apply** to keep the theme on reload.
4. Give your theme a name in `theme.json`, edit `theme.css`, and reload to see your changes. If an edit fails validation, syncem logs the error and keeps the last valid version.

## Files

```
my-theme/
  theme.json        required: name, colors, icon pictures
  theme.css         required: the stylesheet
  preview.png       required: shown before anyone installs or picks the theme
  fonts/            optional: .woff2, .woff, .ttf, .otf
  icons/, img/      optional: .svg, .png, .jpg, .jpeg, .gif, .webp
  README.md         optional, not installed
  LICENSE           optional, not installed
```

syncem keeps `theme.json`, `theme.css` and every font and picture. It drops other files (README, LICENSE, CI config) and anything in a folder whose name starts with a dot. Any script or HTML file anywhere in the repository (`.js`, `.mjs`, `.cjs`, `.jsx`, `.html`, `.htm`, `.xhtml`, `.xht`, `.shtml`, `.wasm`) makes syncem refuse the whole theme, so keep demo pages and build tools in another repository.

`preview.png` is shown at a 4:3 ratio, cropped from the top. A 480 × 360 screenshot of the file list in your theme works well.

## theme.json

```json
{
  "schema": 1,
  "name": "Starter",
  "author": "your-github-name",
  "version": "0.1.0",
  "description": "A clean starting point.",
  "color_scheme": "light",
  "theme_color": "#f4f6f5",
  "icons": { "dir": "icons/dir.svg" }
}
```

| Field | Required | Rule |
| --- | --- | --- |
| `schema` | yes | `1`. A later syncem may read later schemas; this one refuses them. |
| `name` | yes | 1 to 40 characters. Shown in the picker. |
| `author` | no | Up to 60 characters. Shown as "by …". |
| `version` | no | Up to 32 characters, for example `1.2.0`. |
| `description` | no | Up to 240 characters. Shown before install. |
| `color_scheme` | no | `light` (default) or `dark`. Sets the colors of browser scroll bars and form controls. |
| `theme_color` | no | `#rrggbb`. The browser bar color on phones. Default `#ffffff`, or `#000000` for dark themes. |
| `icons` | no | Icon slot → picture file. See [Icons](#icons). |

Any other field is an error, so a typo does not go unnoticed.

## theme.css

Every page loads, in this order:

1. syncem's tokens and core styles, all inside the cascade layer `syncem`;
2. your `theme.css`, outside any layer.

A rule outside a layer always beats a rule inside one, whatever the selectors. Two consequences:

- You can restyle anything with a simple selector: `.btn { border-radius: 0; }` wins over syncem's `.btn.primary`.
- For the same reason, when you change a property on a base class, set it on its variants too. If you write `.btn { background: navy; }`, primary buttons turn navy as well, so add `.btn.primary { background: var(--accent); }`.

Start by setting [tokens](#tokens): colors, fonts and shapes change everywhere at once. Then restyle [components](#css-hooks) where tokens are not enough. The built-in themes in [`themes/`](..) are complete examples: Notebook sets mostly tokens, Pixel Paper and Arcade restyle nearly every component. What you override is syncem's core style, in [`web/ui/index.css`](../../web/ui/index.css), [`manage.css`](../../web/ui/manage.css), [`auth.css`](../../web/ui/auth.css) and [`language.css`](../../web/ui/language.css); open the browser's inspector to see which core rule paints an element.

Within your own file the usual cascade applies: of two rules with equal specificity, the later wins. Write the base rule first, then its states, then the variants and their states:

```css
.btn { background: var(--surface); }
.btn:hover { background: var(--hover); }
.btn.primary { background: var(--accent); }        /* would lose to .btn:hover if written before it */
.btn.primary:hover { background: var(--accent-hover); }
```

States syncem uses: `:hover`, `:active`, `:focus-visible` (core draws a dashed `--info` outline), `[disabled]` (core lowers the opacity) and the classes listed under [CSS hooks](#css-hooks). Variants combine, for example `.btn.primary.small`.

Animations: syncem stops every animation and transition for people who ask for reduced motion, with `!important` inside its layer, which beats any theme rule. You do not need to guard your own animations, but the page must still look right without them.

Comments in theme.css are ignored by the checks, so a `url(` inside a comment is fine. `color-scheme` comes from theme.json; setting it in CSS too is harmless.

The page tells you where you are:

| Attribute | Values |
| --- | --- |
| `<html data-theme>` | the theme's ID: `notebook`, `pixel-paper`, `arcade`, `owner/repo` for installed themes, `local` for `--theme-dir` |
| `<body data-page>` | `files`, `manage`, `auth` (sign-in, invite, setup, notices), `handoff`, `share` (public link pages) |
| `<html lang>` | `vi` or `en` |

Use `[data-page=auth] .card` to style the sign-in card without touching the cards on other pages. The sign-in pages and the app pages share class names such as `.card`, `.sub`, `.hint` and `.tabs`, so scope rules for either side.

What CSS may do is limited only where it could reach the network or run code; see [Assets and limits](#assets-and-limits).

## Tokens

Set these on `:root`. syncem's defaults are plain and neutral, so set every one.

| Token | Paints |
| --- | --- |
| `--bg` | page background color |
| `--bg-image` | page background image (any CSS image list, `none` for flat) |
| `--surface` | cards, sheets, inputs |
| `--text` | main text, also on `--surface`, `--hover`, `--note` and `--marker` |
| `--text-2` | secondary text: summaries, descriptions |
| `--text-3` | quiet text: sizes, dates, labels |
| `--line` | borders, frames, and the hard offset shadow of buttons (`3px 3px 0 var(--line)`) |
| `--line-soft` | separators between rows |
| `--shade` | RGB triplet such as `28 36 33`, used as `rgb(var(--shade) / .2)` for soft shadows and dimming |
| `--shadow` | box shadow of cards and tiles |
| `--accent`, `--accent-hover` | primary buttons, counts |
| `--accent-2` | lighter accent: hand-drawn lines and rings |
| `--on-accent` | text on `--accent` and `--danger`, so pick both to be readable under it |
| `--hover` | background of hovered rows, chips and buttons; the current tab |
| `--tint`, `--tint-2` | quiet colored backgrounds: tabs that are not current, folder icons, icon badges, progress stripes |
| `--info` | focus outlines, progress |
| `--link` | links |
| `--marker` | highlighter: hovered titles, focused fields, text selection |
| `--note` | sticky notes, warnings, toasts |
| `--ok`, `--ok-text` | online dots, success |
| `--danger`, `--danger-hover` | delete buttons, errors |
| `--font` | all text |
| `--font-mono` | tokens, codes, the text editor |
| `--r1` … `--r4` | border radii: `--r1` large frames, `--r2` primary buttons, `--r3`/`--r4` small boxes. Any `border-radius` value. |
| `--tilt` | a number that multiplies every hand-drawn rotation; `0` keeps everything straight |
| `--tape` | color of the tape strips on cards and sheets; `transparent` hides them |
| `--lines` | a background image (ruled lines) behind the text editor; `none` for none |
| `--gutter`, `--gutter-wide` | lengths with a unit, such as `0px`: left margin of the page on phones and on wide sign-in pages (Notebook's red margin line) |

Some core rules keep fixed light colors from Notebook. On a dark theme, restyle them:

| Selector | Fixed color |
| --- | --- |
| `.thumb` and `.thumb.img`, `.vid`, `.doc`, `.zip`, `.aud` | `--c` and `--bg` per type (generic files use `.thumb` itself) |
| `.ico.green` | light green background |
| `.mbox.host`, `.mbox.off` | light yellow and light grey backgrounds |
| `.toast.error`, `[data-page=auth] .error` | light red / dark red |
| `.polaroid` | off-white photo frame |
| `.f input::placeholder` | grey placeholder |
| `.trail` | grey dashes |

You may add your own custom properties; prefix them with your theme name to keep them apart.

## CSS hooks

These class names are a stable contract: syncem keeps them across releases of schema 1. Anything not listed may change.

**Every page**

| Selector | What |
| --- | --- |
| `.card` | framed box (file list, upload queue, settings sections, sign-in card) |
| `.btn`, `.btn.primary`, `.btn.danger`, `.btn.ghost`, `.btn.small` | buttons |
| `.icon-btn` | round icon-only button |
| `.chip` | small framed control: folder download, sort menu, machine picker |
| `.lang-switch`, `.lang-switch button`, `.lang-switch button[aria-pressed="true"]` | the language switch on sign-in and public link pages, one button per language; the current one is pressed |
| `.sheet`, `.sheet-backdrop`, `.sheet-head`, `.sheet-item`, `.sheet-item.danger`, `.sheet-buttons`, `.sheet h3`, `.sheet .desc`, `.sheet .field` | bottom sheet / dialog |
| `.toast`, `.toast.error` | short message |
| `.preview-bar`, `.preview-text`, `.preview-away`, `.preview-buttons` | bar shown while a theme is being tried |
| `.hl` | text that gets the marker highlight on hover |
| `.scribble`, `.brand-line` | hand-drawn strokes (hide them for a clean look) |

**Files page** (`[data-page=files]`)

| Selector | What |
| --- | --- |
| `.topbar`, `.brand`, `.brand .logo`, `.brand-name`, `.search` | top bar |
| `.where`, `.node-chip`, `.route` | which machine, and how it is reached |
| `.crumbs`, `.tab`, `.tab.current` | folder path as tabs |
| `.toolbar`, `.summary`, `.summary b`, `.summary .query` | item count and size |
| `.files`, `.row`, `.row-main`, `.row-actions`, `.thumb`, `.thumb.dir` / `.img` / `.vid` / `.aud` / `.zip` / `.doc`, `.name`, `.meta` | the file list |
| `.uploads`, `.uploads-head`, `.up-title`, `.up-total`, `.up-note`, `.up`, `.up.fail`, `.up-name`, `.up-stat`, `.bar`, `.bar > i` | upload queue and progress |
| `.empty`, `.note`, `.empty-title`, `.empty-sub`, `.empty-arrow` | empty folder |
| `.actionbar`, `.pick-hint`, `#new-folder`, `#upload`, `#save` | bottom buttons, with a hint above them on iPhone and iPad |
| `.dropzone`, `.dropzone-inner` | drag and drop overlay |
| `.viewer`, `.viewer-bar`, `.polaroid`, `.viewer-hint` | photo and video viewer |
| `.page-viewer`, `.viewer-warning`, `.page-note`, `.page-link`, `.page-status`, `.share-frame` | the viewer while it shows an HTML file: the line that warns about passwords, notes about the page, the link a note offers, the loading and error message, and the frame that shows the file |
| `.editor textarea` | text editor |

`.thumb` sets two custom properties of its own, `--c` (the icon's color, used as `color`) and `--bg` (its background; this `--bg` applies inside `.thumb` only). Override them on `.thumb` for generic files and on `.thumb.dir` and the other types. Photos and videos with a preview show an `<img>` that covers the thumb. `.row-main:focus-visible` is the row with keyboard focus.

**Account and admin pages** (`[data-page=manage]`)

| Selector | What |
| --- | --- |
| `.manage` | the page's main container |
| `.manage .tab`, `.manage .tab.current` | page tabs |
| `.section`, `.section h2`, `.fold`, `.fold > summary`, `.fold-body`, `.fold .chev` | sections, some folding |
| `.hero`, `.avatar` | greeting |
| `.tiles`, `.tile`, `.tile-t`, `.tile-s` | shortcut tiles |
| `.tiles.live`, `.tile-h`, `.node-dot` (`.on`, `.wait`, `.warn`) | tiles whose status line follows a live check: devices in the picker, addresses in a device's sheet |
| `.ico`, `.ico.yellow`, `.ico.green`, `.ico.small` | round icon badges |
| `.items`, `.item`, `.item-title`, `.item-sub`, `.badge` (`.admin`, `.ok`, `.warn`, `.me`), `.count`, `.dot`, `.dot.on` | lists of people, sessions, addresses |
| `.f`, `.f > span`, `.f input`, `.f select`, `.f textarea`, `.tick` | form fields |
| `.lead`, `.hint`, `.warn-note`, `.secret`, `.link-btn`, `.savebar` | text, notes, one-time secrets |
| `.diagram`, `.mbox`, `.mbox.host`, `.mbox.off`, `.mbox.relay`, `.mbox.ghost`, `.wire`, `.wire-flow`, `.lane-label`, `.rchip` | machine map |
| `.theme-list`, `.theme-card` | theme picker grid and one entry |
| `.theme-pick`, `.theme-card.showing .theme-pick` | the button that tries a theme; `.showing` marks the theme the page wears now, tried or saved |
| `.theme-shot`, `.theme-name`, `.theme-meta` | preview picture, name, author and version |
| `.theme-found` | repository details shown before an admin confirms an install |

**Sign-in and public link pages** (`[data-page=auth]`, `[data-page=handoff]`, `[data-page=share]`)

| Selector | What |
| --- | --- |
| `.card`, `.card.shake` | the card; `shake` after a wrong password |
| `.brand`, `h1`, `.underline`, `.sub` | title and subtitle; `.underline` is an SVG stroke |
| `form`, `.field`, `.field > span`, `.line`, `.line input`, `.field:focus-within .line`, `.eye` | fields; `.line` is the box or underline around an input |
| `.check`, `.check input:checked + svg` | "remember me" box |
| `.go` | submit button |
| `.error` | wrong password and other errors |
| `.tabs`, `.tabs button[aria-selected=true]`, `.code-box`, `.hint` | setup: create or join |
| `.notice-text`, `.routes`, `.spinner` | notices and the hand-off page |
| `.link-btn` | second choice when a hand-off would change the account |
| `.foot` | line under the card |
| `.doodle`, `.plane`, `.trail` | paper plane doodle |
| `body[data-share]` | public link page: `file`, `view` (a shared HTML file), `folder`, `password` or `gone` |
| `.share-item`, `.share-name`, `.share-meta`, `.thumb` | the shared file, its size and its type icon (`.thumb.dir`, `.img`, `.vid`, `.doc`, `.zip`, `.aud`) |
| `.share-crumbs`, `.share-list`, `.share-row`, `.share-main`, `.icon-btn` | folder listing: path, rows, the link that opens a row, its download button |
| `.share-note` | expiry and downloads left |
| `.share-bar`, `.share-warning`, `.page-note`, `.page-link`, `.share-frame` | shared HTML file: the bar with name, size and download button, the line that warns about passwords, notes about the page, the link a note offers, and the frame that shows the file |

## Icons

Every icon is an `<svg data-icon="slot">` (the logo on the files page is a `<span data-icon="logo">`). There are two ways to replace one.

**A picture, in theme.json.** For multi-color icons. syncem shows your file as the background and hides its own drawing:

```json
"icons": { "dir": "icons/dir.svg", "logo": "icons/logo.png" }
```

**A mask, in theme.css.** For one-color icons that follow the text color, so they change on hover, in buttons and in dark sections. Draw the shape in any color:

```css
[data-icon="upload"] {
  background: currentColor;
  -webkit-mask: url(icons/upload.svg) center / contain no-repeat;
  mask: url(icons/upload.svg) center / contain no-repeat;
}
[data-icon="upload"] > * { display: none; }
```

Icons you leave alone keep syncem's line drawings, which also follow the text color. Core sets each icon's size (22 px by default, smaller in chips and tiles); a picture or mask is centered and scaled to fit (`contain`), so square artwork works best. The files-page logo is 32 × 32 px.

| Slot | Where |
| --- | --- |
| `logo` | brand in the top bar and on sign-in pages |
| `dir`, `img`, `vid`, `aud`, `zip`, `doc`, `file` | file type in the list (photos show a thumbnail instead) |
| `more` | ⋮ menu on each row |
| `download`, `share`, `eye`, `rename`, `trash`, `open`, `close` | file actions and the viewer |
| `upload`, `new-folder` | bottom buttons and the drop overlay |
| `search`, `settings`, `logout`, `back` | top bar |
| `node`, `caret` | machine picker |
| `copy`, `plus`, `out`, `link`, `pin`, `folder`, `chev` | admin pages: copy buttons, add buttons, outside links, addresses, folders, fold arrows |
| `user`, `users`, `network`, `globe` | admin page tabs |
| `key`, `drive`, `term`, `palette` | account tiles and sections; `term` also marks "View source" in the file menu |
| `phone`, `mail`, `clock`, `tune`, `pulse` | admin sections |
| `monitor`, `server`, `tailscale`, `funnel` | machine map and ways to reach a machine |
| `check` | "remember me" box on sign-in (style both states with `.check input:checked + svg`) |
| `go` | arrow on the sign-in button |
| `plane`, `trail` | doodle on sign-in pages |

An unknown slot name in `icons` is an error.

## Assets and limits

| Limit | Value |
| --- | --- |
| One file | 2 MiB |
| All kept files | 8 MiB |
| Kept files | 300 |
| Downloaded archive | 16 MiB packed, 64 MiB unpacked, 5000 entries |

Paths use letters, digits, `.`, `_` and `-`, separated by `/`, and may not start with a dot. No spaces.

**In theme.css:**

- `url()` must name a file of the theme by a relative path: `url(fonts/a.woff2)`, `url("img/paper.png")`. Not allowed: `http:`, `https:`, `data:`, `//`, a leading `/`, `..`, `\`, `?`, `#` or `%`.
- `@import` is not allowed. Allowed at-rules: `@media`, `@supports`, `@font-face`, `@keyframes`, `@layer`, `@container`, `@property`.
- Not allowed: `image-set()`, `src()`, `element()`, `paint()`, `attr()`, `expression()`, and the properties `behavior` and `-moz-binding`.
- Escapes are decoded before checking, so `\75 rl(` counts as `url(`.

**Fonts** must be in the theme; the page cannot load fonts from elsewhere. Include the font's license (for example `fonts/OFL.txt`; text files are not installed, but they belong in your repository). Fonts from Google Fonts can be downloaded as `.woff2`; take the `latin`, `latin-ext` and `vietnamese` subsets so Vietnamese text renders.

**Pictures** must really be what their extension says. SVG files may use shapes, paths, text, gradients, patterns, masks, clip paths and filters. Not allowed in SVG: scripts, `on…` event attributes, `<foreignObject>`, `<image>` or links to anything outside the file (`href` must start with `#`), `url()` other than `url(#id)` (in `style`, `<style>` or attributes such as `fill` and `stroke`), and DOCTYPE entities. The same rules apply inside `<metadata>`, so remove editor metadata (Inkscape, Illustrator) before you ship the file.

**The page enforces it too.** syncem pages send a Content-Security-Policy that loads styles, fonts and pictures from the syncem node only. A rule that slipped past the checks would still load nothing.

## Validation errors

syncem checks a theme when you run `--theme-dir`, when an admin checks a repository, and again on every node that receives it. An error reads `code: file: detail`, for example `css-external-url: theme.css: url(https://example.com/a.png) is not a file of this theme`.

| Code | Meaning | Fix |
| --- | --- | --- |
| `manifest` | theme.json is not valid JSON, has an unknown field, or a field breaks its rule | check the [field table](#themejson) |
| `schema` | `schema` is not 1 | set `"schema": 1` |
| `missing-file` | theme.json, theme.css or preview.png is missing, or `icons` names a file that is not there | add the file or fix the path |
| `file-type` | a font file is not really a font | export it again as .woff2 |
| `script` | the repository holds a script or HTML file | remove it, or move it to another repository |
| `path` | a path has spaces or odd characters, or leaves the theme | rename the file |
| `too-large` | a file is over 2 MiB, or the theme over 8 MiB | compress pictures, subset fonts |
| `too-many-files` | more than 300 kept files | combine icons into fewer files |
| `archive` | the download is not a valid archive, holds links or special files, or holds more than one top folder | publish plain files with theme.json at the top |
| `icon` | an `icons` slot is unknown, or its file is not a picture | use a slot from [Icons](#icons) |
| `svg` | an SVG uses something not allowed | see SVG rules above |
| `image` | a picture is not really the type its extension says | export it again |
| `css-import` | theme.css uses `@import` | put everything in theme.css |
| `css-external-url` | a `url()` points outside the theme | ship the file and use a relative path |
| `css-url-path` | a `url()` path has `..`, `/` at the start, `?`, `#`, `%` or `\` | use a plain relative path |
| `css-url-missing` | a `url()` names a file that is not in the theme | add the file or fix the path |
| `css-function` | a function that is not allowed | see the list above |
| `css-at-rule` | an at-rule that is not allowed | see the list above |
| `css-property` | `behavior` or `-moz-binding` | remove it |
| `css-syntax` | theme.css cannot be read: an unclosed string, comment or `url(` | fix the syntax |

## Preview locally

Start syncem with `--theme-dir` as shown in [Quick start](#quick-start), or set `SYNCEM_THEME_DIR` to the theme folder. If the folder is invalid at startup, syncem exits and prints the validation error. Check:

- the file list, a folder with uploads in progress, an empty folder, the ⋮ menu, the photo viewer and the text editor;
- every tab of the admin pages and a dialog such as **Change password**;
- the sign-in page, including the error after a wrong password;
- a phone width (390 px) and a desktop width;
- every language (Account > Language, or the **EN** / **VI** switch on the sign-in page): Vietnamese text is longer and has accents.

To preview the sign-in page, apply the theme, then sign out in the same browser. The browser remembers the theme.

## Publish and install

1. Replace `preview.png` with a screenshot of your theme and replace this README with your own.
2. Create a **public** GitHub repository and push the contents of `my-theme` so `theme.json`, `theme.css`, and `preview.png` are at the root. Do not include the full syncem repository: scripts and HTML make the install fail. If you publish a release, syncem uses the latest release instead of the default branch.
3. As an admin, open **Account → Theme → Install from GitHub**. Enter `your-name/syncem-theme-paper` or its full GitHub URL. Select **Check**, review the preview, then confirm the install.
4. Users can now pick the theme on their account page.

To ship an update, push and create a new release. Admins press ⋮ → **Check for an update** on the theme; syncem shows the new commit and installs it when they confirm. Nothing updates on its own.

**Remove theme** in the same menu deletes it from every machine; people who used it go back to Notebook.

## List your theme in the README

Once your theme is public, open a pull request on syncem that adds one row to the **Themes** table at the bottom of the main [README](../../README.md):

```markdown
| [Paper](https://github.com/your-name/syncem-theme-paper) | [your-name](https://github.com/your-name) |
```

Include a screenshot of the file list in the pull request description.

## For AI agents

You are making a syncem theme. Work in a copy of this folder and follow these rules.

1. Output only `theme.json`, `theme.css`, `preview.png`, and font and picture files. Never write `.js`, `.html` or other script files anywhere in the repository; one such file makes syncem refuse the theme.
2. Every `url()` is a relative path to a file you ship. No `@import`, no `http`, no `data:` URLs, no web fonts from a CDN. Download fonts (with their license) into `fonts/`.
3. Set every [token](#tokens) on `:root` first. Restyle components only with the selectors in [CSS hooks](#css-hooks); you cannot change HTML.
4. Your rules beat syncem's whatever the specificity. When you set a property on `.btn` or `.tab`, also set it on their variants and states (`.btn.primary`, `.btn.danger`, `:hover`, `:active`, `.tab.current`) or they take yours, and write states after the base rule.
5. Scope sign-in rules with `[data-page=auth]`, `[data-page=handoff]` and `[data-page=share]`; `.card`, `.sub`, `.hint` and `.tabs` also exist on the app pages.
6. For dark themes set `"color_scheme": "dark"` and a dark `theme_color`, restyle the [fixed colors](#tokens), and check text contrast (4.5:1 for small text).
7. syncem stops all animation for people who ask for reduced motion; make sure the page still looks right without yours.
8. Run `syncem serve --theme-dir <folder>` and fix every error it prints. Then take screenshots of the pages listed in [Preview locally](#preview-locally) at 390 px and 1280 px wide, and compare them with your design.
9. Make `preview.png` from a screenshot of the file list, 480 × 360.
10. Publish as described in [Publish and install](#publish-and-install), then open the README pull request.

Done when: the server starts with `--theme-dir` without errors, every page in the checklist looks right on phone and desktop in both languages, and the repository installs from **Install from GitHub**.
