$appName = $env:TOOLCALL_APP_NAME
$apps = @(Get-StartApps | Where-Object { $_.Name -eq $appName } | Sort-Object AppID -Unique)
if ($apps.Count -eq 0) {
    throw "No Start menu app is named '$appName'. Use its display name."
}
if ($apps.Count -gt 1) {
    throw "More than one Start menu app is named '$appName'."
}

$app = $apps[0]
if ([string]::IsNullOrWhiteSpace($app.AppID) -or $app.AppID.Contains('"')) {
    throw "Windows did not return a usable AppID for '$appName'."
}
$explorer = Join-Path ([Environment]::GetFolderPath('Windows')) 'explorer.exe'
$target = '"shell:AppsFolder\{0}"' -f $app.AppID
Start-Process -FilePath $explorer -ArgumentList $target
"Requested launch of $($app.Name)."
