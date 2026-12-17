//go:build linux

package cli

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

// platformParentPID reads field 4 of /proc/<pid>/stat. The comm field (2) is
// parenthesized and may itself contain spaces or ')', so parse after the LAST
// ')'.
func platformParentPID(pid int) (int, error) {
	fields, err := processStat(pid)
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(fields[1])
}

func processStat(pid int) ([]string, error) {
	data, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return nil, err
	}
	s := string(data)
	end := strings.LastIndexByte(s, ')')
	if end < 0 {
		return nil, fmt.Errorf("/proc/%d/stat: no comm field", pid)
	}
	fields := strings.Fields(s[end+1:])
	if len(fields) < 2 {
		return nil, fmt.Errorf("/proc/%d/stat: short record", pid)
	}
	return fields, nil
}

func platformProcessBirth(pid int) uint64 {
	// Field 22 is relative to the boot clock in the reader's time namespace.
	for _, ns := range []string{"pid", "time"} {
		self, err := os.Readlink("/proc/self/ns/" + ns)
		peer, e := os.Readlink("/proc/" + strconv.Itoa(pid) + "/ns/" + ns)
		if err != nil || e != nil || self != peer {
			return 0
		}
	}
	fields, err := processStat(pid)
	if err != nil || len(fields) < 20 || fields[0] == "Z" || fields[0] == "X" {
		return 0
	}
	start, err := strconv.ParseUint(fields[19], 10, 64)
	if err != nil {
		return 0
	}
	return start
}

func localBootID() string {
	b, err := os.ReadFile("/proc/sys/kernel/random/boot_id")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}
