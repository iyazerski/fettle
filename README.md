<div align="center">

<img src="docs/icon.png" width="96" alt="Fettle app icon">

# Fettle

Fix grammar, rewrite, translate, and dictate in any Mac app.

[![Latest release](https://img.shields.io/github/v/release/iyazerski/fettle?color=0c697a)](https://github.com/iyazerski/fettle/releases/latest)
[![macOS](https://img.shields.io/badge/macOS-13%2B%20·%20Universal-black?logo=apple)](#install)
[![License: MIT](https://img.shields.io/badge/license-MIT-green)](LICENSE)
[![Buy me a coffee](https://img.shields.io/badge/buy%20me%20a%20coffee-FFDD00?logo=buymeacoffee&logoColor=black)](https://buymeacoffee.com/iyazerski)

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/demo-dark-poster.jpg">
  <img src="docs/assets/demo-light-poster.jpg" width="840" alt="Fettle fixing grammar in a Mail draft, showing each change inline">
</picture>

</div>

A lightweight native Mac app that works in any app — no account, no subscription, and no browser extension.

- **Underlines as you type.** Marks mistakes in Mail, Slack, Notes, Chrome, and most Mac apps. Click an underline to fix it, or click any change to keep your original wording.
- **Fix & rewrite in place.** Select text and press <kbd>⌃</kbd><kbd>⌥</kbd><kbd>E</kbd>, then put the result back with <kbd>⌘</kbd><kbd>↩</kbd>. Keeps your voice, links, and formatting, and rewrites to **Formal**, **Friendly**, **Shorter**, or **Clearer** in one click.
- **Translate in 40 languages.** Natural translations right where you write, preserving names, tone, and formatting.
- **Private dictation.** Turn on **Settings → General → Dictation**, then click the mic to speak. Your voice stays on your Mac. Fettle uses your custom vocabulary to help spell names and terms.
- **Private, open source, your choice of AI.** Works with your ChatGPT plan, OpenAI, OpenRouter, or local models via Apple Intelligence (macOS 26), Ollama, or LM Studio. No analytics or server of its own; credentials stay in the macOS Keychain ([privacy](PRIVACY.md)).

<a id="get-started"></a>
## Install

Download from the [website](https://iyazerski.github.io/fettle/) or install directly:

- **macOS (Universal):** [Fettle.dmg](https://github.com/iyazerski/fettle/releases/latest/download/Fettle.dmg) · `brew install --cask iyazerski/tap/fettle`

Works on macOS 13+ (Apple silicon & Intel). Every release is built by GitHub Actions ([verify a download](SECURITY.md#check-a-download)).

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
<summary><b>What do I need for dictation?</b></summary>

An Apple silicon Mac with macOS 14 or later. Dictation is off by default. Turning it on downloads about 358 MB once. If you already had dictation enabled, Fettle downloads the new models on startup. Allow microphone access when you first click the mic. Speak for up to five minutes, then click again to add the text. Fettle automatically detects one of 24 European languages per recording and works offline. Maltese is no longer supported. You don’t need Apple Intelligence or a sign-in.

</details>
<details>
<summary><b>Why does Fettle say Apple Intelligence isn't ready?</b></summary>

Turn it on in **System Settings → Apple Intelligence & Siri**. Your Mac and Siri must use the same supported language, and macOS may need a few minutes to finish downloading the model.

</details>
<details>
<summary><b>Is my text private, and why does it need Accessibility?</b></summary>

Fettle has no account, no analytics, and no server of its own. With **On this Mac**, text never leaves your Mac; otherwise it goes only to the provider you chose, and credentials stay in the macOS Keychain. Accessibility is used only to copy/paste when you invoke Fettle and to read the active text box if **Underline mistakes** is on; Fettle restores your clipboard afterward. See [PRIVACY.md](PRIVACY.md) and [SECURITY.md](SECURITY.md) for details.

</details>
<details>
<summary><b>Does it cost anything?</b></summary>

Fettle and the on-device model are free. Other models are billed by your ChatGPT plan or API provider.

</details>
<details>
<summary><b>Does it run on Windows or Linux?</b></summary>

Not yet. Fettle runs on macOS 13+ on both Apple silicon and Intel Macs (Apple's on-device model requires Apple silicon and macOS 26).

</details>

## Build from source

Fettle is a native Go app built on [MyGo](https://github.com/egoist/mygo) with a small Swift bridge for macOS APIs. Apple silicon builds require Rust and Cargo to compile the [pinned](internal/dictation/revision) [TinyASR](https://github.com/dkaraush/tinyasr) library into the bridge. No speech model is bundled.

```sh
make dev       # build Fettle Dev.app, a debug copy that runs beside Fettle
make test
make install   # build Fettle.app and put it in /Applications
```

See [CONTRIBUTING.md](.github/CONTRIBUTING.md) for details and pre-commit hooks (`prek install`).

## License

[MIT](LICENSE) © Ihar Yazerski · [Privacy](PRIVACY.md) · [Security](SECURITY.md) · [Third-party licenses](THIRD_PARTY_LICENSES.md) · [Contributing](.github/CONTRIBUTING.md)

Fettle isn't affiliated with or endorsed by OpenAI or Grammarly. ChatGPT and Grammarly are trademarks of their owners. Signing in with ChatGPT uses the same sign-in as OpenAI's Codex, so it may stop working if OpenAI changes it. An API key works either way.
