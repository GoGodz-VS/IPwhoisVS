# Сборка ipwhois на Windows: локальный запуск + релиз linux/amd64 для VPS.
# Запуск: powershell -File build.ps1
# Путь к Go определяется так: 1) env IPWHOIS_GO, 2) портативный tools\go этого
# проекта, 3) go из PATH.
$ErrorActionPreference = 'Stop'

$candidates = @(
	$env:IPWHOIS_GO,
	'..\tools\go\bin\go.exe',
	'go'
)
$go = $candidates | Where-Object { $_ -and (Get-Command $_ -ErrorAction SilentlyContinue) } | Select-Object -First 1
if (-not $go) { throw 'Go не найден: задайте IPWHOIS_GO или установите Go 1.27+' }

$outDir = Join-Path $PSScriptRoot 'build'
New-Item -ItemType Directory -Force -Path $outDir | Out-Null

# Чистый статический бинарник: без CGO, без отладочных таблиц, с обрезкой путей.
$env:CGO_ENABLED = '0'

# 1) Релиз под Linux (amd64)
$env:GOOS = 'linux'; $env:GOARCH = 'amd64'
& $go build -trimpath -ldflags '-s -w' -o (Join-Path $outDir 'ipwhois') .
if ($LASTEXITCODE -ne 0) { throw "сборка linux провалилась" }

# 2) Локальный запуск для текущей ОС (проверка на этой машине)
Remove-Item Env:GOOS, Env:GOARCH -ErrorAction SilentlyContinue
& $go build -trimpath -ldflags '-s -w' -o (Join-Path $outDir 'ipwhois.exe') .
if ($LASTEXITCODE -ne 0) { throw "сборка windows провалилась" }

Get-ChildItem $outDir | Format-Table Name, Length -AutoSize
