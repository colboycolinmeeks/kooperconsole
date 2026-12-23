# Kooper Console (kc) shell integration for PowerShell: 7, and the 5.1 that
# comes with Windows.
#
# kc loads this by itself. To load it in a shell kc didn't start, add to
# your $PROFILE:  if ($env:KC_NONCE) { kc integration pwsh | Out-String | Invoke-Expression }
#
# It tells kc, with escape sequences carrying the tab's secret ($KC_NONCE):
# the folder, each command as it starts and how it ended. It also lets kc
# put text on the command line (see the F12,k key below). PowerShell can't
# say what's being typed, so a mark at the end of the prompt tells kc where
# on the screen to read it.
if (-not $env:KC_NONCE -or $global:__kc) { return }

$global:__kc = @{
    Nonce     = $env:KC_NONCE
    Dir       = $env:KC_DIR
    Running   = $false
    LastPwd   = ''
    LastError = $null
    Prompt    = $function:prompt
    ReadLine  = $function:PSConsoleHostReadLine
}

function global:__kc_osc([string]$text) { "$([char]27)]7766;$($global:__kc.Nonce);$text$([char]7)" }
function global:__kc_b64([string]$text) { [Convert]::ToBase64String([Text.Encoding]::UTF8.GetBytes($text)) }

# The exit status of the command that has just ended. A cmdlet that failed
# leaves an error, and $LASTEXITCODE as the last program set it.
function global:__kc_status([bool]$ok, $code) {
    if ($ok) { return 0 }
    $err = $null
    if ($global:Error.Count) { $err = $global:Error[0] }
    $new = $err -and -not [object]::ReferenceEquals($err, $global:__kc.LastError)
    if ($new -and "$($err.FullyQualifiedErrorId)" -ne 'ProgramExitedWithNonZeroCode') { return 1 }
    if ($code) { return $code }
    return 1
}

function global:prompt {
    $ok = $?
    $code = $global:LASTEXITCODE
    $out = ''
    if ($global:__kc.Running) {
        $global:__kc.Running = $false
        $out += __kc_osc "done;$(__kc_status $ok $code)"
    }
    if ($PWD.Provider.Name -eq 'FileSystem' -and $PWD.ProviderPath -cne $global:__kc.LastPwd) {
        $global:__kc.LastPwd = $PWD.ProviderPath
        $out += __kc_osc "cwd;$(__kc_b64 $PWD.ProviderPath)"
    }
    $out += __kc_osc 'prompt;'
    # Now, not after: your prompt may write to the screen itself.
    [Console]::Write($out)
    # Your prompt sees $? and $LASTEXITCODE as they were.
    $global:LASTEXITCODE = $code
    if (-not $ok) { Write-Error 'failed' -ErrorAction Ignore }
    $text = (& $global:__kc.Prompt) -join ''
    $global:LASTEXITCODE = $code
    if (-not $text) { $text = 'PS> ' }
    $text + (__kc_osc 'input;')
}

$__kc_caps = ''
if ($global:__kc.ReadLine -and (Get-Module PSReadLine)) {
    # PowerShell calls this for each line; what it returns is run.
    function global:PSConsoleHostReadLine {
        $line = & $global:__kc.ReadLine
        if ("$line".Trim()) {
            $global:__kc.LastError = $null
            if ($global:Error.Count) { $global:__kc.LastError = $global:Error[0] }
            $global:__kc.Running = $true
            [Console]::Write((__kc_osc "cmd;$(__kc_b64 $line)"))
        }
        $line
    }

    # kc writes a request to $KC_DIR/request and types F12, k. The first line
    # says what to do:
    #   insert, line  put the rest on the command line
    #   cut           remove characters START to END of the command line
    Set-PSReadLineKeyHandler -Chord 'F12,k' -BriefDescription 'kc' -Description 'Take a request from Kooper Console' -ScriptBlock {
        $file = [IO.Path]::Combine($global:__kc.Dir, 'request')
        if (-not [IO.File]::Exists($file)) { return }
        $action, $text = [IO.File]::ReadAllText($file) -split "`n", 2
        [IO.File]::Delete($file)
        $line = ''; $cursor = 0
        [Microsoft.PowerShell.PSConsoleReadLine]::GetBufferState([ref]$line, [ref]$cursor)
        if ($action -eq 'cut') {
            [int]$start, [int]$end = $text -split ' '
            if ($start -lt $end -and $end -le $line.Length) {
                [Microsoft.PowerShell.PSConsoleReadLine]::Replace($start, $end - $start, '')
                [Microsoft.PowerShell.PSConsoleReadLine]::SetCursorPosition($start)
            }
        } elseif ($action -eq 'insert' -or $action -eq 'line') {
            if ($line.Length) { [Microsoft.PowerShell.PSConsoleReadLine]::Replace(0, $line.Length, "$text") }
            elseif ($text) { [Microsoft.PowerShell.PSConsoleReadLine]::Insert($text) }
        }
    }
    if ($global:__kc.Dir) { $__kc_caps = 'request,cut,f12' }
}
$__kc_shell = if ($PSVersionTable.PSEdition -eq 'Core') { 'pwsh' } else { 'powershell' }
[Console]::Write((__kc_osc "hello;$__kc_shell;$__kc_caps"))
