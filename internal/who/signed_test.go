// test-schema: github.com/slayer-engine/scrith/doc/test-schema.md#v1

package who_test

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/janearc/puzzlemouth/config"
	"github.com/janearc/puzzlemouth/internal/who"
	"pgregory.net/rapid"
)

// keygen runs ssh-keygen with no agent, so a test never reaches a real
// key or asks anyone for Touch ID.
func keygen(t *testing.T, args ...string) {
	t.Helper()
	cmd := exec.Command("ssh-keygen", args...)
	cmd.Env = append(os.Environ(), "SSH_AUTH_SOCK=")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("ssh-keygen %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}

// signed makes a throwaway key and a file signed with it for space. Any
// options go on to ssh-keygen. It gives the file's path and the key's
// public line.
func signed(t *testing.T, space string, options ...string) (string, string) {
	t.Helper()
	if _, err := exec.LookPath("ssh-keygen"); err != nil {
		t.Fatal("no ssh-keygen to sign with: this check cannot run")
	}
	dir := t.TempDir()
	key := filepath.Join(dir, "key")
	keygen(t, "-q", "-t", "ed25519", "-N", "", "-C", "", "-f", key)
	file := filepath.Join(dir, "gort")
	if err := os.WriteFile(file, []byte("a binary"), 0o644); err != nil {
		t.Fatal(err)
	}
	args := append([]string{"-Y", "sign", "-n", space, "-f", key}, options...)
	keygen(t, append(args, file)...)
	public, err := os.ReadFile(key + ".pub")
	if err != nil {
		t.Fatal(err)
	}
	return file, strings.TrimSpace(string(public))
}

// rewritten lets a test damage one part of the signature beside file. It
// decodes the signature and changes it. Then it writes it back armoured.
func rewritten(t *testing.T, file string, change func([]byte) []byte) {
	t.Helper()
	armour, err := os.ReadFile(file + ".sig")
	if err != nil {
		t.Fatal(err)
	}
	body := strings.TrimSpace(string(armour))
	body = strings.TrimSuffix(strings.TrimPrefix(body, armourTop),
		armourBottom)
	encoded := strings.Join(strings.Fields(body), "")
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatal(err)
	}
	out := armourTop + "\n" +
		base64.StdEncoding.EncodeToString(change(raw)) + "\n" +
		armourBottom + "\n"
	if err := os.WriteFile(file+".sig", []byte(out), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestSignerVerifies
//
//	tests: who.SignedBy
//	behaviour: ssh-keygen signatures with either hash name their signer
//	ft:id=who.signed.signer_verifies
//	ft:role=correctness
//	ft:inputs=temp-files;child-process
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-10-09
func TestSignerVerifies(t *testing.T) {
	for _, options := range [][]string{nil, {"-O", "hashalg=sha256"}} {
		file, public := signed(t, "build", options...)
		got, err := signerAmong(file, map[string]string{"tester": public})
		if err != nil || got != "tester" {
			t.Errorf("signed with %q: got %q, %v; want tester",
				options, got, err)
		}
	}
}

// TestSignerWithoutSignature
//
//	tests: who.SignedBy
//	behaviour: a file with no signature has no signer and no error
//	ft:id=who.signed.signer_without_signature
//	ft:role=correctness
//	ft:inputs=temp-files
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-10-09
func TestSignerWithoutSignature(t *testing.T) {
	file := filepath.Join(t.TempDir(), "gort")
	got, err := signerAmong(file, map[string]string{})
	if err != nil || got != "" {
		t.Fatalf("got %q, %v; want nobody and no error", got, err)
	}
}

// TestSignerRefuses
//
//	tests: who.SignedBy
//	behaviour: a changed file, unknown or malformed key, or wrong namespace is refused
//	anti-test of: TestSignerVerifies
//	ft:id=who.signed.signer_refuses
//	ft:role=correctness
//	ft:inputs=temp-files;child-process
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-10-09
func TestSignerRefuses(t *testing.T) {
	file, _ := signed(t, "build")
	other, stranger := signed(t, "build")
	gitFile, gitPublic := signed(t, "git")
	if err := os.WriteFile(other, []byte("changed"), 0o644); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name, file, public, want string
	}{
		{"changed after signing", other, stranger, "does not match"},
		{"a key it does not know", file, stranger, "does not know"},
		{"made for git", gitFile, gitPublic, "not for a build"},
		{"malformed configured key", file, "ssh-ed25519 AAAA", "not an ed25519 public key"},
	}
	for _, example := range cases {
		got, err := signerAmong(example.file,
			map[string]string{"tester": example.public})
		if err == nil || !strings.Contains(err.Error(), example.want) {
			t.Errorf("%s: got %q, %v; want an error saying %q",
				example.name, got, err, example.want)
		}
	}
}

func unsupportedVersion(raw []byte) []byte {
	const nextVersion = 2 // Defined as the next unsupported SSHSIG version.
	binary.BigEndian.PutUint32(raw[len(magic):], nextVersion)
	return raw
}

func extraField(raw []byte) []byte { return append(raw, 'x') }

func truncateSignature(raw []byte) []byte { return raw[:len(raw)-lengthBytes] }

func plainGreeting([]byte) []byte { return []byte("hello") }

// TestSignerRefusesDamage
//
//	tests: who.SignedBy
//	behaviour: a damaged signature blob is refused with the kind of damage
//	ft:id=who.signed.signer_refuses_damage
//	ft:role=correctness
//	ft:inputs=temp-files;child-process
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-10-09
func TestSignerRefusesDamage(t *testing.T) {
	cases := []struct {
		name   string
		change func([]byte) []byte
		want   string
	}{
		{"version 2", unsupportedVersion, "unknown version"},
		{"bytes left over", extraField, "left over"},
		{"cut short", truncateSignature, "cut short"},
		{"not ssh at all", plainGreeting, "not an ssh signature"},
	}
	for _, example := range cases {
		file, public := signed(t, "build")
		rewritten(t, file, example.change)
		got, err := signerAmong(file, map[string]string{"tester": public})
		if err == nil || !strings.Contains(err.Error(), example.want) {
			t.Errorf("%s: got %q, %v; want an error saying %q",
				example.name, got, err, example.want)
		}
	}
}

// The tests below make their own signatures, in Go. They need no
// ssh-keygen and no key anyone keeps. Each is what ssh-keygen -Y sign
// writes for the same key, file and namespace.

// sshString is data as the ssh wire format holds it: a four-byte length,
// then the bytes.
func sshString(data []byte) []byte {
	size := uint32(len(data))
	out := binary.BigEndian.AppendUint32(nil, size)
	return append(out, data...)
}

// joined is the ssh strings of parts, one after the other.
func joined(parts ...[]byte) []byte {
	var out []byte
	for _, part := range parts {
		out = append(out, sshString(part)...)
	}
	return out
}

// maker is a key a test signs with. Its seed is fixed and public: it
// signs nothing that matters.
type maker struct{ private ed25519.PrivateKey }

// makerFrom is the key whose seed is the letter repeated.
func makerFrom(letter string) maker {
	seed := bytes.Repeat([]byte(letter), ed25519.SeedSize)
	return maker{ed25519.NewKeyFromSeed(seed)}
}

// wire is the key as ssh holds it: its kind, then its bytes.
func (key maker) wire() []byte {
	public := key.private.Public().(ed25519.PublicKey)
	return joined([]byte("ssh-ed25519"), public)
}

// line is the key as an authorized_keys line holds it.
func (key maker) line() string {
	return "ssh-ed25519 " + base64.StdEncoding.EncodeToString(key.wire())
}

// digest is the body hashed as hash says. Any other hash gets sha512,
// since such a signature is refused before its digest is read.
func digest(body []byte, hash string) []byte {
	if hash == "sha256" {
		sum := sha256.Sum256(body)
		return sum[:]
	}
	sum := sha512.Sum512(body)
	return sum[:]
}

// signing is what to put in a signature the key makes: the namespace and
// the hash it names, and the kind it says the signature is.
type signing struct {
	space, hash, kind string
}

// good is a signing for a build, hashed with sha512.
var good = signing{"build", "sha512", "ssh-ed25519"}

// raw constructs SSH signature bytes independently of the verifier.
// TestSignerVerifies also checks interoperability with ssh-keygen.
func (key maker) raw(how signing, body []byte) []byte {
	return key.withReserved(how, body, nil)
}

func (key maker) withReserved(how signing, body, reserved []byte) []byte {
	hashed := digest(body, how.hash)
	payload := joined([]byte(how.space), reserved, []byte(how.hash), hashed)
	message := append([]byte("SSHSIG"), payload...)
	signed := ed25519.Sign(key.private, message)
	blob := joined([]byte(how.kind), signed)
	out := binary.BigEndian.AppendUint32([]byte(magic), version)
	fields := joined(key.wire(), []byte(how.space), reserved,
		[]byte(how.hash), blob)
	return append(out, fields...)
}

// version is the version of the ssh signature format. It's defined by
// ssh's PROTOCOL.sshsig: 1.
const version = 1

// The SSH signature header, footer, magic number and field width come from PROTOCOL.sshsig.
const (
	armourTop    = "-----BEGIN SSH SIGNATURE-----"
	armourBottom = "-----END SSH SIGNATURE-----"
	magic        = "SSHSIG"
	lengthBytes  = 4 // Defined SSH string length field width in bytes.
)

// armoured is raw as the text ssh-keygen writes.
func armoured(raw []byte) []byte {
	return []byte(armourTop + "\n" + base64.StdEncoding.EncodeToString(raw) +
		"\n" + armourBottom + "\n")
}

// failer is what the helpers need of a test: a testing.T and a rapid.T
// are both one.
type failer interface {
	Helper()
	Fatal(args ...any)
}

// scratch is the directory every test makes its files in. TestMain makes
// it and removes it.
var scratch string

// failedSetup is the exit code of a test run that could not make scratch.
// It's defined: 1.
const failedSetup = 1

// TestMain makes scratch for the tests and removes it after them.
func TestMain(suite *testing.M) {
	dir, err := os.MkdirTemp("", "who-test-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(failedSetup)
	}
	scratch = dir
	code := suite.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

// room is a directory of its own in scratch.
func room(test failer) string {
	test.Helper()
	dir, err := os.MkdirTemp(scratch, "room-")
	if err != nil {
		test.Fatal(err)
	}
	return dir
}

// placed is a file holding body, with the signature raw beside it. It is
// the file's path.
func placed(test failer, body, raw []byte) string {
	test.Helper()
	file := filepath.Join(room(test), "gort")
	if err := os.WriteFile(file, body, perm); err != nil {
		test.Fatal(err)
	}
	if err := os.WriteFile(file+".sig", armoured(raw), perm); err != nil {
		test.Fatal(err)
	}
	return file
}

// perm is the mode the test files are made with. It's defined: owner
// reads and writes, everyone else reads.
const perm = 0o644

// knownTo is the one key in a set of known keys, under the name tester.
func knownTo(key maker) map[string]string {
	return map[string]string{"tester": key.line()}
}

// hashes are the two a signature may name.
var hashes = []string{"sha256", "sha512"}

// The signature verifies and names the key's owner. Any body does, and
// either hash.
//
//	tests: who.SignedBy
//	behaviour: any body verifies under either hash, whatever the reserved field holds
//	ft:id=who.signed.a_signature_made_here_verifies
//	ft:role=property
//	ft:inputs=temp-files;seeded-rng:rapid
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-10-24
func TestASignatureMadeHereVerifies(t *testing.T) {
	rapid.Check(t, checkVerifies)
}

// checkVerifies is one draw of that property.
func checkVerifies(t *rapid.T) {
	body := rapid.SliceOf(rapid.Byte()).Draw(t, "body")
	hash := rapid.SampledFrom(hashes).Draw(t, "hash")
	key := makerFrom("a")
	how := signing{"build", hash, "ssh-ed25519"}
	reserved := rapid.SliceOf(rapid.Byte()).Draw(t, "reserved")
	file := placed(t, body, key.withReserved(how, body, reserved))
	if got, err := signerAmong(file, knownTo(key)); got != "tester" ||
		err != nil {
		t.Fatalf("%s: got %q, %v", hash, got, err)
	}
}

// Of two known keys, the signature names the one that made it.
//
//	tests: who.SignedBy
//	behaviour: of two known keys the one that signed is named
//	ft:id=who.signed.the_signature_names_its_key
//	ft:role=correctness
//	ft:inputs=temp-files
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-10-24
func TestTheSignatureNamesItsKey(t *testing.T) {
	first, second := makerFrom("a"), makerFrom("b")
	known := map[string]string{"first": first.line(),
		"second": second.line()}
	body := []byte("a binary")
	for name, key := range map[string]maker{"first": first,
		"second": second} {
		file := placed(t, body, key.raw(good, body))
		if got, err := signerAmong(file, known); got != name || err != nil {
			t.Errorf("signed by %s: got %q, %v", name, got, err)
		}
	}
}

// Anti-test: any change to the signed file is refused. The refusal says
// it changed.
//
//	tests: who.SignedBy
//	behaviour: a file with a byte appended no longer matches its signature
//	anti-test of: TestASignatureMadeHereVerifies
//	ft:id=who.signed.any_change_to_the_body_is_refused
//	ft:role=property
//	ft:inputs=temp-files;seeded-rng:rapid
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-10-24
func TestAnyChangeToTheBodyIsRefused(t *testing.T) {
	rapid.Check(t, checkBodyChanged)
}

// checkBodyChanged is one draw of that property.
func checkBodyChanged(t *rapid.T) {
	body := rapid.SliceOf(rapid.Byte()).Draw(t, "body")
	extra := rapid.Byte().Draw(t, "extra")
	other := append(bytes.Clone(body), extra)
	key := makerFrom("a")
	file := placed(t, other, key.raw(good, body))
	got, err := signerAmong(file, knownTo(key))
	if got != "" || err == nil || !strings.Contains(err.Error(),
		"does not match") {
		t.Fatalf("got %q, %v", got, err)
	}
}

const (
	// first is the first place in bytes. It's defined.
	first = 0
	// one is a place or a byte. It's defined.
	one = 1
)

// somewhereIn draws a place inside raw, named label.
func somewhereIn(t *rapid.T, raw []byte, label string) int {
	return rapid.IntRange(first, len(raw)-one).Draw(t, label)
}

// flipped is raw with the bits of the byte at place turned over.
func flipped(raw []byte, place int) []byte {
	out := bytes.Clone(raw)
	out[place] ^= flip
	return out
}

// flip turns over every bit of a byte. It's defined: all eight set.
const flip = 0xff

// Anti-test: changing any byte of a signature stops it verifying. It is
// a bounce and never a name.
//
//	tests: who.SignedBy
//	behaviour: flipping any one signature byte leaves no signer and an error
//	ft:id=who.signed.no_byte_of_a_signature_may_change
//	ft:role=property
//	ft:inputs=temp-files;seeded-rng:rapid
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-10-24
func TestNoByteOfASignatureMayChange(t *testing.T) {
	rapid.Check(t, checkByteChanged)
}

// checkByteChanged is one draw of that property.
func checkByteChanged(t *rapid.T) {
	body := rapid.SliceOf(rapid.Byte()).Draw(t, "body")
	key := makerFrom("a")
	whole := key.raw(good, body)
	place := somewhereIn(t, whole, "place")
	file := placed(t, body, flipped(whole, place))
	if got, err := signerAmong(file, knownTo(key)); got != "" || err == nil {
		t.Fatalf("byte %d changed: got %q, %v", place, got, err)
	}
}

// Anti-test: a signature cut anywhere is refused, whole or in part.
//
//	tests: who.SignedBy
//	behaviour: a signature truncated at any length is refused
//	ft:id=who.signed.no_signature_cut_short_verifies
//	ft:role=property
//	ft:inputs=temp-files;seeded-rng:rapid
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-10-24
func TestNoSignatureCutShortVerifies(t *testing.T) {
	rapid.Check(t, checkCutShort)
}

// checkCutShort is one draw of that property.
func checkCutShort(t *rapid.T) {
	body := rapid.SliceOf(rapid.Byte()).Draw(t, "body")
	key := makerFrom("a")
	whole := key.raw(good, body)
	at := somewhereIn(t, whole, "at")
	file := placed(t, body, whole[:at])
	if got, err := signerAmong(file, knownTo(key)); got != "" || err == nil {
		t.Fatalf("cut at %d: got %q, %v", at, got, err)
	}
}

// refusal is a signature that is wrong in one way: what it is signed
// with, and what the refusal says.
type refusal struct {
	how  signing
	says string
}

// refusals are the refusals, by what is wrong.
func refusals() map[string]refusal {
	return map[string]refusal{
		"a hash that is neither": {signing{"build", "md5", "ssh-ed25519"},
			"neither sha256 nor sha512"},
		"made for git": {signing{"git", "sha512", "ssh-ed25519"},
			"not for a build"},
		"not an ed25519 signature": {signing{"build", "sha512", "ssh-rsa"},
			"not an ed25519 signature"},
	}
}

// Anti-test: a signature with another hash, namespace or kind is
// refused. The refusal says which.
//
//	tests: who.SignedBy
//	behaviour: a wrong hash, namespace or signature kind is refused and named
//	ft:id=who.signed.a_signature_wrong_in_one_part_is_refused
//	ft:role=correctness
//	ft:inputs=temp-files
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-10-24
func TestASignatureWrongInOnePartIsRefused(t *testing.T) {
	key := makerFrom("a")
	body := []byte("a binary")
	for why, refusal := range refusals() {
		file := placed(t, body, key.raw(refusal.how, body))
		got, err := signerAmong(file, knownTo(key))
		if got != "" || err == nil ||
			!strings.Contains(err.Error(), refusal.says) {
			t.Errorf("%s: got %q, %v", why, got, err)
		}
	}
}

// Anti-test: a signature by a key that is not known is refused, and so
// is one by a known key whose line has no key in it.
//
//	tests: who.SignedBy
//	behaviour: a signature by a key outside the signers is refused as not known
//	anti-test of: TestTheSignatureNamesItsKey
//	ft:id=who.signed.a_key_not_known_is_refused
//	ft:role=correctness
//	ft:inputs=temp-files
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-10-24
func TestAKeyNotKnownIsRefused(t *testing.T) {
	body := []byte("a binary")
	stranger := makerFrom("a")
	file := placed(t, body, stranger.raw(good, body))
	for why, known := range map[string]map[string]string{
		"another key": knownTo(makerFrom("b")),
		"no keys":     {},
	} {
		got, err := signerAmong(file, known)
		if got != "" || err == nil ||
			!strings.Contains(err.Error(), "does not know") {
			t.Errorf("%s: got %q, %v", why, got, err)
		}
	}
}

// Anti-test: a known key that is not an ed25519 key cannot sign, even
// when the signature names that very key.
//
//	tests: who.SignedBy
//	behaviour: a signature naming a key that is not a sound ed25519 key is refused
//	ft:id=who.signed.a_known_key_that_is_not_ed25519_is_refused
//	ft:role=correctness
//	ft:inputs=temp-files
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-10-24
func TestAKnownKeyThatIsNotEd25519IsRefused(t *testing.T) {
	body := []byte("a binary")
	key := makerFrom("a")
	for why, wire := range map[string][]byte{
		"another kind": joined([]byte("ssh-rsa"), []byte("0123456789")),
		"a short key":  joined([]byte("ssh-ed25519"), []byte("short")),
		"not strings":  []byte("xx"),
	} {
		raw := key.raw(good, body)
		old, now := sshString(key.wire()), sshString(wire)
		raw = bytes.Replace(raw, old, now, one)
		file := placed(t, body, raw)
		known := map[string]string{"tester": "ssh-ed25519 " +
			base64.StdEncoding.EncodeToString(wire)}
		got, err := signerAmong(file, known)
		if got != "" || err == nil {
			t.Errorf("%s: got %q, %v", why, got, err)
		}
	}
}

// Anti-test: text that is not an armoured ssh signature is refused.
//
//	tests: who.SignedBy
//	behaviour: a signature file without armoured ssh signature data is refused
//	ft:id=who.signed.text_that_is_not_a_signature_is_refused
//	ft:role=correctness
//	ft:inputs=temp-files
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-10-24
func TestTextThatIsNotASignatureIsRefused(t *testing.T) {
	for why, text := range map[string]string{
		"no armour":  "hello",
		"empty":      "",
		"not base64": armourTop + "\n!!!\n" + armourBottom,
		"not a signature": armourTop + "\n" +
			base64.StdEncoding.EncodeToString([]byte("hello")) + "\n" +
			armourBottom,
	} {
		file := filepath.Join(room(t), "gort")
		if err := os.WriteFile(file, []byte("a"), perm); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file+".sig", []byte(text), perm); err != nil {
			t.Fatal(err)
		}
		known := knownTo(makerFrom("a"))
		got, err := signerAmong(file, known)
		if got != "" || err == nil ||
			!strings.Contains(err.Error(), "not an ssh signature") {
			t.Errorf("%s: got %q, %v", why, got, err)
		}
	}
}

// Anti-test: a signature file or a signed file that exists and cannot be
// read is an error, not nobody. Here each is a directory.
//
//	tests: who.SignedBy
//	behaviour: an unreadable signature or signed file is an error rather than no signer
//	ft:id=who.signed.a_file_that_cannot_be_read_is_an_error
//	ft:role=correctness
//	ft:inputs=temp-files
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-10-24
func TestAFileThatCannotBeReadIsAnError(t *testing.T) {
	key := makerFrom("a")
	body := []byte("a binary")
	dir := room(t)
	asDir := filepath.Join(dir, "gort")
	if err := os.MkdirAll(asDir+".sig", perm|dirBits); err != nil {
		t.Fatal(err)
	}
	if got, err := signerAmong(asDir, knownTo(key)); got != "" ||
		err == nil || strings.Contains(err.Error(), "does not know") {
		t.Errorf("a signature that is a directory: got %q, %v", got, err)
	}
	other := filepath.Join(dir, "second")
	if err := os.MkdirAll(other, perm|dirBits); err != nil {
		t.Fatal(err)
	}
	text := armoured(key.raw(good, body))
	if err := os.WriteFile(other+".sig", text, perm); err != nil {
		t.Fatal(err)
	}
	if got, err := signerAmong(other, knownTo(key)); got != "" ||
		err == nil {
		t.Errorf("a signed file that is a directory: got %q, %v", got, err)
	}
}

// dirBits make a directory searchable. It's defined: owner execute.
const dirBits = 0o100

// Of always names the command, and says it is unsigned exactly when no
// one signed it.
//
//	tests: who.Of
//	behaviour: unsigned is said exactly when there is no signer and the builder is named
//	ft:id=who.signed.of_names_the_command_and_who_signed_it
//	ft:role=property
//	ft:inputs=seeded-rng:rapid
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-10-24
func TestOfNamesTheCommandAndWhoSignedIt(t *testing.T) {
	rapid.Check(t, checkOf)
}

// checkOf is one draw of that property.
func checkOf(t *rapid.T) {
	word := rapid.StringMatching(`[a-z0-9-]{1,8}`)
	name := word.Draw(t, "name")
	builder := rapid.OneOf(rapid.Just(""), word).Draw(t, "who")
	sids := rapid.OneOf(rapid.Just(""), word).Draw(t, "sids")
	signer := rapid.OneOf(rapid.Just(""), word).Draw(t, "signer")
	got := who.Of(name, builder, sids, signer)
	unsigned := strings.Contains(got, name+" is not signed")
	signed := strings.Contains(got, name+" was signed by "+signer)
	if unsigned == (signer != "") || signed != (signer != "") {
		t.Fatalf("%q: %q", signer, got)
	}
	if builder != "" && !strings.Contains(got, "was built by "+builder) {
		t.Fatalf("who %q not in %q", builder, got)
	}
}

// Anti-test: with no builder Of says the build was plain go. It names no
// sessions.
//
//	tests: who.Of
//	behaviour: with no builder the build is called plain go and no sessions are listed
//	anti-test of: TestOfNamesTheCommandAndWhoSignedIt
//	ft:id=who.signed.of_with_no_builder_says_no_sessions
//	ft:role=property
//	ft:inputs=seeded-rng:rapid
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-10-24
func TestOfWithNoBuilderSaysNoSessions(t *testing.T) {
	rapid.Check(t, checkNoBuilder)
}

// checkNoBuilder is one draw of that property.
func checkNoBuilder(t *rapid.T) {
	sids := rapid.StringMatching(`[a-z0-9,]{0,12}`).Draw(t, "sids")
	got := who.Of("gort", "", sids, "")
	if !strings.Contains(got, "built by go rather than by game") ||
		strings.Contains(got, "last sessions") {
		t.Fatalf("%q: %q", sids, got)
	}
}

// Signer says the read error itself when the signature or the signed file
// cannot be read. It does not go on to complain about what it read.
//
//	tests: who.SignedBy
//	behaviour: a signature or signed file that is a directory returns the read error itself
//	ft:id=who.signed.an_unreadable_file_is_refused_with_the_read_error
//	ft:role=correctness
//	ft:inputs=temp-files
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-10-24
func TestAnUnreadableFileIsRefusedWithTheReadError(t *testing.T) {
	key := makerFrom("a")
	dir := room(t)
	asDir := filepath.Join(dir, "gort")
	if err := os.MkdirAll(asDir+".sig", perm|dirBits); err != nil {
		t.Fatal(err)
	}
	_, err := signerAmong(asDir, knownTo(key))
	if !errors.Is(err, syscall.EISDIR) {
		t.Errorf("a signature that is a directory: got %v", err)
	}
	other := filepath.Join(dir, "second")
	if err := os.MkdirAll(other, perm|dirBits); err != nil {
		t.Fatal(err)
	}
	raw := key.raw(good, []byte("a binary"))
	if err := os.WriteFile(other+".sig", armoured(raw), perm); err != nil {
		t.Fatal(err)
	}
	_, err = signerAmong(other, knownTo(key))
	if !errors.Is(err, syscall.EISDIR) {
		t.Errorf("a signed file that is a directory: got %v", err)
	}
}

// Anti-test: a readable signed file is not a read error.
//
//	tests: who.SignedBy
//	behaviour: a readable signed file and signature name the signer
//	anti-test of: TestAnUnreadableFileIsRefusedWithTheReadError
//	ft:id=who.signed.a_readable_file_is_not_a_read_error
//	ft:role=correctness
//	ft:inputs=temp-files
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-10-24
func TestAReadableFileIsNotAReadError(t *testing.T) {
	key := makerFrom("a")
	body := []byte("a binary")
	file := placed(t, body, key.raw(good, body))
	got, err := signerAmong(file, knownTo(key))
	if err != nil || got != "tester" {
		t.Errorf("got %q, %v; want tester", got, err)
	}
}

func checkArmour(t *testing.T, armour []byte) (string, error) {
	t.Helper()
	body := []byte("a binary")
	path := placed(t, body, nil)
	if err := os.WriteFile(path+".sig", armour, perm); err != nil {
		t.Fatal(err)
	}
	key := makerFrom("a")
	return signerAmong(path, knownTo(key))
}

// Armour with the top line missing is refused. So is armour with the
// bottom line missing.
//
//	tests: who.SignedBy
//	behaviour: armour missing its top line, bottom line or both is refused
//	ft:id=who.signed.half_an_armour_is_refused
//	ft:role=correctness
//	ft:inputs=temp-files
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-10-24
func TestHalfAnArmourIsRefused(t *testing.T) {
	key := makerFrom("a")
	raw := key.raw(good, []byte("a binary"))
	armour := armoured(raw)
	text := strings.TrimSpace(string(armour))
	noTop := strings.TrimPrefix(text, armourTop)
	noBottom := strings.TrimSuffix(text, armourBottom)
	neither := strings.TrimPrefix(noBottom, armourTop)
	for why, half := range map[string]string{"no top": noTop,
		"no bottom": noBottom, "neither": neither} {
		_, err := checkArmour(t, []byte(half))
		if err == nil || !strings.Contains(err.Error(), "not an ssh signature") {
			t.Errorf("%s: got %v", why, err)
		}
	}
}

// Anti-test: the same signature with both armour lines is read.
//
//	tests: who.SignedBy
//	behaviour: a fully armoured signature names its signer
//	anti-test of: TestHalfAnArmourIsRefused
//	ft:id=who.signed.whole_armour_is_read
//	ft:role=correctness
//	ft:inputs=temp-files
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-10-24
func TestWholeArmourIsRead(t *testing.T) {
	key := makerFrom("a")
	raw := key.raw(good, []byte("a binary"))
	name, err := checkArmour(t, armoured(raw))
	if err != nil {
		t.Fatal(err)
	}
	if name != "tester" {
		t.Errorf("got %q", name)
	}
}

// Signing that ends right after its version is cut short. The version is
// known.
//
//	tests: who.SignedBy
//	behaviour: a signature holding only magic and version is refused as cut short
//	ft:id=who.signed.a_signature_ending_at_its_version_is_cut_short
//	ft:role=correctness
//	ft:inputs=temp-files
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-10-24
func TestASignatureEndingAtItsVersionIsCutShort(t *testing.T) {
	atVersion := binary.BigEndian.AppendUint32([]byte(magic), version)
	_, err := checkArmour(t, armoured(atVersion))
	if err == nil || !strings.Contains(err.Error(), "cut short") {
		t.Errorf("ends at its version: got %v", err)
	}
}

// Anti-test: a signature that ends inside its version has an unknown
// version. So does one whose version is not 1.
//
//	tests: who.SignedBy
//	behaviour: a partial or unknown version number is refused as an unknown version
//	anti-test of: TestASignatureEndingAtItsVersionIsCutShort
//	ft:id=who.signed.a_signature_with_no_usable_version_is_refused
//	ft:role=correctness
//	ft:inputs=temp-files
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-10-24
func TestASignatureWithNoUsableVersionIsRefused(t *testing.T) {
	inside := make([]byte, versionBytes-one)
	short := append([]byte(magic), inside...)
	other := binary.BigEndian.AppendUint32([]byte(magic), version+one)
	for why, raw := range map[string][]byte{
		"inside the version": short,
		"another version":    other,
	} {
		_, err := checkArmour(t, armoured(raw))
		if err == nil || !strings.Contains(err.Error(), "unknown version") {
			t.Errorf("%s: got %v", why, err)
		}
	}
}

// versionBytes is how long the version is in a signature. It's defined by
// ssh's PROTOCOL.sshsig: a four-byte number.
const versionBytes = 4

// Signer refuses a known key of another kind as not ed25519. That holds
// when the key has the right length and is the key that signed.
//
//	tests: who.SignedBy
//	behaviour: an ssh-rsa labelled key is refused even with ed25519 bytes that signed
//	ft:id=who.signed.a_known_key_of_another_kind_is_refused_as_not_ed25519
//	ft:role=correctness
//	ft:inputs=temp-files
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-10-24
func TestAKnownKeyOfAnotherKindIsRefusedAsNotEd25519(t *testing.T) {
	body := []byte("a binary")
	key := makerFrom("a")
	public := key.private.Public().(ed25519.PublicKey)
	wire := joined([]byte("ssh-rsa"), public)
	old, now := sshString(key.wire()), sshString(wire)
	raw := bytes.Replace(key.raw(good, body), old, now, one)
	file := placed(t, body, raw)
	known := map[string]string{"tester": "ssh-ed25519 " +
		base64.StdEncoding.EncodeToString(wire)}
	got, err := signerAmong(file, known)
	if got != "" || err == nil || !strings.Contains(err.Error(), "not an ed25519") {
		t.Errorf("got %q, %v", got, err)
	}
}

// Anti-test: the same key under its own kind is accepted.
//
//	tests: who.SignedBy
//	behaviour: the key labelled ssh-ed25519 names its signer
//	anti-test of: TestAKnownKeyOfAnotherKindIsRefusedAsNotEd25519
//	ft:id=who.signed.the_same_key_under_its_own_kind_is_accepted
//	ft:role=correctness
//	ft:inputs=temp-files
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-10-24
func TestTheSameKeyUnderItsOwnKindIsAccepted(t *testing.T) {
	body := []byte("a binary")
	key := makerFrom("a")
	file := placed(t, body, key.raw(good, body))
	got, err := signerAmong(file, knownTo(key))
	if got != "tester" || err != nil {
		t.Errorf("got %q, %v", got, err)
	}
}

// shortLine is a key line whose key has too few bytes to be ed25519.
func (maker) shortLine() string {
	wire := joined([]byte("ssh-ed25519"), []byte("short"))
	return "ssh-ed25519 " + base64.StdEncoding.EncodeToString(wire)
}

// vouching is the signers a test vouches for: the test key "a" as ada.
func vouching(t *testing.T) who.Signers {
	t.Helper()
	var vouched who.Signers
	if err := addConfigured(&vouched, "ada", makerFrom("a").line()); err != nil {
		t.Fatal(err)
	}
	return vouched
}

// A configured signer is vouched for exactly as a known key was: SignedBy
// names it.
//
//	tests: who.SignedBy, Signer.Vouch
//	behaviour: a signer vouched from config is named for its signature
//	ft:id=who.signed.a_configured_signer_is_named_by_signed_by
//	ft:role=correctness
//	ft:inputs=temp-files
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-10-30
func TestAConfiguredSignerIsNamedBySignedBy(t *testing.T) {
	body := []byte("a binary")
	file := placed(t, body, makerFrom("a").raw(good, body))
	got, err := who.SignedBy(file, vouching(t))
	if got != "ada" || err != nil {
		t.Errorf("got %q, %v; want ada", got, err)
	}
}

// Anti-test: with no signer set, a signature is not vouched for. Signer
// names nobody, and says which key it does not know.
//
//	tests: who.SignedBy, Signers.Any
//	behaviour: with no signers a signature is refused as unknown and Any is false
//	anti-test of: TestAConfiguredSignerIsNamedBySignedBy
//	ft:id=who.signed.with_no_signer_nothing_is_vouched_for
//	ft:role=correctness
//	ft:inputs=temp-files
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-10-27
func TestWithNoSignerNothingIsVouchedFor(t *testing.T) {
	body := []byte("a binary")
	file := placed(t, body, makerFrom("a").raw(good, body))
	var nobody who.Signers
	got, err := who.SignedBy(file, nobody)
	if got != "" || err == nil ||
		!strings.Contains(err.Error(), "does not know") {
		t.Errorf("got %q, %v", got, err)
	}
	if nobody.Any() {
		t.Error("no signers was said to have one")
	}
}

// Anti-test: no signature is nobody and no error, whoever is vouched for.
//
//	tests: who.SignedBy
//	behaviour: an unsigned file has no signer whether or not anyone is vouched for
//	ft:id=who.signed.no_signature_is_nobody_who_is_vouched_for
//	ft:role=correctness
//	ft:inputs=temp-files
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-10-27
func TestNoSignatureIsNobodyWhoIsVouchedFor(t *testing.T) {
	bare := room(t) + "/gort"
	for _, vouched := range []who.Signers{{}, vouching(t)} {
		if got, err := who.SignedBy(bare, vouched); got != "" || err != nil {
			t.Errorf("got %q, %v", got, err)
		}
	}
}

// Anti-test: a path that is empty names no file, so no signature is read
// from the working directory and no one signed it.
//
//	tests: who.SignedBy
//	behaviour: an empty path gives no signer and no error
//	ft:id=who.signed.an_empty_path_has_no_signature
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-10-30
func TestAnEmptyPathHasNoSignature(t *testing.T) {
	if got, err := who.SignedBy("", vouching(t)); got != "" || err != nil {
		t.Errorf("got %q, %v", got, err)
	}
}

// A successfully configured key makes Any report true.
//
//	tests: Signers.Any, Signer.Vouch
//	behaviour: a set with a vouched signer says it has one
//	ft:id=who.signed.signers_with_one_say_any
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-10-27
func TestSignersWithOneSayAny(t *testing.T) {
	if !vouching(t).Any() {
		t.Error("a signer was added and Any is false")
	}
}

// An invalid signer line produces a config diagnostic and leaves the trust set empty.
//
//	tests: config.Schema.Read, who.Signer, Signers.Any
//	behaviour: a bad signer key line is refused at its line and nothing is trusted
//	ft:id=who.signed.config_refuses_invalid_signer_keys
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-12-06
func TestConfigRefusesInvalidSignerKeys(t *testing.T) {
	for why, line := range map[string]string{
		"empty":        "",
		"no key":       "ssh-ed25519",
		"another kind": "ssh-rsa " + makerFrom("a").line()[len("ssh-ed25519 "):],
		"not base64":   "ssh-ed25519 !!!",
		"not a key":    "ssh-ed25519 AAAA",
		"a short key":  "ssh-ed25519 " + shortKey(),
	} {
		var vouched who.Signers
		err := addConfigured(&vouched, "ada", line)
		if err == nil || !strings.Contains(err.Error(), "config:1: signer:") {
			t.Errorf("%s: %v", why, err)
		}
		if vouched.Any() {
			t.Errorf("%s: a refused line was kept", why)
		}
	}
}

// shortKey is an ed25519 key line's data with too few bytes in it.
func shortKey() string {
	return strings.TrimPrefix(
		(maker{}).shortLine(), "ssh-ed25519 ")
}

// A signer line is read from its name and its tail, and keeps the line it
// was on.
//
//	tests: config.Schema.Read, Signer.Vouch, Signer.LineNumber, who.SignedBy
//	behaviour: a signer line keeps its line number and vouches for that key
//	ft:id=who.signed.a_signer_is_read_from_its_line
//	ft:role=correctness
//	ft:inputs=temp-files
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-10-30
func TestASignerIsReadFromItsLine(t *testing.T) {
	key := makerFrom("a").line()
	got, err := readSigners(t, "# the signers\n\nsigner ada :: "+key+"\n")
	if err != nil {
		t.Fatal(err)
	}
	const configuredSigners = 1 // Defined by the single signer line above.
	if len(got.Signers) != configuredSigners {
		t.Fatalf("read %d signers", len(got.Signers))
	}
	const adaLine = 0 // Defined by the order of declarations in this file.
	signer := got.Signers[adaLine]
	var vouched who.Signers
	if err := signer.Vouch(&vouched); err != nil || !vouched.Any() || signer.LineNumber() != signerAt {
		t.Errorf("signer on line %d, vouch error %v", signer.LineNumber(), err)
	}
	body := []byte("configured key")
	file := placed(t, body, makerFrom("a").raw(good, body))
	name, err := who.SignedBy(file, vouched)
	if name != "ada" || err != nil {
		t.Fatal(name, err)
	}
}

// signerAt is the line a test's signer is on. It's defined.
const signerAt = 3

// signerFile is a config of signers, as pzm's own has them.
type signerFile struct {
	Signers []who.Signer `config:"signer,1,tail" help:"a person whose signature vouches"`
}

// readSigners is the text read as a config of signers.
func readSigners(t *testing.T, text string) (*signerFile, error) {
	t.Helper()
	schema, err := config.NewSchema[signerFile]()
	if err != nil {
		t.Fatal(err)
	}
	var got signerFile
	if err := schema.Read("config", []byte(text), &got); err != nil {
		return nil, err
	}
	return &got, nil
}

// Anti-test: a signer whose key is not an ed25519 key is refused, naming
// the line and why, and keeps nothing.
//
//	tests: config.Schema.Read, who.Signer
//	behaviour: a bad key fails the whole read with the line and gives no config
//	anti-test of: TestASignerIsReadFromItsLine
//	ft:id=who.signed.a_signer_with_a_bad_key_is_refused_and_keeps_nothing
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-10-30
func TestASignerWithABadKeyIsRefusedAndKeepsNothing(t *testing.T) {
	for why, key := range map[string]string{
		"no key":      "ssh-ed25519",
		"not base64":  "ssh-ed25519 !!!",
		"not a key":   "ssh-ed25519 AAAA",
		"a short key": "ssh-ed25519 " + shortKey(),
	} {
		got, err := readSigners(t, "signer ada :: "+key+"\n")
		if err == nil || got != nil ||
			!strings.Contains(err.Error(), "config:1: signer: ") {
			t.Errorf("%s: got %+v, %v", why, got, err)
		}
	}
}

// Anti-test: a name can be vouched for once.
//
//	tests: Signer.Vouch
//	behaviour: a second key under a vouched name is refused
//	ft:id=who.signed.vouch_refuses_a_name_twice
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-12-06
func TestVouchRefusesANameTwice(t *testing.T) {
	vouched := vouching(t)
	err := addConfigured(&vouched, "ada", makerFrom("b").line())
	if err == nil || !strings.Contains(err.Error(), "signer ada") ||
		!strings.Contains(err.Error(), "twice") {
		t.Errorf("got %v", err)
	}
}

var signerSchema, signerSchemaErr = config.NewSchema[signerFile]()

func addConfigured(trusted *who.Signers, name, key string) error {
	if signerSchemaErr != nil {
		return signerSchemaErr
	}
	var settings signerFile
	text := "signer " + name + " :: " + key + "\n"
	if err := signerSchema.Read("config", []byte(text), &settings); err != nil {
		return err
	}
	const firstSigner = 0 // Defined by the single configured line.
	return settings.Signers[firstSigner].Vouch(trusted)
}

// TestUnconfiguredSignerCannotGrantTrust
//
//	tests: Signer.Vouch, Signers.Any
//	behaviour: a zero Signer is refused and adds no trust
//	ft:id=who.signed.unconfigured_signer_cannot_grant_trust
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-12-06
func TestUnconfiguredSignerCannotGrantTrust(t *testing.T) {
	var signer who.Signer
	var trusted who.Signers
	if err := signer.Vouch(&trusted); err == nil || trusted.Any() {
		t.Fatal(err, trusted.Any())
	}
}

// Exercise the same signer index constructed from a tool config.
func signerAmong(path string, known map[string]string) (string, error) {
	var signers who.Signers
	for name, line := range known {
		if err := addConfigured(&signers, name, line); err != nil {
			return "", err
		}
	}
	return who.SignedBy(path, signers)
}

// TestEmptyBinaryPathCannotVerifyWorkingDirectorySignature
//
//	tests: who.SignedBy, Signer.Vouch
//	behaviour: an empty path ignores a .sig in the working directory and a missing file errors
//	ft:id=who.signed.empty_binary_path_cannot_verify_working_directory_signature
//	ft:role=regression
//	ft:inputs=temp-files
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-12-05
func TestEmptyBinaryPathCannotVerifyWorkingDirectorySignature(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	if err := os.WriteFile(".sig", []byte("irrelevant"), 0600); err != nil {
		t.Fatal(err)
	}
	if name, err := who.SignedBy("", who.Signers{}); err != nil || name != "" {
		t.Fatal(name, err)
	}
	var signers who.Signers
	if err := addConfigured(&signers, "test", "ssh-ed25519 !!!"); err == nil || !strings.Contains(err.Error(), "not base64") {
		t.Fatal(err)
	}
	body := []byte("binary")
	key := makerFrom("c")
	path := placed(t, body, key.raw(good, body))
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if _, err := signerAmong(path, knownTo(key)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
}

// TestSignerKeyCannotIdentifyTwoNames
//
//	tests: Signer.Vouch
//	behaviour: one key cannot be vouched for under two names
//	ft:id=who.signed.signer_key_cannot_identify_two_names
//	ft:role=correctness
//	ft:inputs=temp-files;child-process
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-12-06
func TestSignerKeyCannotIdentifyTwoNames(t *testing.T) {
	_, key := signed(t, "test")
	var signers who.Signers
	if err := addConfigured(&signers, "first", key); err != nil {
		t.Fatal(err)
	}
	if err := addConfigured(&signers, "second", key); err == nil || !strings.Contains(err.Error(), "same key as first") {
		t.Fatal(err)
	}
}

// TestSignatureRejectsExtraOrMissingWireFields
//
//	tests: who.SignedBy
//	behaviour: a surplus wire field is left over and a missing one is cut short
//	ft:id=who.signed.signature_rejects_extra_or_missing_wire_fields
//	ft:role=property
//	ft:inputs=temp-files;seeded-rng:rapid
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-12-06
func TestSignatureRejectsExtraOrMissingWireFields(t *testing.T) {
	rapid.Check(t, checkWireArity)
}

func checkWireArity(t *rapid.T) {
	key := makerFrom("a")
	contents := rapid.SliceOf(rapid.Byte()).Draw(t, "binary")
	reserved := rapid.SliceOf(rapid.Byte()).Draw(t, "reserved")
	raw := key.withReserved(good, contents, reserved)
	extra := rapid.SliceOf(rapid.Byte()).Draw(t, "extra field")
	surplus := append(bytes.Clone(raw), sshString(extra)...)
	missing := binary.BigEndian.AppendUint32([]byte(magic), version)
	fields := joined(key.wire(), []byte(good.space), reserved, []byte(good.hash))
	missing = append(missing, fields...)
	for diagnostic, data := range map[string][]byte{"left over": surplus, "cut short": missing} {
		path := placed(t, contents, data)
		signer, err := signerAmong(path, knownTo(key))
		if signer != "" || err == nil || !strings.Contains(err.Error(), diagnostic) {
			t.Fatalf("wanted %q, got %q and %v", diagnostic, signer, err)
		}
	}
}
