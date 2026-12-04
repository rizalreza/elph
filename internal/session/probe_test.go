package session_test

import (
	"testing"

	"elph/internal/session"
)

func TestParseServerInfo(t *testing.T) {
	output := `hostname=web01
os=Ubuntu 24.04 LTS
kernel=6.8.0-45-generic
arch=x86_64
cpu=Intel(R) Xeon(R) CPU E5-2680 v4 @ 2.40GHz
cores=8
uptime= 10:12:01 up 12 days,  3:04,  1 user,  load average: 0.21, 0.18, 0.12
load=0.21 0.18 0.12 1/234 5678
ip=10.0.0.5
memtotal=16384000
disktotal=104857600
diskused=31457280
`
	info := session.ParseServerInfo(output)
	if info.Hostname != "web01" || info.OS != "Ubuntu 24.04 LTS" || info.Kernel != "6.8.0-45-generic" {
		t.Fatalf("host/os/kernel parsed wrong: %+v", info)
	}
	if info.CPUModel != "Intel(R) Xeon(R) CPU E5-2680 v4 @ 2.40GHz" || info.CPUCores != "8" {
		t.Fatalf("cpu parsed wrong: %+v", info)
	}
	if info.IP != "10.0.0.5" || info.MemTotalKB != 16384000 || info.DiskUsedKB != 31457280 {
		t.Fatalf("ip/mem/disk parsed wrong: %+v", info)
	}
	if info.Uptime == "" || info.Load == "" {
		t.Fatalf("uptime/load parsed wrong: %+v", info)
	}
}

func TestParseServerInfoPartial(t *testing.T) {
	info := session.ParseServerInfo("hostname=h\nos=\n")
	if info.Hostname != "h" || info.OS != "" || info.MemTotalKB != 0 {
		t.Fatalf("a partial probe should fill only what it saw: %+v", info)
	}
}

func TestParseLiveStats(t *testing.T) {
	output := `cpu=12.5
memtotal=16384000
memused=8192000
disktotal=104857600
diskused=31457280
load=1.2 0.9 0.4
uptime=up 2 days
rx=1048576
tx=2048
`
	stats := session.ParseLiveStats(output)
	if stats.CPUPercent != 12.5 {
		t.Fatalf("cpu parsed wrong: %+v", stats)
	}
	if stats.MemUsedKB != 8192000 || stats.MemTotalKB != 16384000 {
		t.Fatalf("memory parsed wrong: %+v", stats)
	}
	if stats.RxBytes != 1048576 || stats.TxBytes != 2048 {
		t.Fatalf("network parsed wrong: %+v", stats)
	}
}

func TestParseLiveStatsClampsCPU(t *testing.T) {
	if stats := session.ParseLiveStats("cpu=250"); stats.CPUPercent != 100 {
		t.Fatalf("cpu should clamp at 100, got %v", stats.CPUPercent)
	}
	if stats := session.ParseLiveStats("cpu=-5"); stats.CPUPercent != 0 {
		t.Fatalf("cpu should floor at 0, got %v", stats.CPUPercent)
	}
	if stats := session.ParseLiveStats(""); stats.CPUPercent != 0 {
		t.Fatalf("empty output should yield zero stats, got %+v", stats)
	}
}
