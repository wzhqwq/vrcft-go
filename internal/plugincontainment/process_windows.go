package plugincontainment

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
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

type sandboxProcess struct {
	job     windows.Handle
	proc    windows.ProcessInformation
	profile *uint16
	sid     *windows.SID
	root    string
}

var userenv = windows.NewLazySystemDLL("userenv.dll")
var createProfile = userenv.NewProc("CreateAppContainerProfile")
var deleteProfile = userenv.NewProc("DeleteAppContainerProfile")

func (p *sandboxProcess) prepare() (string, error) {
	if createProfile.Find() != nil || deleteProfile.Find() != nil {
		return "", ErrIsolation
	}
	name, err := windows.UTF16PtrFromString("vrcft.session." + rand.Text())
	if err != nil {
		return "", err
	}
	status, _, _ := createProfile.Call(uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(name)), 0, 0, uintptr(unsafe.Pointer(&p.sid)))
	runtime.KeepAlive(name)
	if status != 0 {
		return "", fmt.Errorf("AppContainer profile HRESULT %#x", status)
	}
	p.profile = name
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return "", err
	}
	p.root, err = os.MkdirTemp("", "vrcft-session-")
	if err != nil {
		return "", err
	}
	userSID := user.User.Sid.String()
	private := "D:P(A;OICI;FA;;;" + userSID + ")"
	for dir, rights := range map[string]string{
		"readonly": "(A;OICI;FRFX;;;" + p.sid.String() + ")",
		"data":     "(A;OICI;FRFWFX;;;" + p.sid.String() + ")S:(ML;OICI;NW;;;LW)",
	} {
		descriptor, err := windows.SecurityDescriptorFromString(private + rights)
		if err != nil {
			return "", err
		}
		path, err := windows.UTF16PtrFromString(filepath.Join(p.root, dir))
		if err != nil {
			return "", err
		}
		if err = windows.CreateDirectory(path, &windows.SecurityAttributes{SecurityDescriptor: descriptor}); err != nil {
			return "", err
		}
	}
	return "D:P(A;;GA;;;" + userSID + ")(A;;GRGW;;;" + p.sid.String() + ")S:(ML;;NW;;;LW)", nil
}

func (p *sandboxProcess) start(ctx context.Context, dir, entry string, env []string, args ...string) error {
	var err error
	p.job, err = windows.CreateJobObject(nil, nil)
	if err != nil {
		return err
	}
	var limits windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	limits.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE | windows.JOB_OBJECT_LIMIT_ACTIVE_PROCESS
	limits.BasicLimitInformation.ActiveProcessLimit = 1
	if _, err = windows.SetInformationJobObject(p.job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits))); err != nil {
		return err
	}
	attrs, err := windows.NewProcThreadAttributeList(3)
	if err != nil {
		return err
	}
	defer attrs.Delete()
	caps := securityCapabilities{appContainer: p.sid}
	policy := uint32(1)
	if err = attrs.Update(securityCapabilitiesAttribute, unsafe.Pointer(&caps), unsafe.Sizeof(caps)); err != nil {
		return err
	}
	if err = attrs.Update(jobListAttribute, unsafe.Pointer(&p.job), unsafe.Sizeof(p.job)); err != nil {
		return err
	}
	if err = attrs.Update(childProcessPolicyAttribute, unsafe.Pointer(&policy), unsafe.Sizeof(policy)); err != nil {
		return err
	}
	start := windows.StartupInfoEx{ProcThreadAttributeList: attrs.List()}
	start.Cb = uint32(unsafe.Sizeof(start))
	exe := filepath.Join(dir, entry)
	image, err := windows.UTF16PtrFromString(exe)
	if err != nil {
		return err
	}
	cmd, err := windows.UTF16PtrFromString(windows.ComposeCommandLine(append([]string{exe}, args...)))
	if err != nil {
		return err
	}
	cwd, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return err
	}
	var block []uint16
	for _, s := range env {
		if strings.ContainsRune(s, 0) {
			return ErrIsolation
		}
		v, err := windows.UTF16FromString(s)
		if err != nil {
			return err
		}
		block = append(block, v...)
	}
	block = append(block, 0)
	if err = ctx.Err(); err != nil {
		return err
	}
	flags := uint32(windows.EXTENDED_STARTUPINFO_PRESENT | windows.DETACHED_PROCESS | windows.CREATE_SUSPENDED | windows.CREATE_UNICODE_ENVIRONMENT)
	err = windows.CreateProcess(image, cmd, nil, nil, false, flags, &block[0], cwd, &start.StartupInfo, &p.proc)
	runtime.KeepAlive(caps)
	runtime.KeepAlive(policy)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(p.proc.Thread)
	var token windows.Token
	if err = windows.OpenProcessToken(p.proc.Process, windows.TOKEN_QUERY, &token); err != nil {
		return err
	}
	defer token.Close()
	var isolated, size uint32
	if err = windows.GetTokenInformation(token, tokenIsAppContainer, (*byte)(unsafe.Pointer(&isolated)), 4, &size); err != nil || isolated != 1 {
		return ErrIsolation
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	_, err = windows.ResumeThread(p.proc.Thread)
	return err
}

func (p *sandboxProcess) PID() int    { return int(p.proc.ProcessId) }
func (p *sandboxProcess) Kill() error { return windows.TerminateJobObject(p.job, 1) }
func (p *sandboxProcess) Wait() error {
	state, err := windows.WaitForSingleObject(p.proc.Process, windows.INFINITE)
	if err != nil || state != windows.WAIT_OBJECT_0 {
		return errors.New("restricted process wait failed")
	}
	var code uint32
	if err = windows.GetExitCodeProcess(p.proc.Process, &code); err != nil || code != 0 {
		return fmt.Errorf("restricted process exit %d", code)
	}
	return nil
}
func (p *sandboxProcess) cleanup() {
	if p.job != 0 {
		windows.CloseHandle(p.job)
	}
	if p.proc.Process != 0 {
		windows.WaitForSingleObject(p.proc.Process, 5000)
		windows.CloseHandle(p.proc.Process)
	}
	if p.root != "" {
		os.RemoveAll(p.root)
	}
	if p.profile != nil {
		deleteProfile.Call(uintptr(unsafe.Pointer(p.profile)))
		windows.FreeSid(p.sid)
	}
}
