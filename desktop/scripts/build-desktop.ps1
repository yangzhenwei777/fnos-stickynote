# build-desktop.ps1 —— Windows 桌面发布构建（方案 A 轻量绿色版 · 单一构建事实源）
#
# 本地与 CI desktop job 共用本脚本（禁双源）。职责：
#   1) VITE_DESKTOP 前端构建（web → dist-desktop）并镜像进 desktop/frontend/dist
#   2) 图标结构门禁（1024² appicon.png + 含 256 PNG 帧 icon.ico）
#   3) wails.json productVersion 与 VERSION 对齐（exe 属性面板可见）
#   4) wails build -trimpath + -ldflags 版本注入（main.Version）
#   5) 默认产出：**轻量绿色版 portable zip（~7.8 MB，走系统 WebView2 + 启动安全模式自愈）**
#      - 可选 [-PackRuntimeOnly]：仅生成经过完整 W3-D7 裁剪校验的独立兼容内核包 webview2-runtime-<ver>.tar.xz
#      - 可选 [-BundleWebView2]：将裁剪后的兼容内核包一并打入 zip（离线/内网全包形态）
#      - 历史开关 [-RequireNSIS]：已退役（2026-10-13），仅追溯用途
#   6) 发布 gate 断言：exe -version 回读 == VERSION；zip 结构与体积断言；产物 sha256 落 SHA256SUMS.txt
#
# 用法：
#   powershell -NoProfile -ExecutionPolicy Bypass -File desktop\scripts\build-desktop.ps1
#   powershell -NoProfile -ExecutionPolicy Bypass -File desktop\scripts\build-desktop.ps1 -PackRuntimeOnly
# 环境要求：go 1.26.12、node 22+、wails CLI v2.16.0 钉版（go install github.com/wailsapp/wails/v2/cmd/wails@v2.16.0）

param(
    [switch]$RequireNSIS,
    [switch]$BundleWebView2,
    [switch]$PackRuntimeOnly,
    [switch]$ForceRepackRuntime
)
$ErrorActionPreference = 'Stop'

$Desktop = Split-Path -Parent (Split-Path -Parent $PSCommandPath)
$Root    = Split-Path -Parent $Desktop
$Web     = Join-Path $Root 'web'
$Ver     = (Get-Content (Join-Path $Root 'VERSION') -Raw).Trim()
$bin     = Join-Path $Desktop 'build\bin'
$outDir  = Join-Path $Desktop 'build\release'
New-Item -ItemType Directory -Force -Path $bin | Out-Null
New-Item -ItemType Directory -Force -Path $outDir | Out-Null

# v2.8.2-1：构建前自动清扫上次异常中断遗留的 .webview2-runtime.tmp-* / .old-* 临时目录
Get-ChildItem -LiteralPath $bin -Force -ErrorAction SilentlyContinue | Where-Object {
    $_.PSIsContainer -and ($_.Name -like '.webview2-runtime.tmp-*' -or $_.Name -like '.webview2-runtime.old-*')
} | Remove-Item -Recurse -Force -ErrorAction SilentlyContinue

# 独立兼容内核包（Fixed Version）基线配置：用于 -PackRuntimeOnly 或 -BundleWebView2。
$WV2_VERSION = '156.0.4314.50'
$WV2_BLOAT_DIRS = @(
    'WidevineCdm',
    'ResiliencyLinks',
    'Installer',
    'EBWebView\x86',
    'VisualElements',
    'BHO',
    'edge_game_assist'
)
$WV2_BLOAT_PREFIXES = @(
    'webview2-runtime/WidevineCdm/',
    'webview2-runtime/ResiliencyLinks/',
    'webview2-runtime/Installer/',
    'webview2-runtime/EBWebView/x86/',
    'webview2-runtime/VisualElements/',
    'webview2-runtime/BHO/',
    'webview2-runtime/edge_game_assist/'
)

function Get-Wv2Version([string]$dir) {
    $exe = Join-Path $dir 'msedgewebview2.exe'
    if (-not (Test-Path $exe)) { return '' }
    return (Get-Item $exe).VersionInfo.FileVersion
}

function Test-Wv2XzClean([string]$path, [string]$ver) {
    if (-not (Test-Path $path)) { return $false }
    if ((Get-Item $path).Length -lt 80MB) { return $false }
    $tar = Join-Path $env:SystemRoot 'System32\tar.exe'
    if (-not (Test-Path $tar)) { return $false }
    $entries = @(& $tar -tJf $path 2>$null)
    if ($LASTEXITCODE -ne 0 -or $entries.Count -eq 0) { return $false }
    $hasManifest = $entries | Where-Object { $_ -match ("^webview2-runtime/" + [regex]::Escape($ver) + "\.manifest$") }
    if (-not $hasManifest) { return $false }
    foreach ($prefix in $WV2_BLOAT_PREFIXES) {
        $leaked = $entries | Where-Object { $_.StartsWith($prefix, [System.StringComparison]::OrdinalIgnoreCase) }
        if ($leaked) {
            Write-Host "  [runtime] cached archive contains un-trimmed bloat ($prefix) -> will repack"
            return $false
        }
    }
    return $true
}

function Resolve-Wv2Source([string]$ver) {
    $candidates = @()
    if ($env:STICKYNOTE_WV2_SRC) { $candidates += $env:STICKYNOTE_WV2_SRC }
    $candidates += (Join-Path $env:LOCALAPPDATA ("StickyNoteBuildCache\webview2-runtime-" + $ver))
    $pf86 = ${env:ProgramFiles(x86)}
    if ($pf86) { $candidates += (Join-Path $pf86 ("Microsoft\EdgeWebView\Application\" + $ver)) }
    $candidates += (Join-Path $Desktop 'build\webview2-runtime')
    $candidates += (Join-Path $Desktop 'build\bin\webview2-runtime')

    foreach ($c in $candidates) {
        if (-not $c) { continue }
        $v = Get-Wv2Version $c
        if ($v -eq $ver) { return $c }
        if ($v) { Write-Host "  skip webview2 source $c (version $v != $ver)" }
    }
    return $null
}

function Build-PinnedRuntimeArchive([string]$destXz, [string]$ver, [bool]$forceRepack) {
    if (-not $forceRepack -and (Test-Wv2XzClean $destXz $ver)) {
        Write-Host ("  reusing clean trimmed runtime archive: {0} ({1} MB)" -f $destXz, [math]::Round((Get-Item $destXz).Length / 1MB, 1))
        return $true
    }
    $wv2Src = Resolve-Wv2Source $ver
    if (-not $wv2Src) { return $false }
    Write-Host "  webview2-runtime source = $wv2Src (v$ver)"
    Write-Host "  trimming Locales (keep zh-CN/en-US) + removing Evergreen bloat dirs -> tar.xz ..."
    $trim = Join-Path $env:TEMP ("wv2-trim-" + [guid]::NewGuid().ToString('N'))
    $stageRt = Join-Path $trim 'webview2-runtime'
    New-Item -ItemType Directory -Force -Path $stageRt | Out-Null
    try {
        robocopy $wv2Src $stageRt /MIR /NFL /NDL /NJH /NJS | Out-Null
        if ($LASTEXITCODE -ge 8) { throw "webview2-runtime copy failed rc=$LASTEXITCODE" }
        $loc = Join-Path $stageRt 'Locales'
        Get-ChildItem $loc -Exclude 'zh-CN.pak', 'en-US.pak' -ErrorAction SilentlyContinue | Remove-Item -Recurse -Force
        foreach ($bloat in $WV2_BLOAT_DIRS) {
            Remove-Item -Recurse -Force (Join-Path $stageRt $bloat) -ErrorAction SilentlyContinue
        }
        $trimmedBytes = (Get-ChildItem $stageRt -Recurse -File | Measure-Object Length -Sum).Sum
        Write-Host ("  trimmed unpacked size = {0} MB" -f [math]::Round($trimmedBytes / 1MB, 1))
        if (Test-Path $destXz) { Remove-Item -Force $destXz }
        & "$env:SystemRoot\System32\tar.exe" -cJf $destXz -C $trim webview2-runtime
        if ($LASTEXITCODE -ne 0) { throw "runtime tar.xz pack failed rc=$LASTEXITCODE" }
    } finally {
        Remove-Item -Recurse -Force $trim -ErrorAction SilentlyContinue
    }
    if (-not (Test-Wv2XzClean $destXz $ver)) {
        throw "打包后的兼容内核归档校验失败（版本不符或仍含未裁剪冗余目录）：$destXz"
    }
    Write-Host ("  clean runtime archive ready: {0} ({1} MB)" -f $destXz, [math]::Round((Get-Item $destXz).Length / 1MB, 1))
    return $true
}

if ($PackRuntimeOnly) {
    Write-Host "== pack standalone WebView2 runtime v$WV2_VERSION =="
    $standaloneXz = Join-Path $outDir ("webview2-runtime-$WV2_VERSION.tar.xz")
    $ok = Build-PinnedRuntimeArchive $standaloneXz $WV2_VERSION $true
    if (-not $ok) {
        throw "未找到 v$WV2_VERSION WebView2 源目录（请设置 STICKYNOTE_WV2_SRC 或确保 build\webview2-runtime / build\bin\webview2-runtime 在位）"
    }
    $hash = (Get-FileHash $standaloneXz -Algorithm SHA256).Hash.ToLower()
    $sumFile = Join-Path $outDir ("webview2-runtime-$WV2_VERSION-SHA256SUMS.txt")
    $line = "{0}  {1}" -f $hash, (Split-Path $standaloneXz -Leaf)
    Set-Content -Path $sumFile -Value $line -Encoding ASCII
    Write-Host "  $line"
    Write-Host "== standalone runtime pack done: $standaloneXz =="
    exit 0
}

Write-Host "== build-desktop v$Ver (mode: $(if ($BundleWebView2) { 'bundled-webview2' } else { 'slim-portable / Plan A' })) =="

# 1) 前端（VITE_DESKTOP）
Push-Location $Web
npm.cmd run build:desktop | Out-Null
if ($LASTEXITCODE -ne 0) { throw "vite build:desktop failed" }
Pop-Location
$src = Join-Path $Web 'dist-desktop'
$dst = Join-Path $Desktop 'frontend\dist'
robocopy $src $dst /MIR /NFL /NDL /NJH /NJS | Out-Null
if ($LASTEXITCODE -ge 8) { throw "dist mirror failed rc=$LASTEXITCODE" }
# SW 关断断言（v20 §120）：桌面 index.html 不得含 Service Worker 注册注入
$idx = Get-Content (Join-Path $dst 'index.html') -Raw
if ($idx -match 'serviceWorker|registerSW') { throw "desktop dist 含 SW 注册（§120 违例）" }
Write-Host "  dist ok (SW-disabled verified)"

# 2.5) 图标门禁（v21.140）：结构断言（appicon 1024² + icon.ico 含 256 PNG 帧）
if (-not (Test-Path (Join-Path $Desktop 'build\appicon.png'))) { throw "缺 desktop\build\appicon.png（Wails 图标源头）" }
$icoPath = Join-Path $Desktop 'build\windows\icon.ico'
if (-not (Test-Path $icoPath)) { throw "缺 desktop\build\windows\icon.ico（exe 与 NSIS 图标来源）" }
Add-Type -AssemblyName System.Drawing
$appIconPath = Join-Path $Desktop 'build\appicon.png'
$ap = [System.Drawing.Image]::FromFile($appIconPath)
try {
    if ($ap.Width -ne 1024 -or $ap.Height -ne 1024) {
        throw "appicon.png 应为 1024x1024，实际 $($ap.Width)x$($ap.Height)"
    }
} finally { $ap.Dispose() }
$icoBytes = [System.IO.File]::ReadAllBytes($icoPath)
if ($icoBytes.Length -lt 22) { throw "icon.ico 过小（$($icoBytes.Length) B），不是有效 ICO" }
$reserved = [System.BitConverter]::ToUInt16($icoBytes, 0)
$type     = [System.BitConverter]::ToUInt16($icoBytes, 2)
$count    = [System.BitConverter]::ToUInt16($icoBytes, 4)
if ($reserved -ne 0 -or $type -ne 1) { throw "icon.ico 头非法（reserved=$reserved type=$type）" }
if ($count -lt 5) { throw "icon.ico 帧数过少（$count）——小图标会糊" }
$has256 = $false
$nonPng = 0
for ($i = 0; $i -lt $count; $i++) {
    $e = 6 + $i * 16
    $w = [int]$icoBytes[$e]; if ($w -eq 0) { $w = 256 }
    if ($w -ge 256) { $has256 = $true }
    $off = [System.BitConverter]::ToUInt32($icoBytes, $e + 12)
    if ($off + 8 -gt $icoBytes.Length) { throw "icon.ico 第 $i 帧偏移越界" }
    $isPng = ($icoBytes[$off] -eq 0x89 -and $icoBytes[$off+1] -eq 0x50 -and $icoBytes[$off+2] -eq 0x4E -and $icoBytes[$off+3] -eq 0x47)
    if (-not $isPng) { $nonPng++ }
}
if (-not $has256) { throw "icon.ico 无 256 帧——任务栏/资源管理器大图标视图会糊" }
if ($nonPng -gt 0) { throw "icon.ico 有 $nonPng 帧不是 PNG 压缩帧" }
Write-Host "  icons ok (appicon 1024x1024, icon.ico $count frames all PNG, has 256)"

# 2) wails.json productVersion 对齐（显式无 BOM UTF-8 读写）
$wj = Join-Path $Desktop 'wails.json'
$cfg = [System.IO.File]::ReadAllText($wj, [System.Text.Encoding]::UTF8) | ConvertFrom-Json
$cfg.info.productVersion = $Ver
$json = $cfg | ConvertTo-Json -Depth 8
[System.IO.File]::WriteAllText($wj, $json, (New-Object System.Text.UTF8Encoding($false)))

# 3) 可选 WebView2 钉版 runtime 打包（仅在显式 -BundleWebView2 时执行；方案 A 默认轻量模式跳过）
$xzPath = Join-Path $bin 'webview2-runtime.tar.xz'
$xzReady = $false
if ($BundleWebView2) {
    $xzReady = Build-PinnedRuntimeArchive $xzPath $WV2_VERSION ([bool]$ForceRepackRuntime)
    if (-not $xzReady) {
        throw "指定了 -BundleWebView2 但未找到 v$WV2_VERSION WebView2 源目录"
    }
    if ($RequireNSIS) {
        $binRt = Join-Path $bin 'webview2-runtime'
        Remove-Item -Recurse -Force $binRt -ErrorAction SilentlyContinue
        & "$env:SystemRoot\System32\tar.exe" -xf $xzPath -C $bin
        if ($LASTEXITCODE -ne 0 -or -not (Test-Path (Join-Path $binRt 'msedgewebview2.exe'))) {
            throw "runtime 解回 build\bin 失败 rc=$LASTEXITCODE"
        }
    }
} else {
    Write-Host "  WebView2 policy: slim portable (system Evergreen + crash guard + optional external runtime pack)"
}

# 4) wails 构建（沙箱隔离 bindings 生成，禁止模态弹窗锁死构建；兼容预发布版 -testN 的 Windows PE file_version）
$infoJsonPath = Join-Path $Desktop 'build\windows\info.json'
$infoJsonOrig = $null
$numericVer = if ($Ver -match '^(\d+\.\d+\.\d+)') { $Matches[1] } else { '0.0.0' }
if ($Ver -ne $numericVer -and (Test-Path $infoJsonPath)) {
    $infoJsonOrig = [System.IO.File]::ReadAllText($infoJsonPath, [System.Text.Encoding]::UTF8)
    $patchedInfo = $infoJsonOrig.Replace('"file_version": "{{.Info.ProductVersion}}"', "`"file_version`": `"$numericVer`"")
    [System.IO.File]::WriteAllText($infoJsonPath, $patchedInfo, (New-Object System.Text.UTF8Encoding($false)))
}
$buildSandbox = Join-Path $env:TEMP ("sn-build-sbx-" + [guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Force -Path $buildSandbox | Out-Null
$env:STICKYNOTE_PROFILE_DIR = $buildSandbox
$env:STICKYNOTE_NO_DIALOG = '1'
Push-Location $Desktop
try {
    $nsis = @()
    $makensis = Get-Command makensis -ErrorAction SilentlyContinue
    if ($RequireNSIS) {
        if (-not $makensis) { throw "-RequireNSIS 但 makensis 不在 PATH" }
        $nsis = @('-nsis')
        Write-Host "  [warn] -RequireNSIS：正在构建已退役的 NSIS 安装器（仅历史追溯用）"
    }
    wails build -s -trimpath @nsis "-ldflags=-s -w -X main.Version=$Ver"
    if ($LASTEXITCODE -ne 0) { throw "wails build failed" }
} finally {
    Pop-Location
    Remove-Item Env:\STICKYNOTE_PROFILE_DIR -ErrorAction SilentlyContinue
    Remove-Item Env:\STICKYNOTE_NO_DIALOG -ErrorAction SilentlyContinue
    Remove-Item -Recurse -Force $buildSandbox -ErrorAction SilentlyContinue
    if ($null -ne $infoJsonOrig) {
        [System.IO.File]::WriteAllText($infoJsonPath, $infoJsonOrig, (New-Object System.Text.UTF8Encoding($false)))
    }
}

# 5) 产物与 gate 断言
$exe = Join-Path $bin 'sticky-note-desktop.exe'
$vout = Join-Path $env:TEMP ("snver-" + [guid]::NewGuid().ToString('N') + '.txt')
Start-Process -FilePath $exe -ArgumentList '-version' -Wait -NoNewWindow -RedirectStandardOutput $vout | Out-Null
$got = (Get-Content $vout -Raw -ErrorAction SilentlyContinue).Trim()
Remove-Item $vout -Force -ErrorAction SilentlyContinue
if ("$got" -ne $Ver) { throw "版本注入断言失败: exe=[$got] want=[$Ver]" }
Write-Host "  exe -version == $Ver OK"

$base = "sticky-note-desktop-$Ver-windows-amd64"
$zip = Join-Path $outDir "$base.zip"
if (Test-Path $zip) { Remove-Item $zip -Force }
$zipItems = @($exe)
if ($BundleWebView2 -and $xzReady) { $zipItems += $xzPath }
$portableFlag = Join-Path $outDir 'portable.mode'
Set-Content -Path $portableFlag -Value "portable build: all data is kept in .\sticky-note-data\ — delete this folder and the exe to remove every local trace." -Encoding ASCII
$zipItems += $portableFlag
$zipItems += (Join-Path $Root 'LICENSE')
$zipItems += (Join-Path $Root 'NOTICE')

Add-Type -AssemblyName System.IO.Compression.FileSystem
$zw = [System.IO.Compression.ZipFile]::Open($zip, [System.IO.Compression.ZipArchiveMode]::Create)
try {
    foreach ($item in $zipItems) {
        $leaf = Split-Path $item -Leaf
        $lvl = if ($leaf -ieq 'webview2-runtime.tar.xz') {
            [System.IO.Compression.CompressionLevel]::NoCompression
        } else {
            [System.IO.Compression.CompressionLevel]::Optimal
        }
        [void][System.IO.Compression.ZipFileExtensions]::CreateEntryFromFile($zw, $item, $leaf, $lvl)
    }
} finally {
    $zw.Dispose()
}

# 6) zip 结构与体积门禁
$zr = [System.IO.Compression.ZipFile]::OpenRead($zip)
try {
    $names = @($zr.Entries | ForEach-Object { $_.FullName })
    foreach ($req in @('sticky-note-desktop.exe', 'portable.mode', 'LICENSE', 'NOTICE')) {
        if ($names -notcontains $req) { throw "zip 缺少必需条目: $req" }
    }
    $rtEntry = $zr.Entries | Where-Object { $_.FullName -eq 'webview2-runtime.tar.xz' }
    if ($BundleWebView2) {
        if (-not $rtEntry) { throw "bundled 模式 zip 未包含 webview2-runtime.tar.xz" }
        if ($rtEntry.Length -lt 80MB) { throw "zip 内 runtime 体积异常：$($rtEntry.Length) B < 80MB" }
        Write-Host ("  zip bundled runtime gate OK: webview2-runtime.tar.xz = {0} MB" -f [math]::Round($rtEntry.Length / 1MB, 1))
    } else {
        if ($rtEntry) { throw "方案 A 轻量 zip 不应包含 webview2-runtime.tar.xz" }
        $zipLen = (Get-Item $zip).Length
        if ($zipLen -gt 30MB) { throw "轻量 zip 体积异常：$([math]::Round($zipLen / 1MB, 2)) MB > 30MB" }
        Write-Host ("  zip slim portable gate OK: {0} MB (no bundled runtime)" -f [math]::Round($zipLen / 1MB, 2))
    }
} finally {
    $zr.Dispose()
}

$sums = Join-Path $outDir "$base-SHA256SUMS.txt"
$lines = @((Get-FileHash $zip -Algorithm SHA256 | ForEach-Object { "{0}  {1}" -f $_.Hash.ToLower(), (Split-Path $zip -Leaf) }))
$installerSrc = @(Get-ChildItem (Join-Path $bin '*-installer.exe') -ErrorAction SilentlyContinue)
if ($RequireNSIS -and $installerSrc.Count -eq 0) { throw "-RequireNSIS 已指定但 build/bin 无 *-installer.exe 产物" }
if ($RequireNSIS -and $installerSrc.Count -gt 0) {
    $inst = Join-Path $outDir "$base-installer.exe"
    Move-Item $installerSrc[0].FullName $inst -Force
    $lines += (Get-FileHash $inst -Algorithm SHA256 | ForEach-Object { "{0}  {1}" -f $_.Hash.ToLower(), (Split-Path $inst -Leaf) })
}
Set-Content -Path $sums -Value $lines -Encoding ASCII
Get-Content $sums | ForEach-Object { Write-Host "  $_" }
Write-Host "== build-desktop done: $outDir =="
