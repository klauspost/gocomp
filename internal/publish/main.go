// Command publish uploads web/ to the host named in ~/gocomp/credentials.json.
//
// It is kept out of the gocomp binary so released builds carry no SSH client
// and nothing about where the maintainer's site lives.
package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"net"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

type credentials struct {
	Protocol string `json:"protocol"`
	Host     string `json:"host"`
	// HostKey pins the server's public key, as in known_hosts: "ssh-ed25519 AAAA...".
	HostKey  string `json:"hostkey"`
	User     string `json:"user"`
	Password string `json:"password"`
	// Path is the remote directory, relative to the login directory.
	Path string `json:"path"`
}

func main() {
	src := flag.String("src", "web", "directory to upload")
	flag.Parse()
	if err := run(*src); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(src string) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	file := filepath.Join(home, "gocomp", "credentials.json")
	b, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	var c credentials
	if err := json.Unmarshal(b, &c); err != nil {
		return fmt.Errorf("%s: %w", file, err)
	}
	if c.Protocol != "sftp" {
		return fmt.Errorf("%s: unsupported protocol %q, want \"sftp\"", file, c.Protocol)
	}
	if c.Password == "" {
		return fmt.Errorf("%s: password is empty", file)
	}
	return publishSFTP(c, file, src)
}

func publishSFTP(c credentials, file, src string) error {
	cfg := &ssh.ClientConfig{
		User: c.User,
		Auth: []ssh.AuthMethod{
			ssh.Password(c.Password),
			// Some hosts take the password only through keyboard-interactive.
			ssh.KeyboardInteractive(func(_, _ string, qs []string, _ []bool) ([]string, error) {
				ans := make([]string, len(qs))
				for i := range ans {
					ans[i] = c.Password
				}
				return ans, nil
			}),
		},
		Timeout: 30 * time.Second,
	}
	if c.HostKey == "" {
		cfg.HostKeyCallback = func(_ string, _ net.Addr, k ssh.PublicKey) error {
			fmt.Printf("%s presents this %s key: %s\nTrust it and save it to %s? [y/N] ", c.Host, k.Type(), ssh.FingerprintSHA256(k), file)
			ans, _ := bufio.NewReader(os.Stdin).ReadString('\n')
			if a := strings.ToLower(strings.TrimSpace(ans)); a != "y" && a != "yes" {
				return errors.New("host key not trusted, password not sent")
			}
			c.HostKey = string(bytes.TrimSpace(ssh.MarshalAuthorizedKey(k)))
			return save(file, c)
		}
	} else {
		k, _, _, _, err := ssh.ParseAuthorizedKey([]byte(c.HostKey))
		if err != nil {
			return fmt.Errorf("%s: hostkey: %w", file, err)
		}
		cfg.HostKeyCallback = ssh.FixedHostKey(k)
		// Without this the server may pick another of its keys, which the pin
		// would then reject. RSA keys sign with SHA-2 algorithms named apart
		// from the key type.
		cfg.HostKeyAlgorithms = []string{k.Type()}
		if k.Type() == ssh.KeyAlgoRSA {
			cfg.HostKeyAlgorithms = []string{ssh.KeyAlgoRSASHA512, ssh.KeyAlgoRSASHA256}
		}
	}
	addr := c.Host
	if _, _, err := net.SplitHostPort(addr); err != nil {
		addr = net.JoinHostPort(addr, "22")
	}
	conn, err := ssh.Dial("tcp", addr, cfg)
	if err != nil {
		return err
	}
	defer conn.Close()
	client, err := sftp.NewClient(conn, sftp.UseConcurrentWrites(true))
	if err != nil {
		return err
	}
	defer client.Close()

	start := time.Now()
	n, size, err := upload(client, src, c.Path)
	if err != nil {
		return err
	}
	fmt.Printf("uploaded %d files, %.1f MB, to %s:%s in %v\n", n, float64(size)/1e6, c.Host, c.Path, time.Since(start).Round(time.Millisecond))
	return nil
}

func save(file string, c credentials) error {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	// Keep characters such as & in a password readable in the file.
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(c); err != nil {
		return err
	}
	return os.WriteFile(file, b.Bytes(), 0o600)
}

// upload copies every file under src to dst, replacing what is there. Remote
// files with no local counterpart are left alone.
func upload(c *sftp.Client, src, dst string) (n int, size int64, err error) {
	err = filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		to := path.Join(dst, filepath.ToSlash(rel))
		if d.IsDir() {
			return c.MkdirAll(to)
		}
		f, err := os.Open(p)
		if err != nil {
			return err
		}
		defer f.Close()
		w, err := c.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_TRUNC)
		if err != nil {
			return fmt.Errorf("%s: %w", to, err)
		}
		written, err := io.Copy(w, f)
		if cerr := w.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return fmt.Errorf("%s: %w", to, err)
		}
		n++
		size += written
		return nil
	})
	return n, size, err
}
