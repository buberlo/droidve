//go:build android && arm64 && cgo

// Hardware smoke test for DroidVE snapshot code inside a Microdroid payload.
package main

/*
#cgo LDFLAGS: -ldl
#include <dlfcn.h>
#include <linux/kvm.h>
#include <sys/ioctl.h>
static int kvmVersion(int fd) { return ioctl(fd, KVM_GET_API_VERSION, 0); }
#include <sys/socket.h>
#include <linux/vm_sockets.h>
#include <unistd.h>
#include <poll.h>
#include <stdlib.h>
#include <string.h>
static void (*notifyReady)(void);
static int report(const char *msg) {
    int fd = socket(AF_VSOCK, SOCK_STREAM | SOCK_CLOEXEC, 0);
    if (fd < 0) return -1;
    struct sockaddr_vm addr = {.svm_family=AF_VSOCK, .svm_cid=VMADDR_CID_ANY, .svm_port=4050};
    int result = -1;
    if (bind(fd, (struct sockaddr*)&addr, sizeof(addr)) == 0 && listen(fd, 1) == 0) {
        notifyReady();
        struct pollfd wait = {.fd=fd,.events=POLLIN};
        int n = poll(&wait, 1, 8000);
        if (n == 0) result = 0; // Standalone shell diagnostic reads the console instead.
        if (n > 0) {
            socklen_t len = sizeof(addr);
            int peer = accept(fd, (struct sockaddr*)&addr, &len);
            if (peer >= 0) {
                if (addr.svm_cid == VMADDR_CID_HOST &&
                    send(peer,msg,strlen(msg),MSG_NOSIGNAL)==(ssize_t)strlen(msg)) result = 1;
                close(peer);
            }
        }
    }
    close(fd);
    return result;
}
static const char* storage(void) {
    void *lib = dlopen("libvm_payload.so", RTLD_NOW);
    if (!lib) return NULL;
    void (*ready)(void) = dlsym(lib, "AVmPayload_notifyPayloadReady");
    const char* (*path)(void) = dlsym(lib, "AVmPayload_getEncryptedStoragePath");
    if (!ready || !path) return NULL;
    notifyReady = ready;
    return path();
}
*/
import "C"
import (
	"crypto/rand"
	"fmt"
	guest "github.com/buberlo/droidve/internal/runtime"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unsafe"
)

func test(dir string, receipt *string) error {
	const msg = "DroidVE protected snapshot test"
	src := filepath.Join(dir, "fixture")
	archive := filepath.Join(dir, "test.tar.gz")
	if _, err := os.Stat(archive); os.IsNotExist(err) {
		var marker [16]byte
		if _, err := rand.Read(marker[:]); err != nil {
			return err
		}
		if err := os.WriteFile(src, []byte(fmt.Sprintf("%s %x", msg, marker)), 0600); err != nil {
			return err
		}
		sum, n, err := guest.CreateSnapshotArchive(dir, []string{"fixture"}, archive)
		if err != nil {
			return err
		}
		if err = os.Remove(src); err != nil {
			return err
		}
		*receipt = "created " + sum
		fmt.Println("DVE-AVF created", n, sum)
	} else if err != nil {
		return err
	} else {
		sum, err := guest.FileSHA256(archive)
		if err != nil {
			return err
		}
		*receipt = "reopened " + sum
		fmt.Println("DVE-AVF reopened", sum)
	}
	dst, err := os.MkdirTemp(dir, "restore-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dst)
	if err = guest.ExtractTarGz(archive, dst); err != nil {
		return err
	}
	data, err := os.ReadFile(filepath.Join(dst, "fixture"))
	if err != nil {
		return err
	}
	if !strings.HasPrefix(string(data), msg+" ") || len(data) != len(msg)+33 {
		return fmt.Errorf("content mismatch")
	}
	return nil
}

// Inspect the guest's own device namespace, independently of Android's.
// A successful API query alone would still require an actual nested boot test.
func reportGuestKVM() {
	if release, err := os.ReadFile("/proc/sys/kernel/osrelease"); err == nil {
		fmt.Printf("DVE-AVF guest kernel %s", release)
	}
	f, err := os.OpenFile("/dev/kvm", os.O_RDWR, 0)
	if err != nil {
		fmt.Println("DVE-AVF guest KVM unavailable:", err)
		return
	}
	defer f.Close()
	version, err := C.kvmVersion(C.int(f.Fd()))
	if version < 0 {
		fmt.Println("DVE-AVF guest KVM query failed:", err)
		return
	}
	fmt.Println("DVE-AVF guest KVM API version", version)
}

//export AVmPayload_main
func AVmPayload_main() C.int {
	fmt.Println("DVE-AVF payload", runtime.GOARCH)
	reportGuestKVM()
	dir := C.GoString(C.storage())
	if dir == "" {
		fmt.Println("DVE-AVF missing storage")
		return 1
	}
	var receipt string
	if err := test(dir, &receipt); err != nil {
		fmt.Println("DVE-AVF error", err)
		return 1
	}
	msg := C.CString(receipt + "\n")
	defer C.free(unsafe.Pointer(msg))
	if C.report(msg) < 0 {
		return 1
	}
	fmt.Println("DVE-AVF snapshot round trip PASS")
	return 0
}

func main() {}
