#Requires -Version 7.0
[CmdletBinding()]
param(
    [switch]$Clean,
    [switch]$Test,
    [switch]$Package,
    [string]$Version = ''
)

$ErrorActionPreference = 'Stop'
# The script sits in Scripts\; the repository is the directory above it, which
# go and Viva both run from.
$Root = Split-Path -Parent $PSScriptRoot
$Config = Join-Path $Root 'viva.toml'
$BuildDir = Join-Path $Root 'build'
$Exe = Join-Path $BuildDir 'windows-amd64\vivaterm.exe'

if (-not (Get-Command go.exe -ErrorAction SilentlyContinue)) {
    Write-Host '  [ERR] 找不到 go.exe，请先安装 Go 1.27+。' -ForegroundColor Red
    exit 1
}
if (-not (Test-Path -LiteralPath $Config)) {
    Write-Host "  [ERR] 找不到 $Config：版本、图标与产物名都在它里面。" -ForegroundColor Red
    exit 1
}

# 版本：viva.toml 是唯一来源，-Version 只是断言。
$target = [regex]::Match((Get-Content -LiteralPath $Config -Raw), '(?m)^version\s*=\s*"([^"]+)"').Groups[1].Value
if ($target -notmatch '^\d+\.\d+\.\d+$') {
    Write-Host "  [ERR] viva.toml 的 version 要是不带 v 的三段数字（tag 去掉 v）：'$target'。" -ForegroundColor Red
    exit 1
}
if ($Version -and $Version -ne $target) {
    Write-Host "  [ERR] 版本对不上：-Version 是 $Version，viva.toml 里是 '$target'。" -ForegroundColor Red
    exit 1
}

Push-Location $Root
try {
    # 正在跑的实例占着 build 里的产物（conpty.dll 也一起被加载），Windows 会拒绝删除与覆盖：
    # 先关掉它再动手，别让 -Clean 删到一半就出错。打到 dist 的那条路不查这条。
    if (-not $Package) {
        $busy = @(Get-Process -Name 'vivaterm' -ErrorAction SilentlyContinue | Where-Object {
            try { $_.Path -eq $Exe } catch { $false }
        })
        if ($busy.Count -gt 0) {
            $ids = ($busy | ForEach-Object { $_.Id }) -join ', '
            Write-Host "  [ERR] 正在运行的 vivaterm.exe（PID $ids）占着输出文件：先关掉它的窗口再编译。" -ForegroundColor Red
            exit 1
        }
    }

    if ($Clean -and (Test-Path -LiteralPath $BuildDir)) {
        # 便携模式的设置、会话与日志就写在 build\<os>-<arch>\data\ 里（ADR-83）：
        # 只删产物，留着它，否则 -Clean 会顺手删掉用户改过的配置与日志。
        Get-ChildItem -LiteralPath $BuildDir -Directory -Filter windows-amd64 -Force | ForEach-Object {
            Get-ChildItem -LiteralPath $_.FullName -Force |
                Where-Object { $_.Name -ne 'data' } |
                Remove-Item -Recurse -Force
        }

    }

    if ($Test) {
        $sources = @(Get-ChildItem -File -Filter '*.go' | ForEach-Object { $_.FullName })
        $unformatted = @(& gofmt -l @sources internal locales tools legacy)
        if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
        if ($unformatted.Count -gt 0) {
            Write-Host '  [ERR] 需要 gofmt：' -ForegroundColor Red
            $unformatted | ForEach-Object { Write-Host "        $_" -ForegroundColor Red }
            exit 1
        }
        & go vet ./...
        if ($LASTEXITCODE -ne 0) { Write-Host '  [ERR] go vet 失败。' -ForegroundColor Red; exit $LASTEXITCODE }
        # ./... 而不是 ./internal/...：locales 的覆盖测试也在 CI 里跑，本地不该少这一份。
        & go run ./tools/ghostty
        if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
        & go test ./...
        if ($LASTEXITCODE -ne 0) { Write-Host '  [ERR] 测试失败。' -ForegroundColor Red; exit $LASTEXITCODE }
    }

    $outputRoot = if ($Package) { 'dist' } else { 'build' }
    $Exe = Join-Path $Root "$outputRoot/windows-amd64/vivaterm.exe"
    & go run ./tools/vivabuild -target windows -arch amd64 -out $outputRoot
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
} finally {
    Pop-Location
}

$size = [math]::Round((Get-Item -LiteralPath $Exe).Length / 1MB, 2)
# exe 属性里的版本来自 viva.toml；读回来对账，免得产物自称的版本与文件里写的不是一回事。
$fileVersion = (Get-Item -LiteralPath $Exe).VersionInfo.FileVersion
if ($fileVersion -ne $target) {
    Write-Host "  [ERR] exe 属性里的版本是 '$fileVersion'，viva.toml 是 '$target'：查有没有别的 .syso 占了资源，或者重新打包。" -ForegroundColor Red
    exit 1
}
Write-Host "  [OK] $Exe v$target ($size MB)" -ForegroundColor Green
