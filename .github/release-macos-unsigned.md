### Opening the macOS app the first time

This release's app isn't notarised by Apple yet, so the first time you
open it macOS says it can't check it for malicious software. To open it:

1. Open **Kooper Console** once and click **Done** when macOS warns you.
2. Go to **System Settings → Privacy & Security**, scroll to
   *"Kooper Console" was blocked*, and click **Open Anyway**.
3. Open it again and confirm. macOS remembers, so you do this only once
   per version.

Or, in Terminal: `xattr -dr com.apple.quarantine "/Applications/Kooper Console.app"`.

The plain `kc` in the `darwin` archives needs the same for the terminal:
`xattr -d com.apple.quarantine kc`.
