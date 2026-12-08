# `syncem update` proof

The disposable Debian 12 container ran systemd 252 with separate user and system managers. Both nodes started on the official `v2.4.0` Linux release. The control ran as a user service, and the joined member ran as a system service.

The official `v2.4.0` binary has no `update` command. The installer bootstrapped the first updater build (`v2.5.0` in this test) and kept both nodes' state. Then `syncem update` upgraded both services to a test-signed `v2.5.1`. The local release server and test key were set at build time. No fixture key or URL goes into published builds.

- `systemd-upgrade.txt` records the control upgrade with terminal confirmation and the unattended member upgrade. Both services report the new version in `/healthz`. The recorded inactive relay remains stopped. Manual rollback restores the member without leaving the cluster.
- `failed-health.txt` records a signed `v2.5.2` fixture that does not serve `/healthz`. The command exits with status 1 after it restores the old binary and confirms the old version is healthy.
- `devices.png` shows the update badge on both nodes. The six sheet screenshots and `browser-results.txt` show the copy action in English and Vietnamese on Notebook, Pixel Paper, and Arcade.
