package stub

import (
	"bufio"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Caller finds the local process on the other end of a connection to
// the stub's port from addr, by its socket in /proc. It returns 0 and ""
// when it can't tell, such as for a caller in a container.
func Caller(stubPort int, from string) (int, string) {
	_, port := hostPort(from)
	if port == 0 {
		return 0, ""
	}
	inode := ""
	for _, f := range []string{"/proc/net/tcp", "/proc/net/tcp6"} {
		if inode = socketInode(f, port, stubPort); inode != "" {
			break
		}
	}
	if inode == "" {
		return 0, ""
	}
	want := "socket:[" + inode + "]"
	procs, _ := filepath.Glob("/proc/[0-9]*/fd/*")
	for _, fd := range procs {
		if l, err := os.Readlink(fd); err == nil && l == want {
			pid, _ := strconv.Atoi(strings.Split(fd, "/")[2])
			if pid == os.Getpid() {
				continue
			}
			comm, _ := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "comm"))
			return pid, strings.TrimSpace(string(comm))
		}
	}
	return 0, ""
}

// socketInode finds the inode of the socket whose local port is local and
// remote port is remote.
func socketInode(file string, local, remote int) string {
	f, err := os.Open(file)
	if err != nil {
		return ""
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Scan() // header
	for sc.Scan() {
		fs := strings.Fields(sc.Text())
		if len(fs) < 10 {
			continue
		}
		if hexPort(fs[1]) == local && hexPort(fs[2]) == remote {
			return fs[9]
		}
	}
	return ""
}

func hexPort(addr string) int {
	i := strings.LastIndexByte(addr, ':')
	if i < 0 {
		return 0
	}
	n, _ := strconv.ParseInt(addr[i+1:], 16, 32)
	return int(n)
}
