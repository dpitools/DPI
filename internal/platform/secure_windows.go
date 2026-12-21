package platform

import (
	"fmt"
	"golang.org/x/sys/windows"
	"os"
)

func SecurePath(path string) error {
	token, e := windows.OpenCurrentProcessToken()
	if e != nil {
		return fmt.Errorf("process security token unavailable")
	}
	defer token.Close()
	u, e := token.GetTokenUser()
	if e != nil {
		return fmt.Errorf("process SID unavailable")
	}
	inherit := ""
	if info, e := os.Stat(path); e == nil && info.IsDir() {
		inherit = "OICI"
	}
	descriptor, e := windows.SecurityDescriptorFromString("D:P(A;" + inherit + ";FA;;;" + u.User.Sid.String() + ")(A;" + inherit + ";FA;;;SY)")
	if e != nil {
		return e
	}
	acl, _, e := descriptor.DACL()
	if e != nil {
		return e
	}
	return windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, acl, nil)
}
