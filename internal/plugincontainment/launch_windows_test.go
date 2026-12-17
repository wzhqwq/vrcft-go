package plugincontainment

import (
	"crypto/rand"
	"path/filepath"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func wide(t *testing.T, text string) *uint16 {
	result, err := windows.UTF16PtrFromString(text)
	check(t, err)
	return result
}

func probeSID(t *testing.T) *windows.SID {
	dll := windows.NewLazySystemDLL("userenv.dll")
	create := dll.NewProc("CreateAppContainerProfile")
	remove := dll.NewProc("DeleteAppContainerProfile")
	check(t, create.Find())
	check(t, remove.Find())
	name := wide(t, "vrcft.probe."+rand.Text())
	var sid *windows.SID
	status, _, _ := create.Call(uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(name)), 0, 0, uintptr(unsafe.Pointer(&sid)))
	if status != 0 {
		t.Fatalf("create probe profile: HRESULT %#x", status)
	}
	t.Cleanup(func() {
		windows.FreeSid(sid)
		if code, _, _ := remove.Call(uintptr(unsafe.Pointer(name))); code != 0 {
			t.Errorf("delete probe profile: HRESULT %#x", code)
		}
	})
	return sid
}

func launchProbe(t *testing.T, sid *windows.SID, args []string, dir string) windows.ProcessInformation {
	t.Helper()
	p := &sandboxProcess{sid: sid}
	t.Cleanup(func() {
		if p.job != 0 {
			check(t, windows.CloseHandle(p.job))
		}
		if p.proc.Process != 0 {
			state, err := windows.WaitForSingleObject(p.proc.Process, 5000)
			windows.CloseHandle(p.proc.Process)
			if err != nil || state != windows.WAIT_OBJECT_0 {
				t.Errorf("waiting for job cleanup: state=%d err=%v", state, err)
			}
		}
	})
	env, err := restrictedEnvironment(filepath.Join(filepath.Dir(dir), "data"))
	check(t, err)
	check(t, p.start(t.Context(), dir, filepath.Base(args[0]), append(env, "VRCFT_TEST_APPCONTAINER=1"), args[1:]...))
	return p.proc
}
