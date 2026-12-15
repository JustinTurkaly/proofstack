//go:build unix

package proc

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestStartAndStop(t *testing.T) {
	dir := t.TempDir()
	log := filepath.Join(dir, "svc.log")
	pidFile := filepath.Join(dir, "child.pid")
	// The service starts a child of its own, as a shell script or go run
	// would; Stop must end both.
	p, err := Start(dir, []string{"sh", "-c", "echo hello $GREETING; sleep 30 & echo $! > child.pid; wait"},
		map[string]string{"GREETING": "from env"}, log)
	if err != nil {
		t.Fatal(err)
	}
	var child int
	for i := 0; i < 50 && child == 0; i++ {
		b, _ := os.ReadFile(pidFile)
		child, _ = strconv.Atoi(strings.TrimSpace(string(b)))
		time.Sleep(20 * time.Millisecond)
	}
	if child == 0 || !Alive(p.Pid) || p.ExitCode() != -1 {
		t.Fatalf("child %d, alive %v", child, Alive(p.Pid))
	}
	if Stop(p.Pid, "start:not-this-one", time.Second) || !Alive(p.Pid) {
		t.Fatal("a pid whose start time differs is someone else's and is left alone")
	}
	if p.Ident == "" || !Running(p.Pid, p.Ident) || Running(p.Pid, "start:0") {
		t.Fatalf("ident %q", p.Ident)
	}
	if !Stop(p.Pid, p.Ident, 2*time.Second) {
		t.Fatal("Stop should report it stopped something")
	}
	<-p.Exited
	if Alive(p.Pid) {
		t.Fatal("still alive")
	}
	for i := 0; i < 50 && processExists(child); i++ {
		time.Sleep(20 * time.Millisecond)
	}
	if processExists(child) {
		t.Fatal("the service's own child outlived Stop")
	}
	b, _ := os.ReadFile(log)
	if !strings.Contains(string(b), "hello from env") {
		t.Fatalf("log: %q", b)
	}
	if Stop(p.Pid, p.Ident, time.Second) {
		t.Fatal("stopping a stopped process should report nothing stopped")
	}
}

func TestExitCode(t *testing.T) {
	dir := t.TempDir()
	p, err := Start(dir, []string{"sh", "-c", "exit 3"}, nil, filepath.Join(dir, "x.log"))
	if err != nil {
		t.Fatal(err)
	}
	<-p.Exited
	if p.ExitCode() != 3 {
		t.Fatalf("exit code %d", p.ExitCode())
	}
	if _, err := Start(dir, []string{"/no/such/binary"}, nil, filepath.Join(dir, "y.log")); err == nil {
		t.Fatal("a missing binary should fail to start")
	}
}

func TestAliveIgnoresOthers(t *testing.T) {
	// This test's own process doesn't lead its own group the way a
	// started service does, or is pid 1's; either way Alive(0) is false.
	if Alive(0) || Alive(-5) {
		t.Fatal("no pid is alive")
	}
}

func TestBuildAndShell(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module x\n\ngo 1.22\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n\nfunc main() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := Build(context.Background(), dir, ".", filepath.Join("bin", "x")); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if _, err := os.Stat(filepath.Join(dir, "bin", "x")); err != nil {
		t.Fatal(err)
	}
	out, err := Shell(context.Background(), dir, "echo built > marker && cat marker")
	if err != nil || strings.TrimSpace(string(out)) != "built" {
		t.Fatalf("%v %q", err, out)
	}
	if got := ArgvString([]string{"node", "server.js", "--name", "a b"}); got != "node server.js --name 'a b'" {
		t.Fatalf("got %s", got)
	}
}

func processExists(pid int) bool {
	_, err := os.Stat("/proc/" + strconv.Itoa(pid))
	if err == nil {
		b, _ := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
		return !strings.Contains(string(b), ") Z ")
	}
	if os.IsNotExist(err) {
		_, statErr := os.Stat("/proc/self")
		return statErr != nil && Alive(pid) // no /proc (macOS): fall back
	}
	return false
}

// A leader that exits leaves its child in the group; Stop still ends it.
func TestStopKillsTheGroupAfterTheLeaderExits(t *testing.T) {
	dir := t.TempDir()
	p, err := Start(dir, []string{"sh", "-c", "trap '' TERM; sleep 60 & echo $! > child; exit 0"}, nil, filepath.Join(dir, "log"))
	if err != nil {
		t.Fatal(err)
	}
	<-p.Exited
	time.Sleep(100 * time.Millisecond)
	if Alive(p.Pid) {
		t.Fatal("the leader has exited")
	}
	if !GroupAlive(p.Pid) {
		t.Fatal("its child should still be in the group")
	}
	if !Stop(p.Pid, "", time.Second) {
		t.Fatal("Stop should report the group was running")
	}
	if GroupAlive(p.Pid) {
		t.Fatal("the child should be gone")
	}
}

func TestStartRecordedKeepsTheExitCode(t *testing.T) {
	dir := t.TempDir()
	exit := filepath.Join(dir, "job.exit")
	if err := os.WriteFile(exit, []byte("99\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	p, err := StartRecorded(dir, []string{"sh", "-c", "echo working; exit 7"}, nil, filepath.Join(dir, "job.log"), exit)
	if err != nil {
		t.Fatal(err)
	}
	if code, ok := ReadExit(exit); ok && code == 99 {
		t.Fatal("StartRecorded kept the exit file from the last run")
	}
	<-p.Exited
	code, ok := ReadExit(exit)
	if !ok || code != 7 {
		t.Fatalf("ReadExit = %d, %v; want 7, true", code, ok)
	}
	if _, ok := ReadExit(filepath.Join(dir, "missing")); ok {
		t.Fatal("ReadExit found a code in a missing file")
	}
}
