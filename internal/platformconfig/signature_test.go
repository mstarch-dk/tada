package platformconfig

import (
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/ssh"
)

// newKey makes a key as a person does, and returns its file and its public part.
func newKey(t *testing.T) (file, public string) {
	t.Helper()
	file = filepath.Join(t.TempDir(), "key")
	out, err := exec.CommandContext(t.Context(), "ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-C", "a comment", "-f", file).CombinedOutput()
	require.NoError(t, err, "%s", out)
	content, err := os.ReadFile(file + ".pub") //nolint:gosec // of this test
	require.NoError(t, err)
	return file, strings.TrimSpace(string(content))
}

// git runs git in a directory, apart from the settings of whoever runs the test.
func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	command := exec.CommandContext(t.Context(), "git", append([]string{"-C", dir}, args...)...)
	command.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "GIT_TERMINAL_PROMPT=0",
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com")
	out, err := command.CombinedOutput()
	require.NoError(t, err, "git %v: %s", args, out)
	return string(out)
}

func sign(t *testing.T, dir, key, name, commit, message string) {
	t.Helper()
	git(t, dir, "-c", "gpg.format=ssh", "-c", "user.signingkey="+key, "tag", "--sign", "--message", message, name, commit)
}

func TestVerify(t *testing.T) {
	mine, public := newKey(t)
	other, _ := newKey(t)
	signers, err := ParseSigners("# who may sign\n\nmartin 1-2 " + public + "\n")
	require.NoError(t, err)
	dir := t.TempDir()
	git(t, dir, "init", "--quiet")
	git(t, dir, "commit", "--quiet", "--allow-empty", "--message", "x")
	commit := strings.TrimSpace(git(t, dir, "rev-parse", "HEAD"))
	sum := strings.Repeat("a", 64)
	tag := func(key, name, message string) string {
		sign(t, dir, key, name, commit, message)
		return git(t, dir, "cat-file", "tag", name)
	}

	good := tag(mine, "v1", "x\n\n"+HashLine(sum))
	found, err := signers.verify(good)
	require.NoError(t, err)
	require.Equal(t, release{1, commit, sum}, found)

	git(t, dir, "tag", "--annotate", "--message", HashLine(sum), "v2", commit)
	unsigned := git(t, dir, "cat-file", "tag", "v2")
	git(t, dir, "tag", "--delete", "v2")
	for name, c := range map[string]struct{ tag, want string }{
		"unsigned":        {unsigned, "no SSH signature"},
		"another key":     {tag(other, "v2", HashLine(sum)), "may not sign version 2"},
		"another number":  {tag(mine, "v3", HashLine(sum)), "may not sign version 3"},
		"another name":    {tag(mine, "release", HashLine(sum)), "not a tag v<number>"},
		"no hash":         {tag(mine, "v4", "x"), "definitions-sha256"},
		"two hashes":      {tag(mine, "v5", HashLine(sum)+"\n"+HashLine(sum)), "definitions-sha256"},
		"changed hash":    {strings.Replace(good, sum, strings.Repeat("b", 64), 1), "does not fit the text"},
		"changed number":  {strings.Replace(good, "tag v1", "tag v2", 1), "does not fit the text"},
		"text after":      {good + "x", "not complete"},
		"half":            {good[:len(good)-60], "not complete"},
		"other signature": {good[:strings.Index(good, signatureStart)] + signatureStart + "\nAAAA\n-----END SSH SIGNATURE-----", "not a signature of SSH"},
	} {
		_, err := signers.verify(c.tag)
		require.ErrorContains(t, err, c.want, name)
	}

	// A signature that the same key made for something else.
	text := good[:strings.Index(good, signatureStart)]
	command := exec.CommandContext(t.Context(), "ssh-keygen", "-Y", "sign", "-f", mine, "-n", "file")
	command.Stdin = strings.NewReader(text)
	armored, err := command.Output()
	require.NoError(t, err)
	_, err = signers.verify(text + string(armored))
	require.ErrorContains(t, err, "made for something else")
}

// TestSecurityKey makes the signature of a security key, which needs a touch.
func TestSecurityKey(t *testing.T) {
	public, private, err := ed25519.GenerateKey(nil)
	require.NoError(t, err)
	const application = "ssh:"
	blob := ssh.Marshal(struct {
		Type        string
		Key         []byte
		Application string
	}{ssh.KeyAlgoSKED25519, public, application})
	signers, err := ParseSigners("martin 1- " + ssh.KeyAlgoSKED25519 + " " + base64.StdEncoding.EncodeToString(blob))
	require.NoError(t, err)
	text := "object " + strings.Repeat("a", 40) + "\ntype commit\ntag v7\ntagger t <t@example.com> 1 +0000\n\n" + HashLine(strings.Repeat("a", 64)) + "\n"
	tag := func(flags byte) string {
		sum := sha512.Sum512([]byte(text))
		signed := sha256.Sum256(append([]byte("SSHSIG"), ssh.Marshal(struct {
			Namespace, Reserved, Algorithm string
			Digest                         []byte
		}{"git", "", "sha512", sum[:]})...))
		app := sha256.Sum256([]byte(application))
		counter := []byte{0, 0, 0, 1}
		message := append(append(append(app[:], flags), counter...), signed[:]...)
		signature := append(ssh.Marshal(struct {
			Type string
			Blob []byte
		}{ssh.KeyAlgoSKED25519, ed25519.Sign(private, message)}), append([]byte{flags}, counter...)...)
		envelope := append([]byte("SSHSIG"), ssh.Marshal(struct {
			Version                   uint32
			Key                       []byte
			Namespace, Reserved, Hash string
			Signature                 []byte
		}{1, blob, "git", "", "sha512", signature})...)
		return text + signatureStart + "\n" + base64.StdEncoding.EncodeToString(envelope) + "\n-----END SSH SIGNATURE-----\n"
	}
	found, err := signers.verify(tag(1))
	require.NoError(t, err)
	require.Equal(t, 7, found.Version)
	_, err = signers.verify(tag(0))
	require.ErrorContains(t, err, "user presence")
}

func TestParseSigners(t *testing.T) {
	_, public := newKey(t)
	signers, err := ParseSigners("a 1-41 " + public + "\nb 42- " + public)
	require.NoError(t, err)
	require.Len(t, signers, 2)
	require.Equal(t, 41, signers[0].Last)
	for _, text := range []string{
		"", "# nobody", "a " + public, "a 0- " + public, "a 5-4 " + public, "a 1 " + public, "a 1-x " + public,
		"a 1- ssh-ed25519 AAAA", "a 1- ssh-rsa " + strings.Fields(public)[1], "a 1- ssh-ed25519 ?",
	} {
		_, err := ParseSigners(text)
		require.Error(t, err, text)
	}
}
