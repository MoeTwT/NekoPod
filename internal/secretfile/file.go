// Package secretfile stores a root-private encrypted JSON document. Callers
// serialize their own read/modify/write operations. Name and domain are constants.
package secretfile

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

type File struct{ Dir, Name, Domain string }

var errInvalid = errors.New("invalid encrypted store")

func (s File) path(ext string) string { return filepath.Join(s.Dir, s.Name+ext) }
func (s File) key(create bool) (cipher.AEAD, error) {
	path := s.path(".key")
	key, e := os.ReadFile(path)
	if os.IsNotExist(e) && create {
		key = make([]byte, 32)
		rand.Read(key)
		f, e := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if e != nil {
			return nil, e
		}
		_, e = f.Write(key)
		if e == nil {
			e = f.Sync()
		}
		if err := f.Close(); e == nil {
			e = err
		}
		if e != nil {
			return nil, e
		}
	} else if e != nil || len(key) != 32 {
		return nil, errInvalid
	}
	block, e := aes.NewCipher(key)
	if e != nil {
		return nil, e
	}
	return cipher.NewGCMWithRandomNonce(block)
}

// Read reports a new store only if neither the key nor the document exists.
func (s File) Read(dst any) (bool, error) {
	b, e := os.ReadFile(s.path(".enc"))
	if os.IsNotExist(e) {
		if _, err := os.Lstat(s.path(".key")); os.IsNotExist(err) {
			return false, nil
		}
	}
	if e != nil {
		return false, errInvalid
	}
	a, e := s.key(false)
	if e != nil {
		return false, errInvalid
	}
	raw, e := a.Open(nil, nil, b, []byte(s.Domain))
	if e != nil || json.Unmarshal(raw, dst) != nil {
		return false, errInvalid
	}
	return true, nil
}

func (s File) Write(value any) error {
	if e := os.MkdirAll(s.Dir, 0700); e != nil {
		return e
	}
	raw, e := json.Marshal(value)
	if e != nil {
		return e
	}
	f, e := os.CreateTemp(s.Dir, "."+s.Name+"-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	a, e := s.key(true)
	if e != nil {
		f.Close()
		return e
	}
	_, e = f.Write(a.Seal(nil, nil, raw, []byte(s.Domain)))
	if e == nil {
		e = f.Sync()
	}
	if err := f.Close(); e == nil {
		e = err
	}
	if e != nil {
		return e
	}
	return os.Rename(f.Name(), s.path(".enc"))
}
