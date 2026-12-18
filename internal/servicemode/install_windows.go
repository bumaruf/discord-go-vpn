package servicemode

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unsafe"

	"github.com/go-ole/go-ole"
	"github.com/go-ole/go-ole/oleutil"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"github.com/bumaruf/discord-go-vpn/internal/desktop"
	"github.com/bumaruf/discord-go-vpn/internal/update"
)

// uninstallKey is Shade's entry in Windows' list of apps, whose Uninstall runs "service
// uninstall".
const uninstallKey = `Software\Microsoft\Windows\CurrentVersion\Uninstall\Shade`

// installedExe is the install's executable.
func installedExe() (string, error) {
	dir, err := programFiles("Shade")
	return filepath.Join(dir, "shade.exe"), err
}

func programFiles(folder string) (string, error) {
	dir, err := windows.KnownFolderPath(windows.FOLDERID_ProgramFiles, 0)
	return filepath.Join(dir, folder), err
}

func shortcutPath() (string, error) {
	programs, err := windows.KnownFolderPath(windows.FOLDERID_CommonPrograms, 0)
	return filepath.Join(programs, "Shade.lnk"), err
}

// registerShell gives every user of the machine the installed exe: the Start menu shortcut,
// the links and the entry in the list of apps.
func registerShell(exe string) error {
	lnk, err := shortcutPath()
	if err != nil {
		return err
	}
	return errors.Join(
		createShortcut(lnk, exe),
		registerSchemes(registry.LOCAL_MACHINE, exe),
		registerUninstall(exe),
	)
}

// removeShell undoes registerShell, and the links the app pointed at itself for the person
// uninstalling.
func removeShell() {
	if lnk, err := shortcutPath(); err == nil {
		_ = os.Remove(lnk)
	}
	for _, root := range []registry.Key{registry.LOCAL_MACHINE, registry.CURRENT_USER} {
		for _, scheme := range desktop.Schemes {
			deleteKeyTree(root, `Software\Classes\`+scheme)
		}
	}
	deleteKeyTree(registry.LOCAL_MACHINE, uninstallKey)
}

func createShortcut(path, target string) error {
	// COM calls stay on the thread that initialized it.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if ole.CoInitializeEx(0, ole.COINIT_APARTMENTTHREADED) == nil {
		defer ole.CoUninitialize()
	}
	object, err := oleutil.CreateObject("WScript.Shell")
	if err != nil {
		return err
	}
	defer object.Release()
	shell, err := object.QueryInterface(ole.IID_IDispatch)
	if err != nil {
		return err
	}
	defer shell.Release()
	created, err := oleutil.CallMethod(shell, "CreateShortcut", path)
	if err != nil {
		return err
	}
	link := created.ToIDispatch()
	defer link.Release()
	for name, value := range map[string]string{
		"TargetPath":       target,
		"WorkingDirectory": filepath.Dir(target),
		"Description":      "Discord no túnel e salas para jogar em rede",
	} {
		if _, err := oleutil.PutProperty(link, name, value); err != nil {
			return err
		}
	}
	_, err = oleutil.CallMethod(link, "Save")
	return err
}

// registerSchemes makes the app's links under root open exe.
func registerSchemes(root registry.Key, exe string) error {
	var errs []error
	for _, scheme := range desktop.Schemes {
		errs = append(errs,
			setValues(root, `Software\Classes\`+scheme, map[string]string{"": "URL:Shade", "URL Protocol": ""}),
			setValues(root, `Software\Classes\`+scheme+`\shell\open\command`, map[string]string{"": `"` + exe + `" "%1"`}),
		)
	}
	return errors.Join(errs...)
}

func registerUninstall(exe string) error {
	uninstall := `"` + exe + `" ` + Command + " uninstall"
	if err := setValues(registry.LOCAL_MACHINE, uninstallKey, map[string]string{
		"DisplayName":          "Shade",
		"DisplayIcon":          exe,
		"DisplayVersion":       strings.TrimPrefix(update.Version, "v"),
		"InstallLocation":      filepath.Dir(exe),
		"UninstallString":      uninstall,
		"QuietUninstallString": uninstall + " -quiet",
	}); err != nil {
		return err
	}
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, uninstallKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	errs := []error{k.SetDWordValue("NoModify", 1), k.SetDWordValue("NoRepair", 1)}
	if info, err := os.Stat(exe); err == nil {
		errs = append(errs, k.SetDWordValue("EstimatedSize", uint32(info.Size()/1024)))
	}
	return errors.Join(errs...)
}

func setValues(root registry.Key, path string, values map[string]string) error {
	k, _, err := registry.CreateKey(root, path, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	for name, value := range values {
		if err := k.SetStringValue(name, value); err != nil {
			return err
		}
	}
	return nil
}

// deleteKeyTree deletes path and its subkeys, which registry.DeleteKey refuses.
func deleteKeyTree(root registry.Key, path string) {
	if k, err := registry.OpenKey(root, path, registry.ENUMERATE_SUB_KEYS); err == nil {
		names, _ := k.ReadSubKeyNames(-1)
		_ = k.Close()
		for _, name := range names {
			deleteKeyTree(root, path+`\`+name)
		}
	}
	_ = registry.DeleteKey(root, path)
}

// closeWindows ends the windows running from exe, as the person's open app: their tray
// would outlive the program.
func closeWindows(exe string) {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return
	}
	defer func() { _ = windows.CloseHandle(snapshot) }()
	self := windows.GetCurrentProcessId()
	entry := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	for err := windows.Process32First(snapshot, &entry); err == nil; err = windows.Process32Next(snapshot, &entry) {
		if entry.ProcessID == self || !strings.EqualFold(windows.UTF16ToString(entry.ExeFile[:]), filepath.Base(exe)) {
			continue
		}
		p, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.PROCESS_TERMINATE|windows.SYNCHRONIZE, false, entry.ProcessID)
		if err != nil {
			continue
		}
		if strings.EqualFold(imagePath(p), exe) && windows.TerminateProcess(p, 0) == nil {
			_, _ = windows.WaitForSingleObject(p, 5000)
		}
		_ = windows.CloseHandle(p)
	}
}

func imagePath(p windows.Handle) string {
	buf := make([]uint16, windows.MAX_LONG_PATH)
	size := uint32(len(buf))
	if windows.QueryFullProcessImageName(p, 0, &buf[0], &size) != nil {
		return ""
	}
	return windows.UTF16ToString(buf[:size])
}

// removeFolder removes dir. A file in use, as this uninstall's own executable, can't go
// before its process ends: it's renamed, so a reinstall before then keeps its own files,
// and Windows deletes it, and then dir if it's empty, at the next boot.
func removeFolder(dir string) {
	if os.RemoveAll(dir) == nil {
		return
	}
	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if aside := path + ".old"; os.Rename(path, aside) == nil {
			path = aside
		}
		deleteAtBoot(path)
		return nil
	})
	deleteAtBoot(dir)
}

func deleteAtBoot(path string) {
	p, err := windows.UTF16PtrFromString(path)
	if err == nil {
		_ = windows.MoveFileEx(p, nil, windows.MOVEFILE_DELAY_UNTIL_REBOOT)
	}
}
