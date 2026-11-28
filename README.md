<div align="center">

<img src="docs/icon.png" width="112" alt="Fettle app icon">

# Fettle

**Fix grammar, rewrite, and translate in any Mac app with one shortcut.**

Select text, press <kbd>⌃</kbd><kbd>⌥</kbd><kbd>E</kbd>, underline mistakes as you type, or dictate by voice.<br>
A free, open-source Grammarly alternative for macOS that runs locally with Apple Intelligence or Ollama.

[![Download Fettle.dmg](https://img.shields.io/github/v/release/iyazerski/fettle?label=download&color=3b6cf6)](https://github.com/iyazerski/fettle/releases/latest/download/Fettle.dmg)
[![macOS](https://img.shields.io/badge/macOS-13%2B%20·%20Apple%20silicon-black?logo=apple)](#get-started)
[![License: MIT](https://img.shields.io/badge/license-MIT-green)](LICENSE)
[![Buy me a coffee](https://img.shields.io/badge/buy%20me%20a%20coffee-FFDD00?logo=buymeacoffee&logoColor=black)](https://buymeacoffee.com/iyazerski)

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/hero-dark.png">
  <img src="docs/assets/hero-light.png" width="840" alt="Fettle fixing grammar with inline changes over Mail, translating into Spanish, and dictating by voice">
</picture>

</div>

## Why Fettle

A 10 MB native Mac app (~12 MB idle memory) with no account, no subscription, and no browser extension.

- **Underlines as you type.** Marks mistakes in Mail, Slack, Notes, Chrome, and most Mac apps. Click an underline to fix it, or click any change to keep your original wording.
- **Fix & rewrite in place.** Catches grammar, spelling, and awkward phrasing while keeping your voice, links, and formatting. Rewrite to be **Formal**, **Friendly**, **Shorter**, or **Clearer** in one click.
- **Natural translation in 40 languages.** Right where you write, preserving names, tone, and formatting.
- **Clean voice dictation.** Click the mic and speak. Fettle drops ums, repeats, and false starts and adds punctuation.
- **Works in any app.** Select text, press <kbd>⌃</kbd><kbd>⌥</kbd><kbd>E</kbd>, and put the result back with <kbd>⌘</kbd><kbd>↩</kbd>.
- **Private and local.** Runs on Apple's on-device model (macOS 26), Ollama, or LM Studio, or with your ChatGPT plan, OpenAI, or OpenRouter. Open source (MIT), with no telemetry and no server of its own.

## Get started

Works on **macOS 13+** on Apple silicon (M1 and newer). The on-device model needs **macOS 26** with Apple Intelligence turned on.

Download [**Fettle.dmg**](https://github.com/iyazerski/fettle/releases/latest/download/Fettle.dmg) from the [website](https://iyazerski.github.io/fettle/), or install from the command line:

**Terminal** (skips the first-launch warning):

```sh
curl -fsSL https://raw.githubusercontent.com/iyazerski/fettle/main/install.sh | sh
```

**Homebrew:**

```sh
brew install --cask iyazerski/tap/fettle
```

Fettle isn't notarized by Apple yet. If you use the `.dmg` or Homebrew, open Fettle once, then go to **System Settings → Privacy & Security → Open Anyway**. Every release is built by GitHub Actions ([verify a download](SECURITY.md#check-a-download)).

Open Fettle to pick your AI model and allow Accessibility when asked. Then select text in any app and press <kbd>⌃</kbd><kbd>⌥</kbd><kbd>E</kbd>.

## FAQ

<details>
<summary><b>Why the name?</b></summary>

To fettle is an old English word for to tidy up or put right, and "in fine fettle" means in good shape.

</details>
<details>
<summary><b>Is Fettle a Grammarly alternative?</b></summary>

Yes, for fixing grammar, spelling, and phrasing in any app with a clear inline diff. Select text and press <kbd>⌃</kbd><kbd>⌥</kbd><kbd>E</kbd>, or turn on **Underline mistakes** in Settings to check edited paragraphs when you pause typing. Each edited paragraph is a model request, so this uses more quota on paid models. Only multi-line text boxes are checked (not address bars or search fields). Underlines work in most native Mac apps and Chrome, but not in Telegram or WhatsApp.

</details>
<details>
<summary><b>Which apps and languages does it support?</b></summary>

Any app where you can select and copy text with <kbd>⌘</kbd><kbd>C</kbd> (**Replace** needs an editable text field). Fix and Rewrite work in any language your model knows, and Translate covers 40 languages. The UI is localized in 12 languages and follows your Mac unless you pick one in Settings.

</details>
<details>
<summary><b>Which AI models can I use?</b></summary>

- **On this Mac:** Apple's on-device model on macOS 26 with Apple Intelligence. Free and private, though smaller, so it handles shorter texts and fewer languages.
- **ChatGPT plan:** models offered by your plan through Codex.
- **API:** any OpenAI-compatible API (OpenAI, OpenRouter, Ollama, LM Studio, and others) that lists models at `/v1/models`.

</details>
<details>
<summary><b>Why does Fettle say Apple Intelligence isn't ready?</b></summary>

Turn it on in **System Settings → Apple Intelligence & Siri**. Your Mac and Siri must use the same supported language, and macOS may need a few minutes to finish downloading the model.

</details>
<details>
<summary><b>Does it cost anything?</b></summary>

Fettle and the on-device model are free. Other models are billed by your ChatGPT plan or API provider.

</details>
<details>
<summary><b>Is it safe to install an unsigned app and grant Accessibility?</b></summary>

Every release is built from this repository by GitHub Actions and signed with the same certificate. You can verify any download with the [GitHub CLI](https://cli.github.com):

```sh
gh attestation verify Fettle.dmg --repo iyazerski/fettle
```

See [SECURITY.md](SECURITY.md#check-a-download) for SHA-256 checksums and certificate verification. Accessibility is used only to copy/paste when you invoke Fettle and to read the active text box if **Underline mistakes** is on; Fettle restores your clipboard afterward.

</details>
<details>
<summary><b>Does it run on Intel Macs, Windows, or Linux?</b></summary>

Not yet. Fettle is built for macOS 13+ on Apple silicon.

</details>

## Privacy

Fettle has no account, no analytics, and no server of its own. With **On this Mac**, text never leaves your Mac; otherwise it goes only to the provider you chose. Dictation uses Apple's speech recognition (on-device when supported), credentials stay in the macOS Keychain, and your clipboard is restored after copy/paste. See [PRIVACY.md](PRIVACY.md) for details.

## Build from source

Fettle is a native Rust app built on the [Rune](https://github.com/anomalyco/rune) UI framework.

```sh
make dev       # build Fettle Dev.app, a debug copy that runs beside Fettle
make test
make install   # build Fettle.app and put it in /Applications
```

See [CONTRIBUTING.md](.github/CONTRIBUTING.md) for details and pre-commit hooks (`prek install`).

## License

[MIT](LICENSE) © Ihar Yazerski. Third-party licenses in [THIRD_PARTY_LICENSES.md](THIRD_PARTY_LICENSES.md). Issues and pull requests welcome ([CONTRIBUTING.md](.github/CONTRIBUTING.md)).

[Privacy policy](PRIVACY.md) · [Security](SECURITY.md)

Fettle isn't affiliated with or endorsed by OpenAI or Grammarly. ChatGPT and Grammarly are trademarks of their owners. Signing in with ChatGPT uses the same sign-in as OpenAI's Codex, so it may stop working if OpenAI changes it. An API key works either way.
