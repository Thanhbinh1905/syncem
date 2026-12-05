---
name: syncem
description: Move files between this machine and the user's other devices (phone, laptop) through their self-hosted syncem drives. Use when the user asks to send, drop or share a file to their phone or another device, or to fetch a file, photo or screenshot they dropped from one.
---

# syncem

Each of the user's machines serves its own drive with `syncem serve`. Whatever you push shows up in the browser on their phone, and whatever they upload from the phone you can pull. The `syncem` CLI is already logged in on machines where it was installed.

## Steps

1. Run `syncem` with no arguments. It prints the server, the user and the root folder counts. If it says `not logged in`, ask the user for the server URL and run `syncem login <url> --user <name>`; their password goes in through `--password-stdin`, never into the command line.
2. Do the transfer:
   - Send: `syncem push <file|folder>... [--to <folder>]`. For generated text, pipe it: `... | syncem push - --name notes.md`. A taken name becomes `name (1).ext`; the output says so.
   - Fetch: `syncem ls` lists newest first, so a file the user just dropped is at the top. `syncem ls -q <text>` searches names. Then `syncem pull <path> -o <dir>`, or `-o -` to read one file on stdout.
   - Tidy: `syncem mv`, `syncem rm`, `syncem mkdir`. `rm` and `mkdir` succeed when there is nothing to do.
   - Another machine: start the remote path with its name (`syncem ls laptop:/Photos`, `syncem push a.pdf --to laptop:/inbox`) or add `--node laptop`. `syncem nodes` lists the names.
3. Done when the command exits 0 and its output lists every file you meant to move. Tell the user the path, and the `open:` link for a push so they can tap it on the phone.

## Reference

- Every command ends with `help[N]:` lines naming the next useful command; follow them.
- Exit codes: 0 ok, 2 usage, 3 not logged in, 4 not found, 1 anything else.
- `--json` on any command gives the same result as JSON.
- `syncem axi` takes one JSON request on stdin and answers one JSON envelope with `outcome` `ok`, `refused` (exit 0, read `code` and `error`) or `error` (exit 1). Use it to push text without a temp file (`{"version":1,"op":"push","path":"notes.md","text":"..."}`) or to read a dropped text file inline (`{"version":1,"op":"pull","path":"x.txt","inline":true}`). `{"version":1,"op":"ops"}` lists every op and field.
- `refused` with `code` `forbidden` or `quota` means the user may not write there or the folder is full: tell them, do not retry.
- Pick `if_exists` (`--if-exists`) `overwrite` or `skip` when a retry must not create duplicates.
