//go:build unix

package provider

import (
	"bufio"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// CollectSystemInfo gathers lightweight host CPU, memory (Linux /proc/meminfo), and disk stats.
func CollectSystemInfo(workDir, runtimeVersion string) SystemInfo {
	hostname, _ := os.Hostname()
	info := SystemInfo{
		Hostname:       hostname,
		OS:             runtime.GOOS,
		Arch:           runtime.GOARCH,
		CPUs:           runtime.NumCPU(),
		WorkDir:        workDir,
		RuntimeVersion: runtimeVersion,
		CollectedAt:    time.Now().UTC(),
	}

	diskPath := existingDiskPath(workDir)
	if diskPath != "" {
		var st syscall.Statfs_t
		if err := syscall.Statfs(diskPath, &st); err == nil && st.Bsize > 0 {
			bsize := uint64(st.Bsize)
			info.DiskPath = diskPath
			info.DiskTotalBytes = st.Blocks * bsize
			info.DiskFreeBytes = st.Bavail * bsize
		}
	}

	info.MemTotalBytes, info.MemAvailBytes = readProcMemInfo()
	return info
}

func existingDiskPath(workDir string) string {
	cur := strings.TrimSpace(workDir)
	if cur != "" {
		if abs, err := filepath.Abs(cur); err == nil {
			cur = abs
		}
		for cur != "" && cur != "/" {
			if _, err := os.Stat(cur); err == nil {
				return cur
			}
			parent := filepath.Dir(cur)
			if parent == cur {
				break
			}
			cur = parent
		}
	}
	return "/"
}

func readProcMemInfo() (totalBytes uint64, availBytes uint64) {
	f, err := os.Open("/proc/meminfo")
	if err != nil {
		return 0, 0
	}
	defer func() { _ = f.Close() }()

	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		switch {
		case strings.HasPrefix(line, "MemTotal:"):
			totalBytes = parseMemInfoKB(line) * 1024
		case strings.HasPrefix(line, "MemAvailable:"):
			availBytes = parseMemInfoKB(line) * 1024
		}
		if totalBytes > 0 && availBytes > 0 {
			break
		}
	}
	return totalBytes, availBytes
}

func parseMemInfoKB(line string) uint64 {
	fields := strings.Fields(line)
	if len(fields) < 2 {
		return 0
	}
	v, err := strconv.ParseUint(fields[1], 10, 64)
	if err != nil {
		return 0
	}
	return v
}
