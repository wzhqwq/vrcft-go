package plugincontainment

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
)

func TestAppContainer(t *testing.T) {
	if os.Getenv("VRCFT_TEST_APPCONTAINER") != "1" {
		t.Skip("set VRCFT_TEST_APPCONTAINER=1 in a Windows user session to create disposable AppContainer profiles")
	}
	sid := probeSID(t)
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	check(t, err)
	root := t.TempDir()
	private := `D:P(A;OICI;FA;;;` + user.User.Sid.String() + `)`
	low := `S:(ML;OICI;NW;;;LW)`
	directory := func(name, acl string) string {
		path := filepath.Join(root, name)
		descriptor, err := windows.SecurityDescriptorFromString(private + acl)
		check(t, err)
		check(t, windows.CreateDirectory(wide(t, path), &windows.SecurityAttributes{SecurityDescriptor: descriptor}))
		return path
	}
	pkg := directory("package", `(A;OICI;FRFX;;;`+sid.String()+`)`)
	directory("data", `(A;OICI;FRFWFX;;;`+sid.String()+`)`+low)
	directory("user", ``)
	directory("other", `(A;OICI;FRFWFX;;;`+probeSID(t).String()+`)`+low)
	for _, name := range []string{"package", "user", "other"} {
		check(t, os.WriteFile(filepath.Join(root, name, "sample"), []byte("sample"), 0600))
	}
	self, err := os.Executable()
	check(t, err)
	image, err := os.ReadFile(self)
	check(t, err)
	helper := filepath.Join(pkg, "probe.exe")
	check(t, os.WriteFile(helper, image, 0700))
	tcp, err := net.Listen("tcp4", "127.0.0.1:0")
	check(t, err)
	defer tcp.Close()
	control, err := net.DialTimeout("tcp4", tcp.Addr().String(), 2*time.Second)
	check(t, err)
	control.Close()
	udp, err := net.ListenPacket("udp4", "127.0.0.1:0")
	check(t, err)
	defer udp.Close()
	source, err := net.Dial("udp4", udp.LocalAddr().String())
	check(t, err)
	defer source.Close()
	_, err = source.Write([]byte("ping"))
	check(t, err)
	payload := make([]byte, 64)
	check(t, udp.SetReadDeadline(time.Now().Add(time.Second)))
	count, _, err := udp.ReadFrom(payload)
	check(t, err)
	if string(payload[:count]) != "ping" {
		t.Fatal("unexpected UDP control packet")
	}
	pipe := `\\.\pipe\vrcft-probe-` + rand.Text()
	listener, err := winio.ListenPipe(pipe, &winio.PipeConfig{SecurityDescriptor: `D:P(A;;GA;;;` + user.User.Sid.String() + `)(A;;GRGW;;;` + sid.String() + `)S:(ML;;NW;;;LW)`})
	check(t, err)
	defer listener.Close()
	proc := launchProbe(t, sid, []string{helper, "-test.run=^TestRestrictedHelper$", "--", pipe, tcp.Addr().String(), root, udp.LocalAddr().String()}, pkg)
	timeout := time.AfterFunc(8*time.Second, func() { listener.Close() })
	defer timeout.Stop()
	conn, err := listener.Accept()
	if err != nil {
		var exit uint32
		windows.GetExitCodeProcess(proc.Process, &exit)
		reason, _ := os.ReadFile(filepath.Join(root, "data", "error"))
		t.Fatalf("accept: %v; helper status %#x %s", err, exit, reason)
	}
	defer conn.Close()
	var peer uint32
	check(t, windows.GetNamedPipeClientProcessId(windows.Handle(conn.(interface{ Fd() uintptr }).Fd()), &peer))
	if peer != proc.ProcessId {
		t.Fatalf("unexpected pipe client %d", peer)
	}
	check(t, conn.SetDeadline(time.Now().Add(8*time.Second)))
	_, err = conn.Write(payload[:count])
	check(t, err)
	report, err := io.ReadAll(io.LimitReader(conn, 4096))
	check(t, err)
	if string(report) != "pong" {
		t.Fatalf("child report: %s", report)
	}
	check(t, udp.SetReadDeadline(time.Now().Add(500*time.Millisecond)))
	if _, _, err := udp.ReadFrom(payload); !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatalf("direct UDP packet or unexpected error: %v", err)
	}
	state, err := windows.WaitForSingleObject(proc.Process, 0)
	check(t, err)
	if state != uint32(windows.WAIT_TIMEOUT) {
		t.Fatal("helper exited before job close")
	}
}

func TestRestrictedHelper(t *testing.T) {
	index := slices.Index(os.Args, "--")
	if index < 0 || len(os.Args) != index+5 || os.Getenv("VRCFT_TEST_APPCONTAINER") != "1" {
		return
	}
	pipe, address, root := os.Args[index+1], os.Args[index+2], os.Args[index+3]
	conn, err := winio.DialPipe(pipe, nil)
	if err != nil {
		os.WriteFile(filepath.Join(root, "data", "error"), []byte(err.Error()), 0600)
		os.Exit(42)
	}
	defer conn.Close()
	ping := make([]byte, 4)
	if _, err := io.ReadFull(conn, ping); err != nil || string(ping) != "ping" {
		return
	}
	sample, err := os.ReadFile("sample")
	if err != nil || string(sample) != "sample" {
		fmt.Fprintln(conn, "package read", err)
	}
	if err := os.WriteFile(filepath.Join(root, "data", "result"), sample, 0600); err != nil {
		fmt.Fprintln(conn, "data write", err)
	}
	if err := os.WriteFile("sample", sample, 0600); !errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		fmt.Fprintln(conn, "package write", err)
	}
	for _, name := range []string{"user", "other"} {
		if _, err := os.ReadFile(filepath.Join(root, name, "sample")); !errors.Is(err, windows.ERROR_ACCESS_DENIED) {
			fmt.Fprintln(conn, name, err)
		}
	}
	socket, err := net.DialTimeout("tcp4", address, 2*time.Second)
	if err == nil {
		socket.Close()
	}
	if !errors.Is(err, windows.WSAEACCES) && !errors.Is(err, windows.WSAETIMEDOUT) && !errors.Is(err, os.ErrDeadlineExceeded) {
		fmt.Fprintln(conn, "tcp", err)
	}
	udp, err := net.Dial("udp4", os.Args[index+4])
	if err == nil {
		_, err = udp.Write([]byte("direct"))
		udp.Close()
	}
	if err != nil && !errors.Is(err, windows.WSAEACCES) {
		fmt.Fprintln(conn, "udp", err)
	}
	command := exec.Command(os.Args[0], "-test.run=^$")
	command.Stdin, command.Stdout, command.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := command.Run(); !errors.Is(err, windows.ERROR_CHILD_PROCESS_BLOCKED) {
		fmt.Fprintln(conn, "spawn", err)
	}
	fmt.Fprint(conn, "pong")
	conn.Close()
	time.Sleep(20 * time.Second)
}
