# Written by scripts/packages.sh for each release: don't edit by hand.
cask "kooper-console" do
  version "1.2.0"
  sha256 "8cd31601561f9cf9d0548d2467320357575eee73a82881ac6ba912f7ad1e6561"

  url "https://github.com/colboycolinmeeks/kooperconsole/releases/download/v#{version}/kc-#{version}-macos-app.zip"
  name "Kooper Console"
  desc "Terminal with tabs, split panes, searchable history and project scripts"
  homepage "https://github.com/colboycolinmeeks/kooperconsole"

  depends_on macos: :monterey

  app "Kooper Console.app"
  binary "#{appdir}/Kooper Console.app/Contents/MacOS/kc"

  zap trash: [
    "~/.config/kc",
    "~/.local/state/kc",
    "~/Library/Caches/kc",
    "~/Library/Preferences/com.colboycolinmeeks.kooperconsole.plist",
  ]

  caveats <<~EOS
    Kooper Console isn't notarised by Apple yet, so macOS blocks it the first
    time. Open it once, then go to System Settings > Privacy & Security and
    click Open Anyway.
  EOS
end
