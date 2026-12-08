# Martokfile

Syntax highlighting for the `Martokfile` of
[Martok](https://github.com/lehrcode/martok): comments, output filenames,
flags, quoted strings and environment variables.

The same folder works as a VSCode extension and as a TextMate bundle for the
JetBrains IDEs.

## VSCode

Package and install the extension:

```bash
npx @vscode/vsce package
code --install-extension martokfile-0.1.0.vsix
```

Alternatively copy this folder into the extensions folder
(`%USERPROFILE%\.vscode\extensions\` on Windows, `~/.vscode/extensions/` on
Linux and macOS) and restart VSCode.

## JetBrains IDEs

Open *Settings → Editor → TextMate Bundles*, click `+` and choose this folder.
The bundled plugin *TextMate Bundles* must be enabled.
