package plugincontainment

import (
	"crypto/rand"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	securityCapabilitiesAttribute = 0x20009
	jobListAttribute              = 0x2000d
	childProcessPolicyAttribute   = 0x2000e
	tokenIsAppContainer           = 29
)

type securityCapabilities struct {
	appContainer *windows.SID
	capabilities *windows.SIDAndAttributes
	count        uint32
	reserved     uint32
}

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
	job, err := windows.CreateJobObject(nil, nil)
	check(t, err)
	var process windows.ProcessInformation
	t.Cleanup(func() {
		check(t, windows.CloseHandle(job))
		if process.Process != 0 {
			state, err := windows.WaitForSingleObject(process.Process, 5000)
			windows.CloseHandle(process.Process)
			if err != nil || state != windows.WAIT_OBJECT_0 {
				t.Errorf("waiting for job cleanup: state=%d err=%v", state, err)
			}
		}
	})
	var limits windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	limits.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	_, err = windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits)))
	check(t, err)

	attrs, err := windows.NewProcThreadAttributeList(3)
	check(t, err)
	defer attrs.Delete()
	caps := securityCapabilities{appContainer: sid}
	policy := uint32(1)
	check(t, attrs.Update(securityCapabilitiesAttribute, unsafe.Pointer(&caps), unsafe.Sizeof(caps)))
	check(t, attrs.Update(jobListAttribute, unsafe.Pointer(&job), unsafe.Sizeof(job)))
	check(t, attrs.Update(childProcessPolicyAttribute, unsafe.Pointer(&policy), unsafe.Sizeof(policy)))
	start := windows.StartupInfoEx{ProcThreadAttributeList: attrs.List()}
	start.Cb = uint32(unsafe.Sizeof(start))
	check(t, windows.CreateProcess(wide(t, args[0]), wide(t, windows.ComposeCommandLine(args)), nil, nil, false,
		windows.EXTENDED_STARTUPINFO_PRESENT|windows.DETACHED_PROCESS, nil, wide(t, dir), &start.StartupInfo, &process))
	windows.CloseHandle(process.Thread)
	var token windows.Token
	check(t, windows.OpenProcessToken(process.Process, windows.TOKEN_QUERY, &token))
	defer token.Close()
	var isolated, size uint32
	check(t, windows.GetTokenInformation(token, tokenIsAppContainer, (*byte)(unsafe.Pointer(&isolated)), 4, &size))
	if isolated != 1 {
		t.Fatal("helper is outside AppContainer")
	}
	return process
}
