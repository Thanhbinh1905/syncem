# Installer rerun on systemd

The test used a disposable Debian 12 container with separate user and system systemd managers. The old binaries and service templates came from the `v2.4.0` tag. The new binary used the test version `v2.5.1` and a local release server with a disposable signing key. `syncem update --check` verified the signed manifest; it did not download an archive.

- [Before the fix](red-systemd.txt): The installer replaces the executable on disk, but setup asks for `--role`. The old process stays running and `syncem update --check` rejects the `0775` config directory in both scopes.
- [After the fix](green-systemd.txt): The user service is a control and the system service is a joined member. Both reruns use a pseudoterminal and pass no role or scope flags. The process IDs and `/healthz` versions change. Both directories become `0700` and both checks pass. The environment files, unit files, and member identity match their pre-upgrade hashes. A non-root rerun of the system install fails before installing another binary.
- [Standalone setup](standalone-setup.txt): Setup restarts the running system service with no prompts. A second run leaves the stopped service inactive.
