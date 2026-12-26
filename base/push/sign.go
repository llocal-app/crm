package push

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/url"
	"time"
)

// Key is what an app signs with, so that a browser takes pushes from nobody else.
type Key struct{ private *ecdsa.PrivateKey }

func NewKey() (Key, error) {
	private, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	return Key{private}, err
}

func KeyOf(secret []byte) (Key, error) {
	private, err := ecdsa.ParseRawPrivateKey(elliptic.P256(), secret)
	return Key{private}, err
}

func (k Key) Secret() ([]byte, error) { return k.private.Bytes() }

// Public is what a browser is given as it subscribes.
func (k Key) Public() (string, error) {
	raw, err := k.private.PublicKey.Bytes()
	return base64.RawURLEncoding.EncodeToString(raw), err
}

// Authorization is good for the maker at that address until then, a day at most. contact is where the maker finds whoever pushes.
func (k Key) Authorization(address, contact string, until time.Time) (string, error) {
	at, err := url.Parse(address)
	if err != nil {
		return "", err
	}
	claims, err := json.Marshal(struct {
		Audience string `json:"aud"`
		Expires  int64  `json:"exp"`
		Subject  string `json:"sub"`
	}{at.Scheme + "://" + at.Host, until.Unix(), contact})
	if err != nil {
		return "", err
	}
	public, err := k.Public()
	if err != nil {
		return "", err
	}
	token := base64.RawURLEncoding.EncodeToString([]byte(`{"typ":"JWT","alg":"ES256"}`)) + "." + base64.RawURLEncoding.EncodeToString(claims)
	sum := sha256.Sum256([]byte(token))
	r, s, err := ecdsa.Sign(rand.Reader, k.private, sum[:])
	if err != nil {
		return "", err
	}
	signature := make([]byte, 64)
	r.FillBytes(signature[:32])
	s.FillBytes(signature[32:])
	return "vapid t=" + token + "." + base64.RawURLEncoding.EncodeToString(signature) + ", k=" + public, nil
}
