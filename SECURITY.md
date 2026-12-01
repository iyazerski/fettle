# Security

Fettle has Accessibility access, so it can press keys in other apps, and it keeps your ChatGPT sign-in or API key. Please report anything that could misuse either.

## Report a vulnerability

Report it privately through [GitHub's vulnerability reporting](https://github.com/iyazerski/fettle/security/advisories/new). Please don't open a public issue.

Include what you found, how to reproduce it, and the Fettle version (shown at the bottom of Settings). You'll get an answer within a week.

## Supported versions

Only the latest release gets fixes. Fettle updates itself from **Check for updates** in Settings.

## How releases are protected

- Every release is built by [GitHub Actions](.github/workflows/release.yml) from the public source. The workflow attests each download, so anyone can check which commit and workflow run built it.
- Every release is signed with the same certificate. Fettle's updater and `install.sh` refuse a download that isn't signed with it.
- GitHub lists a SHA-256 digest for every release asset (shown on the release page and in the Releases API).
- Fettle isn't notarized by Apple yet.

## Check a download

With the [GitHub CLI](https://cli.github.com), check that a file came from this repository's release workflow:

```sh
gh attestation verify Fettle.dmg --repo iyazerski/fettle
```

This works for `Fettle.dmg` and `Fettle.zip` on attested releases and prints the commit and workflow run that built the file.

Without the GitHub CLI, compare the file's SHA-256 against the digest shown next to the asset on the GitHub release page:

```sh
shasum -a 256 Fettle.dmg
```

You can also check that an installed `Fettle.app` is signed with Fettle's release certificate:

```sh
codesign --verify --strict -R '=identifier "dev.iyazerski.fettle" and certificate leaf = H"d92f0c1f8b4c244056244514e6e27e95cc431234"' /Applications/Fettle.app
```
