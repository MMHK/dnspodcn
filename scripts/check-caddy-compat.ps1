# Caddy version compatibility probe for the dnspodcn libdns provider.
#
# This is a manual diagnostic, not part of `go test`. It creates a temporary
# module that imports Caddy's standard module set plus a thin provider wrapper
# around github.com/mmhk/dnspodcn, then builds it against each Caddy version.
#
# Usage:
#   pwsh -File scripts/check-caddy-compat.ps1
#   pwsh -File scripts/check-caddy-compat.ps1 -Versions v2.10.0,v2.11.9
#
# A PASS means Caddy compiles with libdns selected by MVS (the SDK's v1.1.1),
# which is the closest local proxy for the caddy-dnspodcn build. It does not
# call the DNSPod API.

param(
    [string[]]$Versions = @(
        'v2.9.1',
        'v2.10.0',
        'v2.10.1',
        'v2.10.2',
        'v2.11.0',
        'v2.11.1',
        'v2.11.2',
        'v2.11.3',
        'v2.11.4',
        'v2.11.5',
        'v2.11.6',
        'v2.11.7',
        'v2.11.8',
        'v2.11.9'
    )
)

$ErrorActionPreference = 'Stop'
if ($Versions.Count -eq 1 -and $Versions[0] -match ',') {
    $Versions = $Versions[0].Split(',') | ForEach-Object { $_.Trim() }
}
$repoRoot = Split-Path -Parent $PSScriptRoot
$repoRootGo = $repoRoot.Replace('\', '/')

$sdkGoMod = Get-Content (Join-Path $repoRoot 'go.mod') -Raw
$libdnsVersion = [regex]::Match($sdkGoMod, 'github\.com/libdns/libdns\s+(\S+)').Groups[1].Value
if (-not $libdnsVersion) {
    throw 'Could not find libdns version in the SDK go.mod'
}

$mainGo = @'
package main

import (
	"context"

	"github.com/caddyserver/caddy/v2"
	_ "github.com/caddyserver/caddy/v2/modules/standard"
	"github.com/libdns/libdns"
	"github.com/mmhk/dnspodcn"
)

type Provider struct{ p *dnspodcn.Provider }

var (
	_ libdns.RecordGetter   = (*Provider)(nil)
	_ libdns.RecordAppender = (*Provider)(nil)
	_ libdns.RecordSetter   = (*Provider)(nil)
	_ libdns.RecordDeleter  = (*Provider)(nil)
)

func (m *Provider) GetRecords(ctx context.Context, zone string) ([]libdns.Record, error) {
	return m.p.GetRecords(ctx, zone)
}

func (m *Provider) AppendRecords(ctx context.Context, zone string, recs []libdns.Record) ([]libdns.Record, error) {
	return m.p.AppendRecords(ctx, zone, recs)
}

func (m *Provider) SetRecords(ctx context.Context, zone string, recs []libdns.Record) ([]libdns.Record, error) {
	return m.p.SetRecords(ctx, zone, recs)
}

func (m *Provider) DeleteRecords(ctx context.Context, zone string, recs []libdns.Record) ([]libdns.Record, error) {
	return m.p.DeleteRecords(ctx, zone, recs)
}

func main() {
	_ = caddy.NewReplacer()
}
'@

$tempRoot = Join-Path ([System.IO.Path]::GetTempPath()) ("dnspodcn-caddy-compat-" + $PID)

try {
    Write-Output ("Caddy" + "`t" + "Go" + "`t" + "libdns(Caddy)" + "`t" + "libdns(build)" + "`t" + "Result")

    foreach ($version in $Versions) {
        $caddyMod = go mod download -json "github.com/caddyserver/caddy/v2@$version" | ConvertFrom-Json
        if ($LASTEXITCODE -ne 0 -or -not $caddyMod.GoMod) {
            Write-Output ("{0}`t?`t?`t?`tFAIL (download)" -f $version)
            continue
        }

        $caddyGoMod = Get-Content $caddyMod.GoMod -Raw
        $caddyGo = [regex]::Match($caddyGoMod, '(?m)^go\s+(\S+)').Groups[1].Value
        $caddyLibdns = [regex]::Match($caddyGoMod, 'github\.com/libdns/libdns\s+(\S+)').Groups[1].Value

        $dir = Join-Path $tempRoot $version
        New-Item -ItemType Directory -Force -Path $dir | Out-Null
        $goMod = @"
module caddycompat

go $caddyGo

require (
	github.com/caddyserver/caddy/v2 $version
	github.com/libdns/libdns $libdnsVersion
	github.com/mmhk/dnspodcn v0.0.0
)

replace github.com/mmhk/dnspodcn => $repoRootGo
"@
        Set-Content -Path (Join-Path $dir 'go.mod') -Value $goMod -NoNewline
        Set-Content -Path (Join-Path $dir 'main.go') -Value $mainGo -NoNewline

        Push-Location $dir
        try {
            $tidy = go mod tidy 2>&1
            if ($LASTEXITCODE -ne 0) {
                Write-Output ("{0}`t{1}`t{2}`t?`tFAIL (tidy)" -f $version, $caddyGo, $caddyLibdns)
                $tidy | Select-Object -Last 10 | ForEach-Object { Write-Output ("  " + $_) }
                continue
            }

            $resolvedLibdns = (go list -m -f '{{.Version}}' github.com/libdns/libdns).Trim()
            $build = go build ./... 2>&1
            if ($LASTEXITCODE -ne 0) {
                Write-Output ("{0}`t{1}`t{2}`t{3}`tFAIL (build)" -f $version, $caddyGo, $caddyLibdns, $resolvedLibdns)
                $build | Select-Object -Last 15 | ForEach-Object { Write-Output ("  " + $_) }
                continue
            }

            Write-Output ("{0}`t{1}`t{2}`t{3}`tPASS" -f $version, $caddyGo, $caddyLibdns, $resolvedLibdns)
        } finally {
            Pop-Location
        }
    }
} finally {
    Remove-Item -Recurse -Force $tempRoot -ErrorAction SilentlyContinue
}
