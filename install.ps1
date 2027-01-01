# Installs or updates Agent Terminal on Windows.

# The block keeps these settings out of the user's PowerShell session.
& {
    $ErrorActionPreference = "Stop"
    $ProgressPreference = "SilentlyContinue" # The progress bar slows down downloads.

    $url = "https://github.com/rishiskhare/agent-terminal/releases/latest/download"
    if ($env:AGENT_TERMINAL_DOWNLOAD_URL) { $url = $env:AGENT_TERMINAL_DOWNLOAD_URL }
    $dir = "$env:LOCALAPPDATA\Programs\AgentTerminal"

    $system = [System.Runtime.InteropServices.RuntimeInformation]::OSArchitecture
    $arch = switch ("$system") {
        "Arm64" { "arm64" }
        "X64" { "amd64" }
        default { throw "This processor is not supported: $system" }
    }
    $archive = "agent-terminal-windows-$arch.tar.gz"

    # Windows cannot move a folder to another disk, so use the one of $dir.
    $tmp = "$env:LOCALAPPDATA\agent-terminal-install.$([guid]::NewGuid())"
    New-Item -ItemType Directory $tmp | Out-Null
    try {
        Write-Host "Downloading Agent Terminal..."
        Invoke-WebRequest -UseBasicParsing "$url/$archive" -OutFile "$tmp\$archive"
        Invoke-WebRequest -UseBasicParsing "$url/SHA256SUMS" -OutFile "$tmp\SHA256SUMS"
        $line = Get-Content "$tmp\SHA256SUMS" | Where-Object { $_.EndsWith("  $archive") }
        $actual = (Get-FileHash -Algorithm SHA256 "$tmp\$archive").Hash
        if (-not $line -or $line.Split(" ")[0] -ne $actual) {
            throw "The download is damaged. Try again."
        }
        & "$env:SystemRoot\System32\tar.exe" -xzf "$tmp\$archive" -C $tmp
        if ($LASTEXITCODE -ne 0) { throw "Could not unpack $archive." }

        # Windows can rename a program that Chrome is using, but not replace it.
        New-Item -ItemType Directory -Force $dir | Out-Null
        Remove-Item "$dir\*.old" -ErrorAction Ignore
        if (Test-Path "$dir\agent-terminal.exe") {
            Rename-Item "$dir\agent-terminal.exe" "$([guid]::NewGuid()).old"
        }
        Move-Item "$tmp\agent-terminal.exe" "$dir\agent-terminal.exe"
        if (Test-Path "$dir\extension") { Remove-Item -Recurse -Force "$dir\extension" }
        Move-Item "$tmp\extension" "$dir\extension"
    } finally {
        Remove-Item -Recurse -Force $tmp
    }

    # PowerShell's default policy blocks the .ps1 versions of npm and
    # agent-browser, but not the .cmd versions.
    if (Get-Command agent-browser.cmd -ErrorAction Ignore) {
        agent-browser.cmd upgrade
        if ($LASTEXITCODE -ne 0) {
            Write-Warning "Could not update agent-browser. Run this yourself: agent-browser upgrade"
        }
    } elseif (-not (Get-Command agent-browser -ErrorAction Ignore)) {
        Write-Host "Installing agent-browser..."
        if (Get-Command npm.cmd -ErrorAction Ignore) { npm.cmd install -g agent-browser }
        if (-not (Get-Command agent-browser -ErrorAction Ignore)) {
            Write-Warning "Could not install agent-browser. Install it, then run this again: https://agent-browser.dev"
        }
    }

    & "$dir\agent-terminal.exe" install
    if ($LASTEXITCODE -ne 0) { throw "Could not connect Agent Terminal to Chrome." }
    Write-Host @"

First installation:
  1. Open chrome://extensions and turn on Developer mode.
  2. Click "Load unpacked" and choose $dir\extension

Update: open chrome://extensions and click reload on Agent Terminal.
"@
}
