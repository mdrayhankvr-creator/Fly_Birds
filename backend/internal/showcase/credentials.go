package showcase

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"golang.org/x/crypto/scrypt"
)

// The one-time passwords this package hands out exist only in the answer of
// the service that created them: nothing stores, logs or audits them in
// plain text. They are written to one local file, encrypted with a
// passphrase the owner supplies, so the slips can be handed out later
// without the passwords ever reaching a terminal, a log or the database.

const (
	credentialsMagic   = "FLYBIRDS-SHOWCASE-CREDENTIALS v1"
	scryptN            = 1 << 15
	scryptR            = 8
	scryptP            = 1
	scryptKeyLen       = 32
	saltLen            = 32
	minPassphraseBytes = 12
	maxCredentialsFile = 16 << 20
)

var (
	// ErrPassphrase: the passphrase is too short to protect the file.
	ErrPassphrase = fmt.Errorf("the credentials passphrase must be at least %d bytes", minPassphraseBytes)
	// ErrCredentialsFormat: the file is not a showcase credentials file.
	ErrCredentialsFormat = errors.New("this is not a showcase credentials file")
	// ErrCredentialsPassphrase: the passphrase does not open the file, or
	// the file has been altered since it was written.
	ErrCredentialsPassphrase = errors.New("the passphrase does not open this file, or the file has been altered")
)

// CredentialsFile is what the encrypted file holds once opened.
type CredentialsFile struct {
	School      string       `json:"school"`
	Session     string       `json:"session"`
	WrittenAt   time.Time    `json:"written_at"`
	Note        string       `json:"note"`
	Credentials []Credential `json:"credentials"`
}

// WriteCredentials encrypts the slips to path, which must not exist yet: an
// earlier file is never overwritten, so a repeat run cannot quietly replace
// passwords somebody has already handed out. The file is written for the
// owner only (0600).
func WriteCredentials(path, passphrase string, file CredentialsFile) error {
	if len(passphrase) < minPassphraseBytes {
		return ErrPassphrase
	}
	if len(file.Credentials) == 0 {
		return errors.New("there are no credentials to write")
	}
	body, err := json.MarshalIndent(file, "", "  ")
	if err != nil {
		return err
	}
	salt := make([]byte, saltLen)
	if _, err := rand.Read(salt); err != nil {
		return err
	}
	key, err := scrypt.Key([]byte(passphrase), salt, scryptN, scryptR, scryptP, scryptKeyLen)
	if err != nil {
		return err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return err
	}
	header := fmt.Sprintf("%s\nscrypt N=%d r=%d p=%d\n%s\n%s\n",
		credentialsMagic, scryptN, scryptR, scryptP,
		base64.StdEncoding.EncodeToString(salt), base64.StdEncoding.EncodeToString(nonce))
	// The header is authenticated, so its parameters cannot be changed to
	// weaken the file without the decryption failing.
	sealed := gcm.Seal(nil, nonce, body, []byte(header))
	out, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	defer out.Close()
	if _, err := io.WriteString(out, header); err != nil {
		return err
	}
	if _, err := io.WriteString(out, base64.StdEncoding.EncodeToString(sealed)+"\n"); err != nil {
		return err
	}
	return out.Sync()
}

// ReadCredentials opens an encrypted credentials file.
func ReadCredentials(path, passphrase string) (CredentialsFile, error) {
	var out CredentialsFile
	raw, err := os.ReadFile(path)
	if err != nil {
		return out, err
	}
	if len(raw) > maxCredentialsFile {
		return out, ErrCredentialsFormat
	}
	lines := bytes.SplitN(raw, []byte("\n"), 6)
	if len(lines) < 5 || string(lines[0]) != credentialsMagic {
		return out, ErrCredentialsFormat
	}
	var n, r, p int
	if _, err := fmt.Sscanf(string(lines[1]), "scrypt N=%d r=%d p=%d", &n, &r, &p); err != nil {
		return out, ErrCredentialsFormat
	}
	salt, err := base64.StdEncoding.DecodeString(string(lines[2]))
	if err != nil {
		return out, ErrCredentialsFormat
	}
	nonce, err := base64.StdEncoding.DecodeString(string(lines[3]))
	if err != nil {
		return out, ErrCredentialsFormat
	}
	sealed, err := base64.StdEncoding.DecodeString(string(bytes.TrimSpace(lines[4])))
	if err != nil {
		return out, ErrCredentialsFormat
	}
	header := fmt.Sprintf("%s\nscrypt N=%d r=%d p=%d\n%s\n%s\n", credentialsMagic, n, r, p,
		base64.StdEncoding.EncodeToString(salt), base64.StdEncoding.EncodeToString(nonce))
	key, err := scrypt.Key([]byte(passphrase), salt, n, r, p, scryptKeyLen)
	if err != nil {
		return out, ErrCredentialsFormat
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return out, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return out, err
	}
	if len(nonce) != gcm.NonceSize() {
		return out, ErrCredentialsFormat
	}
	body, err := gcm.Open(nil, nonce, sealed, []byte(header))
	if err != nil {
		return out, ErrCredentialsPassphrase
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return out, ErrCredentialsFormat
	}
	return out, nil
}
