package who

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"hash"
	"io"
	"os"
	"strings"

	"github.com/janearc/puzzlemouth/config"
	"golang.org/x/crypto/cryptobyte"
)

// namespace is the purpose a build signature is made for, so a signature
// made for git cannot pass as one for a build. Sign with:
//
//	ssh-keygen -Y sign -n build -f KEY bin/NAME
const namespace = "build"

// Signers indexes the public keys trusted to verify builds. Its zero value trusts no keys.
type Signers struct {
	names map[string]struct{}
	byKey map[string]knownSigner
}

type knownSigner struct {
	name   string
	public [ed25519.PublicKeySize]byte
}

var _ config.LineSetter = (*Signer)(nil)

// Signer holds the name and key from one "signer NAME :: KEY" config line.
type Signer struct {
	name, wire string
	public     [ed25519.PublicKeySize]byte
	at         int
}

// LineNumber identifies the config line when a signer's key conflicts.
func (signer Signer) LineNumber() int { return signer.at }

// SetLine reads the signer's name and validates the Ed25519 public key in the tail.
func (signer *Signer) SetLine(line config.Line) error {
	wire, public, err := parseKey(line.Tail())
	if err != nil {
		return err
	}
	*signer = Signer{name: line.Words()[nameWord], wire: string(wire), public: [ed25519.PublicKeySize]byte(public), at: line.At()}
	return nil
}

// nameWord is the place of the name among a signer line's words. It's
// defined: a signer line takes one.
const nameWord = 0

// parseKey validates the SSH key and returns its wire form and public key.
func parseKey(line string) ([]byte, ed25519.PublicKey, error) {
	parts := strings.Fields(line)
	if len(parts) < pairFields || parts[kindField] != "ssh-ed25519" {
		return nil, nil, fmt.Errorf("%q is not an ssh-ed25519 key line", line)
	}
	wire, err := base64.StdEncoding.DecodeString(parts[dataField])
	if err != nil {
		return nil, nil, errors.New("the key is not base64")
	}
	kind, key, err := pair(wire)
	if err != nil || kind != "ssh-ed25519" ||
		len(key) != ed25519.PublicKeySize {
		return nil, nil, errors.New("the key is not an ed25519 public key")
	}
	return wire, key, nil
}

// Vouch registers the parsed key under its configured name.
func (signer Signer) Vouch(vouched *Signers) error {
	if signer.wire == "" {
		return errors.New("signer has no configured public key")
	}
	name := signer.name
	if _, twice := vouched.names[name]; twice {
		return fmt.Errorf("signer %s is set twice", name)
	}
	if vouched.names == nil {
		vouched.names = map[string]struct{}{}
		vouched.byKey = map[string]knownSigner{}
	}
	if prev, ok := vouched.byKey[signer.wire]; ok {
		return fmt.Errorf("signer %s uses the same key as %s", name, prev.name)
	}
	vouched.byKey[signer.wire] = knownSigner{name, signer.public}
	vouched.names[name] = struct{}{}
	return nil
}

// Any is whether anyone is vouched for.
func (vouched Signers) Any() bool { return len(vouched.names) > nothing }

// SignedBy verifies path+".sig" against the trusted keys and returns the signer’s name.
// An empty path or a missing signature returns an empty name and no error.
// An existing signature must verify, including when the trust set is empty.
func SignedBy(path string, vouched Signers) (string, error) {
	if path == "" {
		return "", nil
	}
	armour, err := os.ReadFile(path + ".sig")
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	sig, err := parseSignature(armour)
	if err != nil {
		return "", fmt.Errorf("%s.sig: %w", path, err)
	}
	if string(sig.namespace) != namespace {
		return "", fmt.Errorf("%s.sig was made for %q, not for a build",
			path, sig.namespace)
	}
	signer, ok := vouched.byKey[string(sig.key)]
	if !ok {
		return "", fmt.Errorf("%s.sig: signed by a key puzzlemouth does not know", path)
	}
	body, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer body.Close()
	digest, err := digestOf(body, string(sig.hash))
	if err != nil {
		return "", fmt.Errorf("%s.sig: %w", path, err)
	}
	if !ed25519.Verify(signer.public[:], sig.signedData(digest), sig.blob) {
		return "", fmt.Errorf("%s.sig does not match %s: the file "+
			"changed after it was signed, or the signature is "+
			"damaged", path, path)
	}
	return signer.name, nil
}

// signature is an ssh signature, the format ssh-keygen -Y sign writes.
type signature struct {
	key, namespace, reserved, hash, blob []byte
}

const (
	armourTop    = "-----BEGIN SSH SIGNATURE-----"
	armourBottom = "-----END SSH SIGNATURE-----"
	magic        = "SSHSIG"
)

// The layout of an ssh signature is defined by the sshsig format.
const (
	// lengthBytes is the size of the length before each string. It's
	// defined.
	lengthBytes = 4
	// signatureVersion is the one signature version there is. It's defined.
	signatureVersion = 1
	// pairFields is how many strings make a key or a signature. It's
	// defined.
	pairFields = 2
	// kindField is the place of the kind in a pair. It's defined.
	kindField = 0
	// dataField is the place of the bytes in a pair. It's defined.
	dataField = 1
	// nothing is a count of nothing. It's defined.
	nothing = 0
)

// parseSignature reads the armoured text ssh-keygen writes into its parts.
func parseSignature(armour []byte) (*signature, error) {
	body := strings.TrimSpace(string(armour))
	if !strings.HasPrefix(body, armourTop) ||
		!strings.HasSuffix(body, armourBottom) {
		return nil, errors.New("not an ssh signature")
	}
	body = strings.TrimSuffix(strings.TrimPrefix(body, armourTop),
		armourBottom)
	joined := strings.Join(strings.Fields(body), "")
	raw, err := base64.StdEncoding.DecodeString(joined)
	if err != nil || !bytes.HasPrefix(raw, []byte(magic)) {
		return nil, errors.New("not an ssh signature")
	}
	rest := raw[len(magic):]
	if len(rest) < lengthBytes ||
		binary.BigEndian.Uint32(rest) != signatureVersion {
		return nil, errors.New("an ssh signature of an " +
			"unknown version")
	}
	var sig signature
	var encoded []byte
	if err := readFields(rest[lengthBytes:], &sig.key, &sig.namespace, &sig.reserved, &sig.hash, &encoded); err != nil {
		return nil, err
	}
	kind, blob, err := pair(encoded)
	if err != nil || kind != "ssh-ed25519" {
		return nil, errors.New("not an ed25519 signature")
	}
	sig.blob = blob
	return &sig, nil
}

// signedData constructs the OpenSSH signature payload from its magic, namespace,
// reserved field, hash algorithm and file digest.
func (sig signature) signedData(digest []byte) []byte {
	out := []byte(magic)
	for _, part := range [][]byte{sig.namespace, sig.reserved, sig.hash,
		digest} {
		size := uint32(len(part))
		out = binary.BigEndian.AppendUint32(out, size)
		out = append(out, part...)
	}
	return out
}

// digestOf hashes a file using the algorithm specified in the signature.
func digestOf(body io.Reader, algorithm string) ([]byte, error) {
	var digest hash.Hash
	switch algorithm {
	case "sha256":
		digest = sha256.New()
	case "sha512":
		digest = sha512.New()
	default:
		return nil, fmt.Errorf("signed with %q, which is neither sha256 nor sha512", algorithm)
	}
	if _, err := io.Copy(digest, body); err != nil {
		return nil, err
	}
	return digest.Sum(nil), nil
}

// pair reads the kind and bytes of an ssh key or signature.
func pair(wire []byte) (string, []byte, error) {
	var kind, data []byte
	err := readFields(wire, &kind, &data)
	return string(kind), data, err
}

// readFields consumes one length-prefixed SSH string for each destination.
func readFields(raw []byte, destinations ...*[]byte) error {
	wire := cryptobyte.String(raw)
	for _, field := range destinations {
		var size uint32
		if !wire.ReadUint32(&size) || !wire.ReadBytes(field, int(size)) {
			return errors.New("an ssh signature cut short")
		}
	}
	if !wire.Empty() {
		return errors.New("an ssh signature with bytes left over")
	}
	return nil
}
