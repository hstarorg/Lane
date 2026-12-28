//go:build !unix

package provider

import (
	"os"
	"runtime"
	"time"
)

func CollectSystemInfo(workDir, runtimeVersion string) SystemInfo {
	hostname, _ := os.Hostname()
	return SystemInfo{
		Hostname:       hostname,
		OS:             runtime.GOOS,
		Arch:           runtime.GOARCH,
		CPUs:           runtime.NumCPU(),
		WorkDir:        workDir,
		RuntimeVersion: runtimeVersion,
		CollectedAt:    time.Now().UTC(),
	}
}
