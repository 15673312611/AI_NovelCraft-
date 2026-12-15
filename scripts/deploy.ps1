param([switch]$Rollback)
$ErrorActionPreference = 'Stop'
Set-Location (Split-Path $PSScriptRoot -Parent)
$c = Get-Content "$PSScriptRoot/deploy.local.json" -Raw -Encoding UTF8 | ConvertFrom-Json
$target = [string]$c.target
$dir = [string]$c.dir
if ($target -cnotmatch '\A[a-zA-Z0-9_][a-zA-Z0-9_.@-]*\z' -or $dir -cnotmatch '\A/[a-zA-Z0-9_./-]+\z' -or $dir.Contains('..')) {
    throw '请检查 scripts/deploy.local.json 中的地址和目录'
}
$options = @('-i', "$HOME/.ssh/novel_deploy", '-o', 'IdentitiesOnly=yes', '-o', 'BatchMode=yes', '-o', 'ConnectTimeout=12')
function Invoke-RemoteStep([string]$command) {
    & ssh @options $target "cd '$dir/.novel' && $command"
    if ($LASTEXITCODE -ne 0) { throw '远程操作失败，请检查上方错误和宝塔日志。' }
}
function Send-ReleaseFile([string]$file, [string]$name) {
    & scp @options -C $file "${target}:$dir/.novel/$name"
    if ($LASTEXITCODE -ne 0) { throw '上传失败' }
}
$lock = [IO.File]::Open((Join-Path $PSScriptRoot 'deploy.local.lock'),'OpenOrCreate','ReadWrite','None')
try {
    if ($Rollback) {
        Invoke-RemoteStep './novel-launch switch rollback'
        Write-Host '已切回上一版。'
        exit 0
    }
    $mode = Invoke-RemoteStep 'test -w . && if test -f current; then test -S launch.sock && echo running; else echo init; fi'
    $mode = @($mode)[-1]
    if ($mode -notin @('running','init')) { throw '请检查宝塔启动设置' }
    & "$PSScriptRoot/package-backend-go-linux.ps1" -Arch amd64 -PackageName novel-release
    $file = 'dist/novel-release/novel-backend-go'
    $hash = (Get-FileHash $file -Algorithm SHA256).Hash.ToLowerInvariant()
    Send-ReleaseFile $file "$hash.part"
    Invoke-RemoteStep "echo '$hash  $hash.part' | sha256sum -c - && chmod 750 $hash.part && setfacl -m u:www:rx $hash.part && mv -f $hash.part $hash"
    if ($mode -eq 'init') {
        Push-Location backend-go
        $old = $env:GOOS,$env:GOARCH,$env:CGO_ENABLED
        try {
            $env:GOOS='linux'
            $env:GOARCH='amd64'
            $env:CGO_ENABLED='0'
            go build -trimpath -ldflags '-s -w' -o ../dist/novel-launch ./cmd/novel-launch
            if ($LASTEXITCODE -ne 0) { throw '启动器构建失败' }
        } finally {
            $env:GOOS,$env:GOARCH,$env:CGO_ENABLED=$old
            Pop-Location
        }
        $sum = (Get-FileHash dist/novel-launch -Algorithm SHA256).Hash.ToLowerInvariant()
        Send-ReleaseFile 'dist/novel-launch' 'launch.part'
        Invoke-RemoteStep "test ! -e current && echo '$sum  launch.part' | sha256sum -c - && chmod 750 launch.part && setfacl -m u:www:rx launch.part && mv launch.part novel-launch && echo '$hash' > current && chmod 640 current && setfacl -m u:www:r current"
        Write-Host "首次上传完成。等旧任务结束，在宝塔把 Go 项目的可执行文件改为 $dir/.novel/novel-launch，保持用户 www 和端口 8080，重启一次。"
    } else {
        Invoke-RemoteStep "./novel-launch switch $hash"
        Write-Host '更新成功。'
    }
} finally { $lock.Dispose() }
