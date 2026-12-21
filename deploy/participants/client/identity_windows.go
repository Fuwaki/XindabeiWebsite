// Windows account storage for a single competition. Nothing is loaded from
// the user's SSH configuration, SSH agent, or the executable's directory.
package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/crypto/ssh"
)

const instance = "sh2-202612"

type identity struct {
	signer ssh.Signer
	id     string
	target string
}

func identify(signer ssh.Signer) identity {
	digest := sha256.Sum256(signer.PublicKey().Marshal())
	return identity{
		signer: signer,
		id:     fmt.Sprintf("%x", digest[:6]),
		target: fmt.Sprintf("127.%d.%d.%d:18090", 64+digest[2]%64, digest[0], digest[1]),
	}
}

// Resolve operating system DLLs only from the Windows system directory.
func systemDLL(name string) *syscall.LazyDLL {
	var buf [32768]uint16
	get := syscall.NewLazyDLL("kernel32.dll").NewProc("GetSystemDirectoryW")
	n, _, _ := get.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 || n >= uintptr(len(buf)) {
		panic("无法定位 Windows 系统目录")
	}
	return syscall.NewLazyDLL(filepath.Join(syscall.UTF16ToString(buf[:n]), name))
}

// Give only this Windows account and SYSTEM access; children inherit the ACL.
func privateDir(path string) error {
	if err := os.Mkdir(path, 0700); err != nil && !os.IsExist(err) {
		return err
	}
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	a, err := syscall.GetFileAttributes(p)
	if err != nil || a&syscall.FILE_ATTRIBUTE_DIRECTORY == 0 || a&syscall.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		return errors.New("密钥目录不可用")
	}
	token, err := syscall.OpenCurrentProcessToken()
	if err != nil {
		return err
	}
	defer token.Close()
	user, err := token.GetTokenUser()
	if err != nil {
		return err
	}
	sid, err := user.User.Sid.String()
	if err != nil {
		return err
	}
	sddl, err := syscall.UTF16PtrFromString("D:P(A;OICI;FA;;;" + sid + ")(A;OICI;FA;;;SY)")
	if err != nil {
		return err
	}
	adv := systemDLL("advapi32.dll")
	var sd uintptr
	ok, _, err := adv.NewProc("ConvertStringSecurityDescriptorToSecurityDescriptorW").Call(
		uintptr(unsafe.Pointer(sddl)), 1, uintptr(unsafe.Pointer(&sd)), 0)
	if ok == 0 {
		return err
	}
	defer syscall.LocalFree(syscall.Handle(sd))
	const protectedDACL = 0x80000004
	ok, _, err = adv.NewProc("SetFileSecurityW").Call(uintptr(unsafe.Pointer(p)), protectedDACL, sd)
	if ok == 0 {
		return err
	}
	return nil
}

// Windows DPAPI uses the current user's credentials. Never write the raw seed.
func protect(data []byte, encrypt bool) ([]byte, error) {
	if len(data) == 0 || len(data) > 65536 {
		return nil, errors.New("密钥文件无效")
	}
	type blob struct {
		size uint32
		data *byte
	}
	name := "CryptUnprotectData"
	if encrypt {
		name = "CryptProtectData"
	}
	in, out := blob{uint32(len(data)), &data[0]}, blob{}
	const noUI = 1
	ok, _, err := systemDLL("crypt32.dll").NewProc(name).Call(
		uintptr(unsafe.Pointer(&in)), 0, 0, 0, 0, noUI, uintptr(unsafe.Pointer(&out)))
	runtime.KeepAlive(data)
	if ok == 0 {
		return nil, err
	}
	defer syscall.LocalFree(syscall.Handle(unsafe.Pointer(out.data)))
	raw := unsafe.Slice(out.data, out.size)
	defer clear(raw)
	return bytes.Clone(raw), nil
}

// MoveFile never overwrites a destination. Concurrent starts cannot replace a
// registered key and a crash before publication cannot truncate an existing key.
func publish(path string, b []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".smartcar-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(b)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	from, err := syscall.UTF16PtrFromString(f.Name())
	if err != nil {
		return err
	}
	to, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	return syscall.MoveFile(from, to)
}

func loadIdentity() (identity, bool, error) {
	base, err := os.UserCacheDir()
	if err != nil || !filepath.IsAbs(base) || strings.HasPrefix(base, `\\`) {
		return identity{}, false, errors.New("无法访问本机账户目录")
	}
	if err := os.MkdirAll(base, 0700); err != nil {
		return identity{}, false, err
	}
	for _, elem := range []string{"SmartcarParty", instance} {
		base = filepath.Join(base, elem)
		if err := privateDir(base); err != nil {
			return identity{}, false, err
		}
	}
	path := filepath.Join(base, "identity.dpapi")
	created := false
	if _, err := os.Lstat(path); os.IsNotExist(err) {
		seed := make([]byte, ed25519.SeedSize)
		rand.Read(seed)
		wrapped, err := protect(seed, true)
		clear(seed)
		if err != nil {
			return identity{}, false, err
		}
		err = publish(path, wrapped)
		if err != nil && !os.IsExist(err) {
			return identity{}, false, err
		}
		created = err == nil
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 65536 {
		return identity{}, false, errors.New("密钥文件不可用")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return identity{}, false, err
	}
	seed, err := protect(b, false)
	if err != nil || len(seed) != ed25519.SeedSize {
		return identity{}, false, errors.New("无法读取本机密钥")
	}
	defer clear(seed)
	signer, err := ssh.NewSignerFromKey(ed25519.NewKeyFromSeed(seed))
	if err != nil {
		return identity{}, false, err
	}
	return identify(signer), created, nil
}

func (i identity) request(dirs ...string) (string, error) {
	line := ssh.MarshalAuthorizedKey(i.signer.PublicKey())
	for _, dir := range dirs {
		if !filepath.IsAbs(dir) {
			continue
		}
		path := filepath.Join(dir, "参赛申请-"+i.id+".txt")
		if info, err := os.Lstat(path); err == nil {
			if !info.Mode().IsRegular() || info.Size() != int64(len(line)) {
				continue
			}
			if b, e := os.ReadFile(path); e == nil && bytes.Equal(b, line) {
				return path, nil
			}
		} else if os.IsNotExist(err) && publish(path, line) == nil {
			return path, nil
		}
	}
	return "", errors.New("无法生成申请文件，请将程序移到可写文件夹后重试。")
}
