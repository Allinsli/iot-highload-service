package main

import (
	"math"
	"time"
)

const windowSize = 50
const threshold = 2.0

type Metric struct {
	Device    string    `json:"device"`
	Timestamp time.Time `json:"timestamp"`
	CPU       float64   `json:"cpu"`
	RPS       float64   `json:"rps"`
}

type Analysis struct {
	Metric
	Samples     int     `json:"samples"`
	ForecastCPU float64 `json:"forecast_cpu"`
	ForecastRPS float64 `json:"forecast_rps"`
	ZCPU        float64 `json:"z_cpu"`
	ZRPS        float64 `json:"z_rps"`
	Anomaly     bool    `json:"anomaly"`
	Ready       bool    `json:"ready"`
	Revision    int64   `json:"revision"`
}

func stats(values []float64, current float64) (mean, z float64) {
	if len(values) == 0 {
		return current, 0
	}

	for _, value := range values {
		mean += value
	}

	mean /= float64(len(values))

	var variance float64

	for _, value := range values {
		variance += math.Pow(value-mean, 2)
	}

	sd := math.Sqrt(variance / float64(len(values)))

	if sd > 1e-9 {
		return mean, (current - mean) / sd
	}

	if current != mean {
		return mean, math.Copysign(100, current-mean)
	}

	return mean, 0
}

func analyze(current Metric, history []Metric, rev int64) Analysis {
	cpu := make([]float64, 0, len(history))
	rps := make([]float64, 0, len(history))

	for _, metric := range history {
		cpu = append(cpu, metric.CPU)
		rps = append(rps, metric.RPS)
	}

	meanCPU, zCPU := stats(cpu, current.CPU)
	meanRPS, zRPS := stats(rps, current.RPS)

	ready := len(history) == windowSize

	return Analysis{
		Metric:      current,
		Samples:     len(history),
		ForecastCPU: meanCPU,
		ForecastRPS: meanRPS,
		ZCPU:        zCPU,
		ZRPS:        zRPS,
		Ready:       ready,
		Anomaly: ready && (math.Abs(zCPU) > threshold ||
			math.Abs(zRPS) > threshold),
		Revision: rev,
	}
}