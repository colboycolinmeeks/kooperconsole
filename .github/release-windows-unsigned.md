### Opening kc.exe the first time

This release's `kc.exe` isn't code-signed yet, so the first time you open
it SmartScreen may say *Windows protected your PC*. Click **More info**,
then **Run anyway**.

If you'd like to check the download first, compare its checksum with the
one in `SHA256SUMS`. In PowerShell:
`Get-FileHash kc-@VERSION@-windows-amd64.zip`.
