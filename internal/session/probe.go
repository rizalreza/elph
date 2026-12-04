package session

import (
	"strconv"
	"strings"
)

type ServerInfo struct {
	Hostname    string `json:"hostname"`
	OS          string `json:"os"`
	Kernel      string `json:"kernel"`
	Arch        string `json:"arch"`
	CPUModel    string `json:"cpuModel"`
	CPUCores    string `json:"cpuCores"`
	Uptime      string `json:"uptime"`
	Load        string `json:"load"`
	IP          string `json:"ip"`
	MemTotalKB  int64  `json:"memTotalKB"`
	DiskTotalKB int64  `json:"diskTotalKB"`
	DiskUsedKB  int64  `json:"diskUsedKB"`
}

type LiveStats struct {
	CPUPercent  float64 `json:"cpuPercent"`
	MemUsedKB   int64   `json:"memUsedKB"`
	MemTotalKB  int64   `json:"memTotalKB"`
	DiskUsedKB  int64   `json:"diskUsedKB"`
	DiskTotalKB int64   `json:"diskTotalKB"`
	Load        string  `json:"load"`
	Uptime      string  `json:"uptime"`
	RxBytes     int64   `json:"rxBytes"`
	TxBytes     int64   `json:"txBytes"`
}

// InfoScript prints one key=value fact per line. It runs under POSIX sh on the remote host and
// falls back between Linux and macOS sources, so an unfamiliar host still yields what it can.
const InfoScript = `
hostname=$(hostname 2>/dev/null || uname -n 2>/dev/null)
echo "hostname=$hostname"
echo "os=$( ( [ -r /etc/os-release ] && . /etc/os-release && printf '%s' "$PRETTY_NAME" ) 2>/dev/null || uname -s 2>/dev/null)"
echo "kernel=$(uname -r 2>/dev/null)"
echo "arch=$(uname -m 2>/dev/null)"
echo "cpu=$( (awk -F: '/model name/{print $2; exit}' /proc/cpuinfo 2>/dev/null || sysctl -n machdep.cpu.brand_string 2>/dev/null) | sed 's/^ *//')"
echo "cores=$( (nproc 2>/dev/null || sysctl -n hw.ncpu 2>/dev/null || getconf _NPROCESSORS_ONLN 2>/dev/null) | head -1)"
echo "uptime=$( (uptime 2>/dev/null) | sed 's/^ *//')"
echo "load=$( (cat /proc/loadavg 2>/dev/null || sysctl -n vm.loadavg 2>/dev/null) | sed 's/[{}]//g' | sed 's/^ *//')"
echo "ip=$( if command -v ip >/dev/null 2>&1; then ip -4 -o addr show 2>/dev/null | awk '$2!="lo"{sub(/\/.*/,"",$4); print $4; exit}'; else ifconfig 2>/dev/null | awk '/inet /{print $2; exit}'; fi )"
echo "memtotal=$( (awk '/^MemTotal:/{print $2}' /proc/meminfo 2>/dev/null) || (sysctl -n hw.memsize 2>/dev/null | awk '{printf "%d", $1/1024}') )"
echo "disktotal=$(df -kP / 2>/dev/null | awk 'NR==2{print $2}')"
echo "diskused=$(df -kP / 2>/dev/null | awk 'NR==2{print $3}')"
`

// StatsScript samples CPU, memory, disk, load, and network counters. CPU is the sum of
// per-process percentages normalised by core count, which works on both Linux and macOS
// without reading /proc twice.
const StatsScript = `
cores=$( (nproc 2>/dev/null || sysctl -n hw.ncpu 2>/dev/null || getconf _NPROCESSORS_ONLN 2>/dev/null) | head -1)
echo "cores=$cores"
echo "cpu=$( (ps -A -o %cpu= 2>/dev/null || ps -A -o %cpu 2>/dev/null) | awk -v c="$cores" '{s+=$1} END {if (c>0) s=s/c; if (s>100) s=100; printf "%.1f", s}')"
echo "memtotal=$( (awk '/^MemTotal:/{print $2}' /proc/meminfo 2>/dev/null) || (sysctl -n hw.memsize 2>/dev/null | awk '{printf "%d", $1/1024}') )"
echo "memused=$( (awk '/^MemTotal:/{t=$2} /^MemAvailable:/{a=$2} END{if (t!="") printf "%d", t-a}' /proc/meminfo 2>/dev/null) || (vm_stat 2>/dev/null | awk -v p=$(sysctl -n hw.pagesize 2>/dev/null || echo 4096) '/Pages active/{a=$3} /Pages wired/{w=$4} /Pages occupied by compressor/{c=$5} END{gsub(/\./,"",a); gsub(/\./,"",w); gsub(/\./,"",c); printf "%d", (a+w+c)*p/1024}') )"
echo "disktotal=$(df -kP / 2>/dev/null | awk 'NR==2{print $2}')"
echo "diskused=$(df -kP / 2>/dev/null | awk 'NR==2{print $3}')"
echo "load=$( (cat /proc/loadavg 2>/dev/null || sysctl -n vm.loadavg 2>/dev/null) | sed 's/[{}]//g' | sed 's/^ *//')"
echo "uptime=$( (uptime 2>/dev/null) | sed 's/^ *//')"
echo "rx=$( (awk -F'[: ]+' '/^ *(eth|en|wl|wlan|ens|eno)[0-9a-z]*:/{rx+=$3} END{print rx+0}' /proc/net/dev 2>/dev/null) || (netstat -ib 2>/dev/null | awk '/^en[0-9]/{rx+=$7} END{print rx+0}') )"
echo "tx=$( (awk -F'[: ]+' '/^ *(eth|en|wl|wlan|ens|eno)[0-9a-z]*:/{tx+=$11} END{print tx+0}' /proc/net/dev 2>/dev/null) || (netstat -ib 2>/dev/null | awk '/^en[0-9]/{tx+=$10} END{print tx+0}') )"
`

func ParseFacts(output string) map[string]string {
	facts := map[string]string{}
	for _, line := range strings.Split(output, "\n") {
		key, value, ok := strings.Cut(strings.TrimSpace(line), "=")
		if !ok || key == "" {
			continue
		}
		facts[key] = strings.TrimSpace(value)
	}
	return facts
}

func parseKB(value string) int64 {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0
	}
	if n, err := strconv.ParseInt(value, 10, 64); err == nil {
		return n
	}
	return 0
}

func parseFloat(value string) float64 {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0
	}
	if f, err := strconv.ParseFloat(value, 64); err == nil {
		return f
	}
	return 0
}

func ParseServerInfo(output string) ServerInfo {
	f := ParseFacts(output)
	return ServerInfo{
		Hostname:    f["hostname"],
		OS:          f["os"],
		Kernel:      f["kernel"],
		Arch:        f["arch"],
		CPUModel:    f["cpu"],
		CPUCores:    f["cores"],
		Uptime:      f["uptime"],
		Load:        f["load"],
		IP:          f["ip"],
		MemTotalKB:  parseKB(f["memtotal"]),
		DiskTotalKB: parseKB(f["disktotal"]),
		DiskUsedKB:  parseKB(f["diskused"]),
	}
}

func ParseLiveStats(output string) LiveStats {
	f := ParseFacts(output)
	stats := LiveStats{
		CPUPercent:  parseFloat(f["cpu"]),
		MemUsedKB:   parseKB(f["memused"]),
		MemTotalKB:  parseKB(f["memtotal"]),
		DiskUsedKB:  parseKB(f["diskused"]),
		DiskTotalKB: parseKB(f["disktotal"]),
		Load:        f["load"],
		Uptime:      f["uptime"],
		RxBytes:     parseKB(f["rx"]),
		TxBytes:     parseKB(f["tx"]),
	}
	if stats.CPUPercent < 0 {
		stats.CPUPercent = 0
	}
	if stats.CPUPercent > 100 {
		stats.CPUPercent = 100
	}
	return stats
}
