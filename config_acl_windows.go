//go:build windows

package main

import (
	"log"
	"os"
	"path/filepath"
	"sync"

	"golang.org/x/sys/windows"
)

var (
	configACLMu   sync.Mutex
	configACLDone bool
)

// secureConfigDir gives the config folder a user-only ACL: full control for
// the current user, SYSTEM and Administrators, with inheritance from the
// parent folder turned off. Existing files inside get the same ACL. Failure
// is logged and does not stop Rover; it is tried again on the next save.
func secureConfigDir(dir string) {
	configACLMu.Lock()
	defer configACLMu.Unlock()
	if configACLDone {
		return
	}
	if err := setUserOnlyACL(dir); err != nil {
		log.Printf("could not restrict access to the settings folder: %v", err)
		return
	}
	configACLDone = true
}

func setUserOnlyACL(dir string) error {
	tu, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return err
	}
	sid := tu.User.Sid.String()
	folderSD, err := windows.SecurityDescriptorFromString("D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)(A;OICI;FA;;;" + sid + ")")
	if err != nil {
		return err
	}
	fileSD, err := windows.SecurityDescriptorFromString("D:P(A;;FA;;;SY)(A;;FA;;;BA)(A;;FA;;;" + sid + ")")
	if err != nil {
		return err
	}
	if err := applyDACL(dir, folderSD); err != nil {
		return err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if e.IsDir() || e.Type()&os.ModeSymlink != 0 {
			continue
		}
		if err := applyDACL(filepath.Join(dir, e.Name()), fileSD); err != nil {
			log.Printf("could not restrict access to a settings file: %v", err)
		}
	}
	return nil
}

func applyDACL(path string, sd *windows.SECURITY_DESCRIPTOR) error {
	dacl, _, err := sd.DACL()
	if err != nil {
		return err
	}
	return windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION,
		nil, nil, dacl, nil)
}
