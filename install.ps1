#Requires -Version 5.0

$ErrorActionPreference = 'Stop'

# Windows PowerShell 5.1 may not offer TLS 1.2 by default, and GitHub requires it.
[Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12

# Configuration
$GithubRepo = "conormkelly/yts-cli"
$BinaryName = "yts.exe"
$InstallDir = "$env:LOCALAPPDATA\Programs\yts"

function Write-ColorOutput($ForegroundColor, $Message) {
    $fc = $host.UI.RawUI.ForegroundColor
    $host.UI.RawUI.ForegroundColor = $ForegroundColor
    Write-Output $Message
    $host.UI.RawUI.ForegroundColor = $fc
}

function Get-Architecture {
    $arch = [System.Environment]::GetEnvironmentVariable("PROCESSOR_ARCHITECTURE")
    switch ($arch) {
        "AMD64" { return "amd64" }
        "ARM64" { return "arm64" }
        default {
            Write-ColorOutput "Red" "Unsupported architecture: $arch"
            exit 1
        }
    }
}

function Get-LatestRelease {
    try {
        $releases = Invoke-RestMethod -Uri "https://api.github.com/repos/$GithubRepo/releases/latest"
        return @{
            Version = $releases.tag_name
            Assets = $releases.assets
        }
    } catch {
        Write-ColorOutput "Red" "Failed to fetch latest release: $_"
        exit 1
    }
}

function Test-Command($Name) {
    return [bool](Get-Command -Name $Name -ErrorAction SilentlyContinue)
}

function Install-YTS {
    Write-ColorOutput "Blue" "Installing YTS CLI..."
    
    # Check if already installed
    if (Test-Path "$InstallDir\$BinaryName") {
        Write-ColorOutput "Yellow" "YTS CLI is already installed. Updating..."
    }
    
    # Get system info
    $arch = Get-Architecture
    Write-Output "Detected architecture: $arch"
    
    # Get latest version
    $release = Get-LatestRelease
    $version = $release.Version
    Write-Output "Latest version: $version"
    
    # Create temp directory
    $tmpDir = New-TemporaryFile | ForEach-Object { 
        Remove-Item $_ -Force
        New-Item -ItemType Directory -Path $_ 
    }
    
    try {
        Push-Location $tmpDir
        
        # Download binary
        $assetName = "yts_windows_$arch.zip"
        $asset = $release.Assets | Where-Object { $_.name -ceq $assetName }
        $checksums = $release.Assets | Where-Object { $_.name -ceq "checksums.txt" }
        
        if (-not $asset -or -not $checksums) {
            Write-ColorOutput "Red" "No release found for Windows $arch"
            exit 1
        }
        
        Write-Output "Downloading $assetName..."
        $progressPreference = 'silentlyContinue'
        Invoke-WebRequest -UseBasicParsing -Uri $asset.browser_download_url -OutFile "yts.zip"
        Invoke-WebRequest -UseBasicParsing -Uri $checksums.browser_download_url -OutFile "checksums.txt"
        $progressPreference = 'Continue'
        
        # Refuse to install anything that doesn't match the release's checksums
        $expected = Get-Content "checksums.txt" |
            ForEach-Object { $hash, $name = $_ -split '\s+', 2; if ($name -ceq $assetName) { $hash } } |
            Select-Object -First 1
        if (-not $expected) {
            throw "No checksum listed for $assetName"
        }
        $actual = (Get-FileHash -Algorithm SHA256 -Path "yts.zip").Hash
        if ($actual -ne $expected) {
            throw "Checksum mismatch for ${assetName}: expected $expected, got $actual"
        }
        Write-Output "Checksum verified"
        
        # Extract binary
        Write-Output "Extracting..."
        Expand-Archive -Path "yts.zip" -DestinationPath "." -Force
        
        # Create installation directory
        if (-not (Test-Path $InstallDir)) {
            New-Item -ItemType Directory -Path $InstallDir -Force | Out-Null
        }
        
        # Install binary
        Write-Output "Installing to $InstallDir..."
        Copy-Item -Force -Path $BinaryName -Destination "$InstallDir\$BinaryName"
        
        # Update PATH. Read and write the registry directly: the Environment
        # class expands %VAR% entries and saves PATH as REG_SZ, which would
        # permanently flatten every variable reference in the user's PATH.
        $envKey = [Microsoft.Win32.Registry]::CurrentUser.OpenSubKey("Environment", $true)
        try {
            $userPath = [string]$envKey.GetValue("Path", "", [Microsoft.Win32.RegistryValueOptions]::DoNotExpandEnvironmentNames)
            $entries = @($userPath -split ';' | Where-Object { $_ })
            if ($entries -notcontains $InstallDir) {
                Write-Output "Updating PATH..."
                $envKey.SetValue("Path", (($entries + $InstallDir) -join ';'), [Microsoft.Win32.RegistryValueKind]::ExpandString)
                # Setting any user variable through the Environment class
                # broadcasts the change, so new terminals see the new PATH.
                [Environment]::SetEnvironmentVariable("YTS_INSTALLER_REFRESH", "1", "User")
                [Environment]::SetEnvironmentVariable("YTS_INSTALLER_REFRESH", $null, "User")
            }
        } finally {
            $envKey.Close()
        }
        
        Write-ColorOutput "Green" "YTS CLI $version has been installed successfully!"
        Write-Output "Please restart your terminal, then run 'yts --help' to get started."
        
    } catch {
        Write-ColorOutput "Red" "Installation failed: $_"
        exit 1
    } finally {
        Pop-Location
        Remove-Item -Recurse -Force $tmpDir -ErrorAction SilentlyContinue
    }
}

# Run installation
Install-YTS
