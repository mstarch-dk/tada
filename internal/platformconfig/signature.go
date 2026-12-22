package platformconfig

import (
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/crypto/ssh"
)

// Signer is a person whose signature releases the versions First to Last.
type Signer struct {
	Name        string
	First, Last int
	Key         ssh.PublicKey
}

// Signers are all who may sign.
type Signers []Signer

// ParseSigners reads lines of the form
//
//	martin 1-41 ssh-ed25519 AAAA... comment
//
// 42- has no end. Empty lines and those with # are left out.
func ParseSigners(text string) (Signers, error) {
	var signers Signers
	for number, line := range strings.Split(text, "\n") {
		if line = strings.TrimSpace(line); line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		signer, err := parseSigner(line)
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", number+1, err)
		}
		signers = append(signers, signer)
	}
	if len(signers) == 0 {
		return nil, errors.New("there is no key")
	}
	return signers, nil
}

func parseSigner(line string) (Signer, error) {
	fields := strings.Fields(line)
	if len(fields) < 4 {
		return Signer{}, errors.New("want <name> <first>-<last> <type> <key>")
	}
	first, last, ok := strings.Cut(fields[1], "-")
	signer := Signer{Name: fields[0], Last: math.MaxInt32}
	var err error
	if signer.First, err = strconv.Atoi(first); err != nil || !ok || signer.First < 1 {
		return Signer{}, fmt.Errorf("%q is not a range of versions, such as 1-41 or 42-", fields[1])
	}
	if last != "" {
		if signer.Last, err = strconv.Atoi(last); err != nil || signer.Last < signer.First {
			return Signer{}, fmt.Errorf("%q is not a range of versions, such as 1-41 or 42-", fields[1])
		}
	}
	data, err := base64.StdEncoding.DecodeString(fields[3])
	if err != nil {
		return Signer{}, fmt.Errorf("the key is not base64: %w", err)
	}
	if signer.Key, err = ssh.ParsePublicKey(data); err != nil {
		return Signer{}, err
	}
	if kind := signer.Key.Type(); kind != fields[2] || kind != ssh.KeyAlgoED25519 && kind != ssh.KeyAlgoSKED25519 {
		return Signer{}, fmt.Errorf("the key has the type %s; want %s or %s", kind, ssh.KeyAlgoED25519, ssh.KeyAlgoSKED25519)
	}
	return signer, nil
}

const signatureStart = "-----BEGIN SSH SIGNATURE-----"

// release is what the text of a tag says.
type release struct {
	Version int
	Commit  string
	SHA256  string
}

var (
	tagText  = regexp.MustCompile(`\Aobject ([0-9a-f]{40}|[0-9a-f]{64})\ntype commit\ntag v([1-9][0-9]{0,8})\ntagger [^\n]*\n\n`)
	hashLine = regexp.MustCompile(`(?m)^definitions-sha256: ([0-9a-f]{64})$`)
)

// HashLine is the line in the message of a tag that names the content.
func HashLine(sha256 string) string { return "definitions-sha256: " + sha256 }

// verify returns what a signed tag releases. tag is the object of git as it is.
func (s Signers) verify(tag string) (release, error) {
	at := strings.LastIndex(tag, "\n"+signatureStart)
	if at < 0 {
		return release{}, errors.New("it has no SSH signature")
	}
	text, armored := tag[:at+1], tag[at+1:]
	head := tagText.FindStringSubmatch(text)
	if head == nil {
		return release{}, errors.New("it is not a tag v<number> of a commit")
	}
	hashes := hashLine.FindAllStringSubmatch(text, -1)
	if len(hashes) != 1 {
		return release{}, errors.New("its message must have one line definitions-sha256")
	}
	version, err := strconv.Atoi(head[2])
	if err != nil {
		return release{}, err
	}
	key, err := signedBy(text, armored)
	if err != nil {
		return release{}, err
	}
	for _, signer := range s {
		if version >= signer.First && version <= signer.Last && string(signer.Key.Marshal()) == string(key.Marshal()) {
			return release{version, head[1], hashes[0][1]}, nil
		}
	}
	return release{}, fmt.Errorf("the key %s may not sign version %d", ssh.FingerprintSHA256(key), version)
}

// signedBy checks a signature that ssh-keygen made for git, and returns its key.
// The format is in PROTOCOL.sshsig of OpenSSH.
func signedBy(text, armored string) (ssh.PublicKey, error) {
	body, rest, ok := strings.Cut(strings.TrimPrefix(armored, signatureStart), "-----END SSH SIGNATURE-----")
	if !ok || strings.TrimSpace(rest) != "" {
		return nil, errors.New("the signature is not complete")
	}
	data, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(body), ""))
	if err != nil {
		return nil, fmt.Errorf("the signature is not base64: %w", err)
	}
	const magic = "SSHSIG"
	var envelope struct {
		Version                             uint32
		Key, Namespace, Reserved, Algorithm string
		Signature                           []byte
	}
	content, ok := strings.CutPrefix(string(data), magic)
	if !ok {
		return nil, errors.New("this is not a signature of SSH")
	}
	if err := ssh.Unmarshal([]byte(content), &envelope); err != nil {
		return nil, err
	}
	if envelope.Version != 1 || envelope.Namespace != "git" {
		return nil, errors.New("the signature was made for something else")
	}
	var digest []byte
	switch envelope.Algorithm {
	case "sha512":
		sum := sha512.Sum512([]byte(text))
		digest = sum[:]
	case "sha256":
		sum := sha256.Sum256([]byte(text))
		digest = sum[:]
	default:
		return nil, fmt.Errorf("unknown hash %q", envelope.Algorithm)
	}
	key, err := ssh.ParsePublicKey([]byte(envelope.Key))
	if err != nil {
		return nil, err
	}
	var signature ssh.Signature
	if err := ssh.Unmarshal(envelope.Signature, &signature); err != nil {
		return nil, err
	}
	signed := append([]byte(magic), ssh.Marshal(struct {
		Namespace, Reserved, Algorithm string
		Digest                         []byte
	}{envelope.Namespace, envelope.Reserved, envelope.Algorithm, digest})...)
	if err := key.Verify(signed, &signature); err != nil {
		return nil, errors.New("the signature is wrong: the text was changed")
	}
	// A security key says whether somebody touched it.
	if key.Type() == ssh.KeyAlgoSKED25519 && (len(signature.Rest) == 0 || signature.Rest[0]&1 == 0) {
		return nil, errors.New("nobody touched the security key")
	}
	return key, nil
}
