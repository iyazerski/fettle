# Privacy policy

Fettle has no accounts, analytics, ads, or crash reporting. It doesn't collect data about you and has no server of its own.

## What leaves your Mac

- **On this Mac (Apple Intelligence):** nothing. Text stays on your Mac.
- **Other AI models:** the text you fix, rewrite, or translate goes directly from your Mac to the provider you chose (OpenAI if you sign in with ChatGPT, or the API URL you entered, such as OpenRouter, Ollama, or LM Studio). If you turn on **Underline mistakes** in Settings, paragraphs you edit are sent to your chosen provider when you pause typing.
- **Voice dictation (off by default):** Turning it on downloads [Ribbon 1 Clean](https://huggingface.co/OpenWhispr/ribbon-1) from Hugging Face if needed. Sten turns your speech into text on your Mac, using your custom vocabulary. Fettle doesn't save recordings or send audio or text to a provider for dictation. If you then fix, rewrite, or translate the text, the usual provider settings apply.
- **Update checks:** Fettle only contacts GitHub when you click **Check for updates** in Settings. GitHub sees your IP address, as it does for any download. See [GitHub's privacy statement](https://docs.github.com/site-policy/privacy-policies/github-general-privacy-statement).

## What stays on your Mac

- Your ChatGPT sign-in and API keys are stored in the macOS Keychain.
- Sten shares models across apps in `~/Library/Application Support/Sten/models`. It can also reuse an existing download in `~/Library/Application Support/Quill Speech/models`. Turning dictation off leaves the files in place.
- Your preferences are saved in `~/Library/Application Support/Fettle/`.
- Fettle restores your clipboard after copying and pasting.

## The website

The website is hosted on GitHub Pages and asks GitHub for the latest release tag, so GitHub sees your IP address. It sets no cookies and has no analytics.

## Questions

Open an [issue](https://github.com/iyazerski/fettle/issues), or report a privacy problem privately through [GitHub's vulnerability reporting](https://github.com/iyazerski/fettle/security/advisories/new).
