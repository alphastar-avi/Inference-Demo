$namespace = 'root/WMI'
try {
    $monitor = Get-CimInstance -Namespace $namespace -ClassName WmiMonitorBrightness |
        Where-Object Active | Select-Object -First 1
} catch {
    throw "Windows could not read laptop brightness through WMI. $($_.Exception.Message)"
}
if ($null -eq $monitor) {
    throw 'Windows found no active display with WMI brightness control.'
}

$action = $env:TOOLCALL_ACTION
if ($action -eq 'get') {
    "Built-in display brightness is $($monitor.CurrentBrightness)%."
    return
}
$amount = [int]$env:TOOLCALL_AMOUNT
$target = $amount
if ($action -eq 'step') {
    $target = [Math]::Min(100, [Math]::Max(0, [int]$monitor.CurrentBrightness + $amount))
} elseif ($action -ne 'set') {
    throw "Unsupported Windows brightness action '$action'."
}

$method = Get-CimInstance -Namespace $namespace -ClassName WmiMonitorBrightnessMethods |
    Where-Object { $_.InstanceName -eq $monitor.InstanceName } | Select-Object -First 1
if ($null -eq $method) {
    throw 'The display driver does not expose a brightness setter.'
}
$result = Invoke-CimMethod -InputObject $method -MethodName WmiSetBrightness -Arguments @{
    Timeout = [uint32]0
    Brightness = [byte]$target
}
if ($result.ReturnValue -ne 0) {
    throw "Windows rejected the brightness change (WMI result $($result.ReturnValue))."
}
"Set built-in display brightness to $target%."
