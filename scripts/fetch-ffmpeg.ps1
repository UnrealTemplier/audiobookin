param()

$ErrorActionPreference = 'Stop'

$url = 'https://github.com/FFmpeg-Builds/FFmpeg-Builds/releases/download/latest/ffmpeg-n9.1-latest-win64-gpl-9.1.zip'
$scriptDir = Split-Path -Parent $MyInvocation.MyCommand.Path
$rootDir = Split-Path -Parent $scriptDir
$outputDir = Join-Path $rootDir 'internal/ffmpeg/bin'
$outputPath = Join-Path $outputDir 'ffmpeg_windows_amd64.exe.gz'

if (Test-Path -LiteralPath $outputPath) {
    $existing = Get-Item -LiteralPath $outputPath
    if (-not $existing.PSIsContainer -and $existing.Length -gt 0) {
        Write-Host "Файл $outputPath уже существует, загрузка не требуется."
        exit 0
    }
}

New-Item -ItemType Directory -Path $outputDir -Force | Out-Null
$tempDir = Join-Path ([System.IO.Path]::GetTempPath()) ("audiobookin-" + [System.Guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path $tempDir | Out-Null
$tempOutput = $null

try {
    $archivePath = Join-Path $tempDir 'ffmpeg.zip'
    Invoke-WebRequest -Uri $url -OutFile $archivePath -UseBasicParsing

    Add-Type -AssemblyName System.IO.Compression
    Add-Type -AssemblyName System.IO.Compression.FileSystem
    $zip = [System.IO.Compression.ZipFile]::OpenRead($archivePath)
    try {
        $entries = @($zip.Entries | Where-Object {
            $_.FullName -eq 'bin/ffmpeg.exe' -or $_.FullName.EndsWith('/bin/ffmpeg.exe')
        })
        if ($entries.Count -ne 1) {
            throw 'В архиве не найден единственный бинарник bin/ffmpeg.exe.'
        }
        $entry = $entries[0]
        if ($entry.FullName.StartsWith('/') -or $entry.FullName.Contains('..') -or $entry.Length -le 0) {
            throw 'Архив содержит недопустимый или пустой бинарник.'
        }

        $binaryPath = Join-Path $tempDir 'ffmpeg.exe'
        $source = $entry.Open()
        try {
            $destination = [System.IO.File]::Create($binaryPath)
            try {
                $source.CopyTo($destination)
            } finally {
                $destination.Dispose()
            }
        } finally {
            $source.Dispose()
        }
    } finally {
        $zip.Dispose()
    }

    $tempOutput = Join-Path $outputDir ('.ffmpeg_windows_amd64.' + [System.Guid]::NewGuid().ToString('N') + '.tmp')
    $input = [System.IO.File]::OpenRead($binaryPath)
    try {
        $output = [System.IO.File]::Create($tempOutput)
        try {
            $gzip = [System.IO.Compression.GzipStream]::new($output, [System.IO.Compression.CompressionLevel]::Optimal)
            try {
                $input.CopyTo($gzip)
            } finally {
                $gzip.Dispose()
            }
        } finally {
            $output.Dispose()
        }
    } finally {
        $input.Dispose()
    }

    Move-Item -LiteralPath $tempOutput -Destination $outputPath -Force
    $tempOutput = $null
} finally {
    if ($null -ne $tempOutput -and (Test-Path -LiteralPath $tempOutput)) {
        Remove-Item -LiteralPath $tempOutput -Force
    }
    if (Test-Path -LiteralPath $tempDir) {
        Remove-Item -LiteralPath $tempDir -Recurse -Force -ErrorAction SilentlyContinue
    }
}

Write-Host "Файл $outputPath создан."
