# syncem 2 design

syncem 2 lets several people reach the folders of several machines. Connections are encrypted by Tailscale, by TLS with the machine's own certificate, or by TLS passed through a relay; plain HTTP is answered only on the machine itself, over Tailscale, or behind the owner's TLS proxy. The web UI does all administration; the CLI covers what agents need.

## Roles

| Role | What it is | Runs |
| --- | --- | --- |
| **Node** | a machine that shares one folder (its *drive*) | `syncem serve` |
| **Control** | the node that keeps accounts and permissions and signs login tokens | the first node; any node can be it |
| **Relay** | a public machine that forwards encrypted connections to nodes behind NAT and cannot read them | `syncem relay` |

A new install is a control with one node, itself. Other nodes join it with a join code. A cluster has one control.

Each node is the only owner of its drive. Nothing is replicated: users reach files where they live.

## Accounts

- The control keeps users: name, role (`admin` or `member`), argon2id password hash, and a lock flag.
- `syncem setup --role host` starts the service, sends the one-time setup code and chosen credentials to `/setup` over loopback, then signs the local CLI in as the first admin. For a manual `syncem serve` or Docker installation, enter the code printed at startup on the setup page.
- The v1 installer wrote `SYNCEM_USER` and `SYNCEM_PASSWORD` to `~/.config/syncem/server.env` for a user service or `/etc/syncem/syncem.env` for a system service. Systemd passes those values to `syncem serve`, which uses them only to seed the first admin. Once the control has an account, `syncem serve` warns at startup if `SYNCEM_PASSWORD` is still set. The warning names the env file and the cleanup command.
- An admin invites people with a link that expires after 7 days. The invitee picks a password. A password reset is an invite for an existing user.
- Changing a password, locking a user or deleting a user ends their sessions. Connected nodes apply it within seconds; a node cut off from the control keeps its last policy until it reconnects.

## Permissions

- A **grant** gives one user `read` or `write` on one folder of one node, with an optional quota in bytes for that folder, and an option to create [public links](#public-links) under it, off by default.
- Admins can read and write everything.
- A user sees a node only when it grants them a folder, and sees a folder only when it is granted or leads to a grant. Search and zip skip everything else.
- A symlink inside a granted folder opens only what its target's own grants allow, so links the owner made cannot widen a grant.
- A quota is checked on every write under the granted folder: the folder's size plus the new file may not exceed it. The most specific grant decides. Writes into one quota folder run one at a time, so parallel uploads cannot share the room left.

## Sessions and tokens

- A session is a login: a browser, the CLI, an agent token or a drive mount. Users see and end their own sessions; admins see and end anyone's.
- A token is `v2.<payload>.<signature>`. The payload holds the cluster ID, session ID, user ID, kind and expiry. New session tokens also carry the version of the first policy that contains the session. The control signs with Ed25519; every node verifies with the control's public key.
- A token is valid only while its session is active, so ending a session revokes the token everywhere.
- Browser sessions last 12 hours, or 30 days with "remember me". New CLI, agent, and drive tokens expire after 90 days by default. The Account form offers 7, 30, or 90 days, 1 year, or no expiry. Existing tokens keep their original expiry.
- An unscoped token has the account's full permissions. A scoped token gets the union of its scopes, limited by the account's grants. Each scope names one node and one folder, with read or read and write access. A scoped token cannot manage the account or create public links.
- `POST /api/me/tokens` accepts `scopes`, a list of objects with `node_id`, `path`, and `access` (`read` or `write`). Use `/` for the whole drive. A folder need not exist: a CLI upload inside it can create it if the token and account can both write there. A read-only token has to wait for someone else to create the folder.
- The control and members read old `scope` records as one-item lists. Older nodes deny folder access for new tokens with multiple scopes. Removing a node revokes tokens that reference it.
- Agent token creation returns `server`, the control's preferred public HTTPS address if advertised, otherwise a private HTTPS address or the current origin. The result uses that address for `SYNCEM_SERVER`. The address does not change the token's permissions. Create separate tokens to revoke each agent or device independently.
- The sign-in, setup and invite forms are accepted only from pages of the same origin. The server checks `Sec-Fetch-Site`, or compares `Origin` with the requested host when a browser does not send it, as over plain HTTP. A client that sends neither header, such as the CLI, is not a browser and is accepted. A plain HTTP proxy in front of a node must keep the `Host` header or, on the same machine, send `X-Forwarded-Host`.
- `DELETE /api/session` ends the browser's session. Logging out on a member node asks the control to end that session. `syncem logout` clears the saved login once the server revokes or rejects the token. If the server cannot be reached or fails to revoke the token, the CLI keeps the saved login so you can retry.

### Device authorization

- Account has a non-secret Connect link ending in `/__syncem/connect`. Pass that link or the control URL to `syncem login`. If you supply a member URL, the CLI finds the control and asks you to confirm its address before starting. `--with-token` imports an existing token from stdin. `--password-stdin` still exchanges a password for a token.
- The control implements the [OAuth 2.0 device authorization grant](https://www.rfc-editor.org/rfc/rfc8628.html) for the `syncem` public client. `POST /api/device/start` returns a user code, a secret device code, and the verification URL. Requests expire after 10 minutes and do not survive a control restart. Start, poll, and user-code lookups have per-IP and control-wide rate limits.
- Sign in to `/device` with a browser session. Compare the user code with your own terminal before approving. The client label is unverified. Folder access starts with no selection and defaults to read only. Full account access requires a separate choice and the current password. Full-account device tokens last 30 days.
- The CLI sends the device code only in the form body of `POST /api/device/poll`. The control stores its hash and does not log the code. Poll every 5 seconds and add 5 seconds to the interval on `slow_down`. An approved code can issue one token.
- The CLI saves the token, its Unix expiry, its cluster ID, and the control addresses from `/api/nodes` in `config.json`. If the saved address does not answer, the CLI checks the other control addresses. When using a saved token, the CLI probes a `SYNCEM_SERVER` override without credentials and uses it only if it reports the same cluster ID. Use only server addresses you trust.

## Nodes and the policy feed

- An admin creates a one-use join code on the control's Devices page or with `syncem admin join-code create`. Both show the bare `sj1.` code, the join link, and an install command that feeds the code to `install.sh --join-stdin`. The link prefers HTTPS among the selected addresses. The control serves `/__syncem/join` without a login; the page reads the code from the fragment to display the command. The fragment does not go to the server.
- `syncem setup --role join` previews the cluster and control addresses from the code before starting the service. It accepts a code or link via `--join` or a file via `--join-file`. The browser setup page also accepts either format, with the new machine's setup code. The link's host is not used to connect: only the addresses embedded in the code are used.
- Setup reports membership separately from reachability. If the relay claim failed because of DNS, setup prints the record to fix. An address is reported as reachable only when it answers with this machine's identity.
- Joining gives the node an ID and a secret, and gives it the control's public key and addresses. A name already used by another node gets a number added, at join and on every rename.
- The node long-polls the control for its **policy**: users, active sessions, its own grants, which users may see each other node (without their folders) and the list of nodes. It keeps the last policy on disk, so it serves users with valid tokens while the control is off.
- If the member's policy predates a verified, unexpired token and does not contain its session, the member fetches the current policy from the control. The session must still be active and the user unlocked. If the member cannot get a recent enough policy, it returns `503` instead of `401`. Tokens without a version still use the cached policy.
- `GET /api/admin/nodes` lists each member's assigned `relay_name`. `PUT /api/admin/nodes/{id}/relay-name` changes it with `{"relay_name":"laptop.example.com"}`. The authenticated policy feed carries the assignment and relay pairing only to the affected member. The member checks DNS before applying the new name and keeps its previous claim if the check fails.
- Every 30 seconds the node reports its addresses to the control.

## Connections and encryption

Plain HTTP is accepted only on loopback and on Tailscale addresses (`100.64.0.0/10`, `fd7a:115c:a1e0::/48`), where the link is already encrypted. Any other plain connection gets a page that says to use HTTPS. `SYNCEM_ALLOW_HTTP=1` lifts this for a node behind its own TLS proxy.

A node can be reached through these paths, configured on its Access page:

| Path | How | Certificate |
| --- | --- | --- |
| Tailscale | detected from `tailscale serve` pointing at the node; with Funnel on, the address is advertised as `funnel` because anyone can open it | Tailscale's |
| Own domain | a TLS port the router forwards to | Let's Encrypt, TLS-ALPN-01 |
| Relay | the node dials out to a relay and keeps the tunnel open | Let's Encrypt, through the relay |

### Relay

- The relay listens on port 443 and reads only the server name (SNI) of each new TLS connection. It pipes the raw bytes to the node that claimed that name. TLS ends on the node, so the relay never sees passwords, tokens or files.
- A node dials the relay on port 443 with the ALPN protocol `syncem-tunnel/1`, verifies the relay's pinned certificate, presents the relay's join secret and claims its host names. Connections are multiplexed over that tunnel with yamux. The first line of each stream carries the client's IP. The relay routes the names to the new tunnel before it answers OK, and starts yamux only after that answer. A client that arrives in between waits for the tunnel, so a node that reports up is reachable at once.
- A node inherits the control's relay pairing over the authenticated join. Creating a join code lets that member receive the relay pairing secret. Share join codes only with machines you trust.
- A control at `pc.example.com` assigns `laptop.example.com` to a joining machine named `laptop`. If the control uses the relay's own hostname or the registered domain, member names go below that hostname. The installer accepts an override with `--relay-name HOST`. The member checks that the new name resolves to the relay before claiming it. On failure, Access and the installer name the DNS record to fix.
- The relay prints one pairing code: its address, certificate fingerprint and secret. A node pastes it on its Access page with the host name it wants, for example `files.example.com` or `laptop.files.example.com`. DNS for those names points at the relay.
- A name belongs to the first node that claims it. The relay remembers that node's key.
- `install.sh --relay HOST` stops the relay, removes the old pairing-code file, and starts the relay with the new `HOST`. It warns when `HOST` does not resolve to the machine's public IP. Reread the code with `sudo cat /var/lib/syncem-relay/pairing-code`.
- A node advertises its relay address with the relay's own `host:port` (`via`), so the Machines diagram groups the nodes that share a relay.

### Choosing a path

- `GET /__syncem/ping` answers with the node and cluster IDs, open to any origin.
- The UI asks the node it is on for every node's addresses, measures each address of the current node with ping, and moves to a clearly faster one. It measures again when the network changes and every 5 minutes. A badge shows the path in use and its latency.
- Moving to another address or another node keeps the login: the UI fetches its own token from `/api/handoff` and passes it in the URL fragment to the other origin's `/__syncem/handoff`, which sets the cookie there. Fragments never reach server logs. If that browser is already signed in to a different account, the page names both accounts and asks before it switches; "Keep current account" has the focus. The server refuses the switch (409) unless the request names the account being left.
- A request already running stays on its path. The UI does not move on its own while uploads are unfinished or failed, since their saved copies belong to the current address.

## Web UI

| Page | Who | What |
| --- | --- | --- |
| Setup | first visit | create the admin, or join an existing cluster |
| Files | everyone | browse, upload, move, delete, create public links; a node switcher and the path badge |
| Account | everyone | change password, sessions, Connect link, agent tokens, drive mount address, theme, language |
| Links | everyone | this node's public links: your own, or everyone's for an admin; revoke |
| Users | admin | invite, edit grants and quotas, reset passwords, lock, delete, sessions |
| Machines | admin | nodes with status, join codes, remove a node |
| Access | admin | this node's name, domain, TLS port, relay pairing and a reachability check |

On a node that is not the control, Account, Users and Machines open on the control. Links and Access always show the node you are on. The Tailscale badge on Access uses the page language, including when only devices on the tailnet can connect.

### Uploads

One rule covers the upload queue: nothing the user picked is dropped without a message, and nothing is stored twice.

- The Files page keeps a record of each upload in localStorage and its file in IndexedDB (`web/ui/upload-store.js`). Both also work on plain HTTP. A record is written when the file is picked, and again with the chosen name before the file is sent. IndexedDB may take seconds to open, so new uploads start without waiting for the browser to save the picked files. Browsers write localStorage to disk late, so IndexedDB also has a copy of the records for when the whole browser is killed.
- Any Files page on the same address resumes the queue after a reload, a closed browser or a new sign-in. Each unfinished file starts again from its first byte.
- An upload that was tried before is looked up on the node before it is sent. This covers resumed, retried and picked-again files, and a lost connection. A match has the noted name and the same size. Without a noted name it has the same size and is newer than the pick.
- A record without a file is listed to be picked again, unless the file turns out to be on the node. If you pick the batch again, the page compares bytes for entries with the same destination, name, and size. It replaces an earlier entry only if the contents match. A failed entry with no saved file is replaced if the last-modified time also matches.
- Files are deleted when they are sent, when the user stops or hides them, when another user opens Files on the same browser, or after 7 days. In the last two cases the record stays, so its owner is told on the next visit.
- A browser may refuse to save files, as private tabs do: uploads continue and the page asks to stay open. A browser that is killed as a whole before either copy is on disk loses the records.
- A lost connection pauses the queue until the node answers a ping. Uploads carry `If-None-Match: *`, so they never replace a file.
- Uploads name the page's user in `X-Syncem-User`. The login cookie is shared by all tabs, so after someone else signs in the node answers 412 to the older tab instead of storing its files as theirs. The tab then lists what it did not send.
- When the session ends, the page opens the sign-in page, unless it holds files that the browser has not saved. Then it stays and lists them. New picks in a tab paused by a sign-in change appear as not sent. The page names the original account and tells you to sign back in before using Retry.
- Open tabs tell each other which uploads they own. A tab that finds its upload taken over leaves it to the other tab, and marks it as sent when that tab finishes it. If that tab could not send it, Retry takes it back.
- Finished files join the list as they arrive, with a thumbnail made in the browser. Other thumbnails are whole photos and load once the uploads end. The list keeps its rows, so the one in view and the focus stay in place.
- Files that failed for the same reason share one line. The browser maps the status to a text in the page's language.
- On iOS the photo picker converts photos before the page receives any of them, and a page cannot turn that off. While nothing is uploading, a line above the buttons names the picker setting that avoids it.

### Viewing HTML files

Opening an `.html` or `.htm` file on Files shows the page in the viewer, under a bar with close, share and download buttons and the warning that a user uploaded it. The browser's Back and Escape also close it; Forward and a reload show it again unless the close button or Escape closed it. Without scripts in the page, Escape works only while the focus is outside it. The file's menu keeps "View source", which opens the text in a new tab. The viewer asks for the file with HEAD first, so a deleted file, an ended session or a lost connection gets a message or the sign-in page.

The viewer frames the file's URL with `?frame`, served to users who may read the file. A [public link](#public-links) frames `?view`. Both use the same response, and which one the browser gets depends on whether it sends `Sec-Fetch-Dest`:

| | With `Sec-Fetch-Dest` | Without it: plain HTTP or an old browser |
| --- | --- | --- |
| Policy | `sandbox allow-scripts` | `sandbox` without scripts, and `default-src data: blob: 'unsafe-inline'` |
| Scripts | run in an opaque origin | off, and the viewer says so |
| Requests to other sites | allowed | none |
| Requests to this node | carry no session | none |
| Links to other sites | the viewer names the site and offers to open it | open a new tab |

- **The page cannot act as the viewer.** The opaque origin keeps scripts from cookies, storage, API answers and the page around the frame. It does not keep WebKit from sending `SameSite=Lax` cookies with the frame's requests to this node, or from accepting the cookies in the answers. The server therefore drops `Cookie` and `Set-Cookie` itself on every request with `Sec-Fetch-Site: cross-site` that does not open a page in a tab. Where browsers do not send that header, the policy leaves the page no request to make; a tapped link opens a tab, with the session, like a link on any other site. Signing out is `DELETE /api/session` with the `X-Syncem` header, which a link cannot send; `/logout` is a page that asks first.
- **Files next to the page do not load**, because its requests carry no session. The viewer says so when the page asks for one.
- **Links.** The node adds a script to the page, after its doctype, that reports clicks on links to the page around the frame. The file could send the same report without a click, so a report opens nothing: the viewer shows the site's name with a link to tap, which opens a tab with `noopener`. The link sits in a sandboxed `data:` frame, so services on sibling hosts of the node's domain get no `SameSite=Strict` cookies with it. Links to other files on this node do not open, and the viewer says so. That check sees only the link's own address: another site can redirect the new tab to this node, with the session, as after a link on any page.
- **Outside a frame**, `?frame` redirects to the file's own URL, which runs no scripts, and `?view` to the link's page. A sandbox does not stop a top-level page from navigating itself.
- **Doctype.** A page whose doctype ends after its first 1 MiB runs in quirks mode, because the script then comes first.
- **Charset.** The page is sent as UTF-8, converted from the charset it declares in a byte order mark or a meta tag. The download is always the unchanged file.

### Translations

Put visible copy in `web/ui/catalog.json` with an entry in every language, then render it with `i18n()`. Translate whole phrases rather than mixing literal words and interpolations. A message with a count has two entries, `<key>.one` for a count of 1 and `<key>.other` for any other count; `i18nCount()` in JavaScript and `web.Plural` in Go pick one. `web/markup-i18n.test.cjs` checks JavaScript markup for literal text next to tags and in quoted UI attributes. It does not resolve JavaScript expressions. The test lists exceptions for fixed names, commands, and example placeholders.

Each top-level key of the catalog is a language, and its `lang.name` names it in that language. Adding a language is a catalog change: it must have every key the English catalog has, and pickers list it from the catalog.

- Files and Manage use the signed-in user's choice, then the `syncem_lang` cookie, then the browser's most preferred language in the catalog by `Accept-Language` weight, then English. A tag such as `pt-BR` matches a `pt-BR` catalog before `pt`.
- Account's Language section saves the choice on the control. The policy carries it to every node, like the theme. Files and Manage set the cookie to match, so API errors and the other pages follow it.
- Pages without Account (sign-in, public links, join, handoff, device approval) keep a compact switch that writes only the cookie, and they start from the cookie.

### Themes

A theme is CSS, fonts and pictures with a `theme.json` and a `preview.png`; [themes/template/README.md](../themes/template/README.md) is the format. Notebook, Pixel Paper and Arcade are built in. Core styles sit in the CSS layer `syncem` and read design tokens, so a theme's unlayered rules win; markup exposes stable classes, `data-page` and `data-icon` slots.

- An admin installs a theme from a public GitHub repository: the control takes the latest release, else the default branch, downloads that commit's archive, checks it and stores it under its content hash. Updates happen only when an admin confirms one.
- Account's Theme section and the GitHub install sheet link to the theme guide in a new tab. The link loads no external resources on the syncem page.
- The policy lists installed themes by ID and hash, and each user's choice. Members fetch missing archives from the control and check them again.
- Checks refuse scripts, HTML, `@import`, any `url()` outside the theme, unsafe SVG, mislabelled files, links and paths that leave the archive, and size limits. Pages also send a Content-Security-Policy that loads styles, fonts and pictures from the node only; theme files are served with a sandbox policy.
- The signed-in user's theme wins, then a cookie the browser keeps for sign-in pages, then Notebook.

## Public links

A public link lets anyone without an account download one file or folder.

- **Where links live.** The node that holds the item keeps its links in `links.json` in its state directory, not in the policy. Only that node can serve the item, every download changes a counter that should not bump the cluster-wide policy version, and links keep working while the control is off. Permission checks still read the policy, so a lost permission reaches links as fast as it reaches grants.
- **Who may create one.** Admins always. A member only for an item under one of their grants with the link option on; read access is enough. Scoped tokens cannot. The real path is checked too, so a symlink cannot reach outside such a grant.
- **Settings.** Expiry 1 hour, 1 day, 7 days (default), 30 days or never; an optional download limit; an optional password, stored as argon2id.
- **Secret.** 144 random bits in the URL `/__syncem/s/<secret>`, under the reserved prefix so a drive folder named `s` stays reachable. The node stores only its SHA-256.
- **URL.** Built from the node's public address: its own domain, then a relay, then Funnel. A node with none refuses to create links and points admins to the Access page. The plain-HTTP rule applies as everywhere.
- **Pages.** A file link shows name, size and a download button. A link to an `.html` or `.htm` file shows the page itself under a bar with the same details and a warning that a user uploaded it, so visitors should not type passwords into it. A folder link shows a read-only listing with subfolders, a download per file and the whole folder as a zip. Paths are cleaned and resolved inside the drive root; a path that leaves the item through `..`, an encoded separator or a symlink gets nothing. Symlinks that point outside the item are not listed.
- **Viewing HTML.** The link's page frames `?view`, sandboxed as [Viewing HTML files](#viewing-html-files) describes. Popups, forms and downloads from the file are off, and the frame may not leave this node. Files next to the page, such as its stylesheets and images, are not shared by the link and do not load; anything embedded in the file does. HTML files inside a folder link download like any other file.
- **Counting.** Each download counts once; a folder zip counts once. Each view of an HTML file counts as one download and includes one: its cookie lets the browser download the file once for free, from byte 0. The same cookie shows the page again for free, up to 10 times within 10 minutes of the counted view, even after the limit is reached, so a reload or Back does not use another download. A file that changed since the counted view is new: showing it counts again, and its download is not included. Only a response that sends content (200 or 206) counts: HEAD, 304, 412 and 416 do not. A link with a limit saves its counter at once; one without saves it every few seconds and at shutdown, so visitors cannot force a disk write per request. A counted download gives the browser an HttpOnly cookie for that file, valid for a day. A Range request carrying it resumes the download for free, even after the limit is reached, if it does not start from byte 0. Over its life one cookie serves the file once plus a quarter of it (at most 64 MiB) for bytes a broken connection lost, so it can finish a download but never repeat it. Any other request counts as a new download. A link keeps at most 100 such cookies; a new one drops the oldest.
- **Death.** A link stops serving when it expires, reaches its limit, is revoked, its item is deleted or moved, its creator loses read access or is locked or deleted, or the grant's link option is turned off. The last three are recorded on the link, which then stays dead even if the item or permission comes back. The node checks its links on every policy change and every minute, and again on each request. A dead link shows "link no longer available" and serves nothing.
- **Password.** Asked before anything about the item is shown. 5 wrong attempts from one client, or 20 on one link, lock it for a minute. Each attempt is counted before the password is checked, and checks run one at a time per client and four at a time per link, so parallel requests cannot get past the limit. A correct password sets an HttpOnly cookie scoped to `/__syncem/s/<secret>` for an hour, signed with a key that never leaves the node. Behind Tailscale Serve or Funnel, the client is the last `X-Forwarded-For` hop, the one the local proxy added.
- **Headers.** Public pages send `Referrer-Policy: no-referrer`, `X-Robots-Tag: noindex, nofollow` and the usual Content-Security-Policy. They never expose the session or show another path, user or node detail. Server logs show `/__syncem/s/…` instead of the secret.
- **Managing.** Users see their links on the Links page with item, created, expiry, downloads used and limit, and whether a password is set, and revoke them. Admins see and revoke everyone's.

## Drive mount

`/dav/` on every node is full WebDAV (class 1 and 2). Finder, Windows Explorer and Linux file managers mount it with the user name and a mount token as the password; the Account page creates the token and shows the address. The control also accepts the account password. Permissions and quotas apply as in the UI.

## CLI

A remote path may start with a node name, as in `laptop:/Drop`. The CLI uses the first address that answers for that node. `link-option` turns a grant's public link option on or off.

Management commands use the same HTTP APIs and permissions as the web UI. `account`, `token`, `admin`, and `theme` go to the control. `access` targets the connected node unless you specify `--node`. Run `syncem <group> --help` for arguments. Each command supports `--json`.

| Group | Commands and inputs |
| --- | --- |
| `account` | `password`, `sessions list`, `sessions end`. `password` prompts without echo or takes the current and new passwords on separate lines with `--password-stdin`. A password change ends the CLI session. |
| `token` | `create`, `list`, `revoke`. Repeat `--scope 'laptop:/Drop=read'` for multiple folders, or use `--full-account` for the account's full permissions. `--expires` accepts `7d`, `30d`, `90d` (default), `1y`, or `never`. `--webdav` prints credentials and the mount URL for the first scoped node, or the control for a full-account token. `list` shows API sessions without their secrets. |
| `admin` | `user list`, `promote`, `demote`, `lock`, `unlock`, `delete`, and `grants set`. `invite create`, `list`, and `cancel`; `create` prints the invite link and takes `--reset USER` for password resets. `session list` and `end`. `join-code create`, with repeatable `--url` to override the advertised addresses. `node list`, `remove`, and `relay-name`. |
| `access` | `show`, `set`, `relay pair`, `relay disconnect`, and `check`. Repeat `--address` to replace the extra address list. Use `--clear-addresses` to empty it. Set both `--domain=` and `--tls-port 0` to disable direct TLS. `relay pair` prompts without echo or reads the code with `--code-stdin`. |
| `theme` | `list`, `use`, `install`, and `remove`. `install` takes a public GitHub repository and checks it before installing the inspected commit. Use `--yes` to approve an update. |

`admin user grants set` and `admin invite create` accept grants as a JSON array from `--grants-file FILE`. Use `-` to read stdin. Each item has `node_id`, `path`, and `access` (`read` or `write`), with optional `quota` in bytes and `links` as a boolean. An empty array clears grants when replacing them.

Token creation, join-code creation, and invite creation print secrets. Keep their output out of shared logs. See [Axi operations](axi.md) for management operations that accept JSON on stdin.

## Release signing and install ownership

Each release publishes `checksums.txt`, `manifest.json`, and `manifest.json.minisig`. The manifest binds the tag to each archive's name, OS, architecture, size in bytes, and SHA-256 digest. GitHub Actions signs the manifest with `MINISIGN_SECRET_KEY` and `MINISIGN_PASSWORD`. The workflow refuses to publish without both secrets or if the signature does not match `RELEASE_KEY` in `scripts/install.sh`. The release build embeds that same key in the binary. Run `syncem version --release-key` to inspect it.

`install.sh` resolves the latest tag once and reads its manifest with POSIX `awk`. The release workflow writes one compact asset object per line so the installer does not need a JSON parser. It checks the archive size and SHA-256 before extraction. If Minisign is installed, the script also requires a valid manifest signature. Without Minisign, it warns and proceeds with checksum verification, which detects corruption but does not authenticate the release. Node service templates are embedded in the binary. The separate relay installer still reads its template from the verified archive. With `--binary`, the script trusts the supplied binary and uses a local relay template when run from a checkout; otherwise it fetches the relay template from that binary's release tag (or the latest tag for a development build).

The installer writes an owner-only `install.json` in `/etc/syncem` for system and relay installs or `~/.config/syncem` for user installs. The installer and setup create these directories with mode `0700` and tighten existing directories to the same mode. The install record contains `binary_path`, `scope` (`system` or `user`), `units` (the installed syncem unit names in that scope), and `version`. `--no-service` uses user scope and adds no units. Reinstalling records ownership for older installs without replacing the existing state.

On Linux, `install.sh` hands off to `syncem setup` after installing the binary. Host starts a new control, Join adds a member to an existing cluster, and CLI only runs `syncem login` unless `--skip-login` is set. Host and Join show a review before configuring systemd. `--user` and `--system` translate to `--service user` and `--service system`. `--join-stdin` passes the code in a temporary file rather than as an argument. Relay and binary-only installs do not launch the wizard.

Without a terminal, under `CI`, or with `--non-interactive`, setup asks no questions. Give `--role` and the flags for that role; `--yes` confirms the review but supplies neither a role nor a secret. `NO_COLOR` and `--plain` use line-by-line prompts.

On rerun, the installer and `syncem setup` detect the existing node's systemd unit before the wizard. Setup reports its role, scope, and local address without asking for a role or scope. Rerun as the user who owns a user service, or with `sudo` for a system service. The rerun cannot change scope. Unless you pass `--root` or `--port`, setup leaves the unit and its settings intact apart from legacy login cleanup. It restarts the service only if it is running. After a restart, setup checks the version returned by `/healthz` on the main process's local Unix socket. It neither replaces an admin nor joins the node again.

Once the control has an account, rerunning `install.sh` or `syncem setup` removes the legacy login lines and their installer comment. `syncem update` does the same, even if no newer release is available. `syncem update --check` and `syncem update --rollback` leave the file alone. Cleanup keeps the other lines and mode `0600`. If the control has no accounts, the login lines remain available to seed the first admin.

### Local updates

- Run `syncem update --check` to see the running binary's version, the latest signed stable release, and the owner and units from the install record. Self-update supports Linux installs owned by `install.sh`. Run it as the install owner, or with `sudo /usr/local/bin/syncem update` for a system install. Use the package manager for a packaged binary. If the installed version predates `syncem update`, rerun the verified installer. A node does not need a role, scope, or join code on rerun. A relay still needs `--relay HOST`.
- `syncem update` asks before replacing the binary. Pass `--yes` for unattended runs. The updater locks the executable, verifies the archive against the signed manifest, and stages the new binary on the same filesystem. It saves one previous binary at `syncem.previous` and syncs the file and directory before and after the atomic replacement.
- The updater sends `try-restart` only to recorded active systemd services that use the binary. It waits for `/healthz` to return the expected `Syncem-Version` header over a local Unix socket owned by each service's main process. A failed update restores the old binary, restarts the affected units once, and returns an error. `syncem update --rollback` switches to the kept binary without downloading anything. Rollback replaces the binary, not its state. Restart foreground servers yourself.
- Devices checks for a signed release when an admin opens the page. It shows an update badge and a copyable command on nodes that report an older stable version. The page cannot update a node remotely.

## Settings

Server environment variables, all optional:

| Variable | Default | Meaning |
| --- | --- | --- |
| `SYNCEM_ADDR` | `127.0.0.1:7460` | plain HTTP listener (loopback and Tailscale only) |
| `SYNCEM_ROOT` | `~/syncem` | the drive |
| `SYNCEM_STATE_DIR` | `~/.local/state/syncem` | accounts, keys, certificates |
| `SYNCEM_ALLOW_HTTP` | | `1` accepts plain HTTP from any address |
| `SYNCEM_ACME_DIRECTORY` | Let's Encrypt | ACME server, for testing |
| `SYNCEM_JOIN` | | join code used on first start |

Node name, domain, TLS port and relay pairing are set on the Access page and kept in the state directory.

Relay environment variables: `SYNCEM_RELAY_ADDR` (default `:443`), `SYNCEM_RELAY_HOST` (its public address, used in the pairing code) and `SYNCEM_STATE_DIR`.

## Not in syncem 2

- Two-way replication with offline copies.
- A direct LAN path with a public certificate: on a LAN, use Tailscale, which already goes direct.
- Built-in Cloudflare Tunnel: run `cloudflared` in front of the node with `SYNCEM_ALLOW_HTTP=1`.
- SFTP, passkeys and single sign-on.
