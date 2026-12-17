//go:build darwin

package cli

import "golang.org/x/sys/unix"

func platformParentPID(pid int) (int, error) {
	kp, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	if err != nil {
		return 0, err
	}
	return int(kp.Eproc.Ppid), nil
}

func platformProcessBirth(pid int) uint64 {
	kp, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	if err != nil || int(kp.Proc.P_pid) != pid || kp.Proc.P_stat <= 1 || kp.Proc.P_stat == 5 { // SIDL or SZOMB
		return 0
	}
	t := kp.Proc.P_starttime
	if t.Sec <= 0 || t.Usec < 0 || t.Usec >= 1_000_000 {
		return 0
	}
	return uint64(t.Sec)*1_000_000 + uint64(t.Usec)
}

func localBootID() string {
	id, _ := unix.Sysctl("kern.bootsessionuuid")
	return id
}
