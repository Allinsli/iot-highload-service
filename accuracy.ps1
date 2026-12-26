$url = "http://localhost:8081/analyze"
$device = "test-" + [guid]::NewGuid().ToString("N").Substring(0,8)

$tp = $tn = $fp = $fn = $correct = $normal = 0

$sumCpu = $sumRps = $evaluated = 0

for ($i = 0; $i -lt 250; $i++) {
    $spike = ($i -ge 50 -and $i % 20 -eq 0)

    $cpu = 45 + ($i % 5) * 0.5
    $rps = 500 + ($i % 5) * 5

    if ($spike) {
        $cpu = 95
        $rps = 1100
    }

    $body = @{
        device = $device
        timestamp = (Get-Date).ToUniversalTime().ToString("o")
        cpu = $cpu
        rps = $rps
    } | ConvertTo-Json -Compress

    $a = Invoke-RestMethod -Uri $url -Method Post `
        -ContentType "application/json" -Body $body

    if (-not $a.ready) {
        continue
    }

    $sumCpu += [math]::Abs($a.forecast_cpu-$cpu)/$cpu
    $sumRps += [math]::Abs($a.forecast_rps-$rps)/$rps
    $evaluated++

    if ($spike -and $a.anomaly) { $tp++ }
    elseif ($spike -and -not $a.anomaly) { $fn++ }
    elseif (-not $spike -and $a.anomaly) { $fp++ }
    else { $tn++ }

    if ($spike) {
        Write-Host "Event $i : anomaly=$($a.anomaly), zCPU=$($a.z_cpu)"
    }
    else {
        $normal++

        if ([math]::Abs($a.forecast_cpu-$cpu)/$cpu -le 0.1 -and
            [math]::Abs($a.forecast_rps-$rps)/$rps -le 0.1) {
            $correct++
        }
    }
}

Write-Host "`n=== ANALYTICS RESULTS ==="
Write-Host "Total events: 250"
Write-Host "Warm-up: 50"
Write-Host "TP=$tp TN=$tn FP=$fp FN=$fn"
Write-Host ("Anomaly accuracy: {0:P2}" -f (($tp+$tn)/($tp+$tn+$fp+$fn)))
Write-Host ("False positive rate: {0:P2}" -f ($fp/($fp+$tn)))
Write-Host ("Forecast accuracy: {0:P2}" -f ($correct/$normal))
Write-Host ("Recall: {0:P2}" -f ($tp/($tp+$fn)))
Write-Host ("MAPE CPU: {0:P2}" -f ($sumCpu/$evaluated))
Write-Host ("MAPE RPS: {0:P2}" -f ($sumRps/$evaluated))