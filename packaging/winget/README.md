# winget listing draft for Rover

This folder holds draft manifests for listing Rover in the Windows Package Manager (winget) under the package id `aamitojj.Rover`. **Nothing here has been submitted** to [microsoft/winget-pkgs](https://github.com/microsoft/winget-pkgs).

## Files

| File | Purpose |
| --- | --- |
| `templates/aamitojj.Rover.yaml` | Version manifest |
| `templates/aamitojj.Rover.installer.yaml` | Installer manifest |
| `templates/aamitojj.Rover.locale.en-US.yaml` | Default locale manifest |
| `make-manifest.sh` | Fills the templates for one release |

The templates use manifest schema 1.12.0. Placeholders: `${VERSION}`, `${SHA256}`, `${RELEASE_DATE}`, `${LICENSE}`.

## Installer details

From `installer/rover.iss`:

- The installer is Inno Setup (`Rover-Setup-<version>.exe`).
- `ArchitecturesAllowed=x64compatible`, so the manifest uses `Architecture: x64`.
- `PrivilegesRequired=lowest` and `DefaultDirName={localappdata}\Programs\Rover`, so it installs per user: `Scope: user`.
- Silent switches: `/VERYSILENT /SUPPRESSMSGBOXES /NORESTART` (the same ones Rover's own updater uses), and `/SILENT` for silent with progress.
- `AppId={{8C4C3B9E-5D7A-4A8E-9F3B-D1E2E7A0B3C1}`, so the uninstall entry (ProductCode) is `{8C4C3B9E-5D7A-4A8E-9F3B-D1E2E7A0B3C1}_is1`. This follows Inno Setup's naming; confirm it on a Windows PC after installing, under the uninstall registry key.

## Make the manifests for a release

On Linux, macOS, Git Bash or WSL, with `curl`, `sha256sum` and Python 3 with PyYAML:

```
packaging/winget/make-manifest.sh 0.9.2
packaging/winget/make-manifest.sh 1.0.0 --license "MIT"
```

The script:

1. Accepts only a stable version like `0.9.2`, and checks that the GitHub release exists and is not a pre-release or draft.
2. Downloads `Rover-Setup-<version>.exe` from the release and computes its SHA-256.
3. Compares it with the release's `SHA256SUMS.txt` if that file exists, and stops if they differ.
4. Writes the three manifests to `packaging/winget/out/<version>/` and checks that they are valid YAML.

`packaging/winget/out/` is gitignored.

## Before submitting

- **Stable release needed.** winget listings should point to a stable (non-prerelease) release. The current stable release is v0.9.2; the v0.10.0-beta releases are pre-releases.
- **License.** No license has been chosen yet. The manifests contain the placeholder `LICENSE NOT CHOSEN YET`. Choose a license, add `LICENSE` to the repository, and rerun with `--license "<name>"`.
- **Website.** `PrivacyUrl`, `PackageUrl` and the FAQ link point to https://aamitojj.github.io/rover/. That site only goes live after the website is merged and GitHub Pages is enabled.
- **Code signing.** winget accepts unsigned installers, but Windows SmartScreen still warns users about them. Code signing is recommended.
- **Test on Windows.** Install with `winget install --manifest packaging\winget\out\<version>` and check install, upgrade and uninstall. `winget validate --manifest <folder>` checks the manifests on Windows.

## How to submit

Either:

- **wingetcreate** (Windows): `wingetcreate new https://github.com/aamitojj/rover/releases/download/v<version>/Rover-Setup-<version>.exe`, or `wingetcreate update aamitojj.Rover --version <version> --urls ...` for later versions, then `wingetcreate submit`. It opens the pull request to winget-pkgs for you.
- **Pull request by hand:** fork microsoft/winget-pkgs, copy the three files to `manifests/a/aamitojj/Rover/<version>/`, and open a pull request.

Later versions can be submitted the same way, or by automation such as Komac or wingetcreate.
