// Package push speaks to the makers of people's browsers, who pass on what an app tells somebody with its pages closed:
// encrypted for that browser alone (RFC 8291) and signed by the app (RFC 8292).
package push

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"slices"
)

// Most is what a browser's maker takes at once, 4,096 bytes, less what the encryption adds.
const Most = 4096 - 16 - 4 - 1 - 65 - 1 - 16

// Encrypt is for the browser whose key and secret these are, as it gave them.
func Encrypt(message, theirs, auth []byte) ([]byte, error) {
	once, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	salt := make([]byte, 16)
	rand.Read(salt)
	return encrypt(message, theirs, auth, salt, once)
}

func encrypt(message, theirs, auth, salt []byte, once *ecdh.PrivateKey) ([]byte, error) {
	if len(message) > Most {
		return nil, fmt.Errorf("a push of %d bytes: %d is the most", len(message), Most)
	}
	to, err := ecdh.P256().NewPublicKey(theirs)
	if err != nil {
		return nil, err
	}
	shared, err := once.ECDH(to)
	if err != nil {
		return nil, err
	}
	ours := once.PublicKey().Bytes()
	var failed error
	derive := func(secret, salt []byte, info string, size int) []byte {
		out, err := hkdf.Key(sha256.New, secret, salt, info, size)
		failed = err
		return out
	}
	input := derive(shared, auth, "WebPush: info\x00"+string(theirs)+string(ours), 32)
	key, nonce := derive(input, salt, "Content-Encoding: aes128gcm\x00", 16), derive(input, salt, "Content-Encoding: nonce\x00", 12)
	if failed != nil {
		return nil, failed
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	head := append(binary.BigEndian.AppendUint32(slices.Clone(salt), 4096), byte(len(ours)))
	head = append(head, ours...)
	return gcm.Seal(head, nonce, append(slices.Clone(message), 2), nil), nil
}
