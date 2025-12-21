package main

import (
	"bufio"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	serverURL      = "http://srv.msk01.gigacorp.local/_stats"
	checkInterval  = 10 * time.Second
	errorThreshold = 3

	loadAvgThreshold      = 30.0
	memoryUsageThreshold  = 80.0
	diskUsageThreshold    = 90.0
	networkUsageThreshold = 90.0
	bytesInMB             = 1024 * 1024
	bitsInMbit            = 1000000
)

type ServerStats struct {
	LoadAverage      float64
	TotalMemory      int64
	UsedMemory       int64
	TotalDisk        int64
	UsedDisk         int64
	NetworkBandwidth int64
	NetworkUsage     int64
}

type Monitor struct {
	client     *http.Client
	errorCount int
}

func NewMonitor() *Monitor {
	return &Monitor{
		client: &http.Client{
			Timeout: 5 * time.Second,
		},
		errorCount: 0,
	}
}

func (m *Monitor) fetchStats() (*ServerStats, error) {
	resp, err := m.client.Get(serverURL)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP status: %d", resp.StatusCode)
	}

	scanner := bufio.NewScanner(resp.Body)
	if !scanner.Scan() {
		return nil, fmt.Errorf("empty response")
	}

	line := scanner.Text()
	parts := strings.Split(line, ",")
	if len(parts) != 7 {
		return nil, fmt.Errorf("invalid data format: expected 7 values, got %d", len(parts))
	}

	var stats ServerStats
	values := make([]int64, 7)
	for i, part := range parts {
		val, err := strconv.ParseInt(strings.TrimSpace(part), 10, 64)
		if err != nil {
			return nil, fmt.Errorf("invalid value at position %d: %v", i, err)
		}
		values[i] = val
	}

	stats.LoadAverage = float64(values[0])
	stats.TotalMemory = values[1]
	stats.UsedMemory = values[2]
	stats.TotalDisk = values[3]
	stats.UsedDisk = values[4]
	stats.NetworkBandwidth = values[5]
	stats.NetworkUsage = values[6]

	return &stats, nil
}

func (m *Monitor) checkThresholds(stats *ServerStats) {
	// Check Load Average
	if stats.LoadAverage > loadAvgThreshold {
		fmt.Printf("Load Average is too high: %.2f\n", stats.LoadAverage)
	}

	// Check Memory Usage
	if stats.TotalMemory > 0 {
		memoryPercent := float64(stats.UsedMemory) * 100 / float64(stats.TotalMemory)
		if memoryPercent > memoryUsageThreshold {
			fmt.Printf("Memory usage too high: %.2f%%\n", memoryPercent)
		}
	}

	// Check Disk Usage
	if stats.TotalDisk > 0 {
		diskPercent := float64(stats.UsedDisk) * 100 / float64(stats.TotalDisk)
		if diskPercent > diskUsageThreshold {
			freeMB := float64(stats.TotalDisk-stats.UsedDisk) / float64(bytesInMB)
			fmt.Printf("Free disk space is too low: %.2f Mb left\n", freeMB)
		}
	}

	// Check Network Usage
	if stats.NetworkBandwidth > 0 {
		networkPercent := float64(stats.NetworkUsage) * 100 / float64(stats.NetworkBandwidth)
		if networkPercent > networkUsageThreshold {
			freeMbits := float64(stats.NetworkBandwidth-stats.NetworkUsage) * 8 / float64(bitsInMbit)
			fmt.Printf("Network bandwidth usage high: %.2f Mbit/s available\n", freeMbits)
		}
	}
}

func (m *Monitor) runCheck() {
	stats, err := m.fetchStats()
	if err != nil {
		m.errorCount++
		if m.errorCount >= errorThreshold {
			fmt.Println("Unable to fetch server statistic")
		}
		return
	}

	m.errorCount = 0
	m.checkThresholds(stats)
}

func (m *Monitor) Start() {
	ticker := time.NewTicker(checkInterval)
	defer ticker.Stop()

	// Создаем канал для обработки сигналов
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	for {
		select {
		case <-ticker.C:
			m.runCheck()
		case <-sigChan:
			return // Graceful shutdown при получении сигнала
		}
	}
}

func main() {
	monitor := NewMonitor()
	monitor.Start()
}
