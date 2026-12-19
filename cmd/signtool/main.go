// signtool — update relizlarini Ed25519 bilan imzolash. FAQAT build kompyuterda (yoki CI'da) ishlatiladi.
//
//	signtool keygen --out release           -> release.key (MAXFIY!) va release.pub
//	signtool sign --key release.key --version 1.2.0 --platform windows-amd64 --file agent.exe --url https://...
//	    -> serverga POST /api/updates/releases uchun tayyor JSON
//
// release.pub ichidagi qiymat build vaqtida binary'ga yoziladi:
//
//	-ldflags "-X github.com/yusufturaev707/agent-school-pc/internal/agent/version.ReleasePublicKey=$(cat release.pub)"
package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/yusufturaev707/agent-school-pc/pkg/protocol"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "foydalanish: signtool keygen | sign")
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "keygen":
		err = keygen(os.Args[2:])
	case "sign":
		err = sign(os.Args[2:])
	default:
		err = fmt.Errorf("noma'lum buyruq: %s", os.Args[1])
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "XATO:", err)
		os.Exit(1)
	}
}

func keygen(args []string) error {
	fs := flag.NewFlagSet("keygen", flag.ExitOnError)
	out := fs.String("out", "release", "fayl nomi prefiksi")
	_ = fs.Parse(args)

	if _, err := os.Stat(*out + ".key"); err == nil {
		return fmt.Errorf("%s.key allaqachon mavjud — ustidan yozilmaydi", *out)
	}
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return err
	}
	if err := os.WriteFile(*out+".key", []byte(base64.StdEncoding.EncodeToString(priv.Seed())), 0o600); err != nil {
		return err
	}
	return os.WriteFile(*out+".pub", []byte(base64.StdEncoding.EncodeToString(pub)), 0o644)
}

func sign(args []string) error {
	fs := flag.NewFlagSet("sign", flag.ExitOnError)
	keyPath := fs.String("key", "release.key", "maxfiy kalit fayli (yoki RELEASE_SIGNING_KEY env)")
	ver := fs.String("version", "", "1.2.0")
	platform := fs.String("platform", "", "windows-amd64 | linux-amd64 | darwin-arm64 ...")
	file := fs.String("file", "", "imzolanadigan binary")
	url := fs.String("url", "", "faylning yuklab olish manzili")
	_ = fs.Parse(args)
	if *ver == "" || *platform == "" || *file == "" {
		return fmt.Errorf("--version, --platform va --file majburiy")
	}

	seedB64 := os.Getenv("RELEASE_SIGNING_KEY") // CI'da secret sifatida beriladi
	if seedB64 == "" {
		data, err := os.ReadFile(*keyPath)
		if err != nil {
			return err
		}
		seedB64 = string(data)
	}
	seed, err := base64.StdEncoding.DecodeString(strings.TrimSpace(seedB64))
	if err != nil || len(seed) != ed25519.SeedSize {
		return fmt.Errorf("kalit yaroqsiz")
	}
	priv := ed25519.NewKeyFromSeed(seed)

	f, err := os.Open(*file)
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	size, err := io.Copy(h, f)
	if err != nil {
		return err
	}
	sum := hex.EncodeToString(h.Sum(nil))
	sig := ed25519.Sign(priv, protocol.ReleaseMessage(*ver, *platform, sum))

	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(map[string]any{
		"version": *ver, "platform": *platform, "channel": "stable", "url": *url,
		"sha256": sum, "size_bytes": size, "signature": base64.StdEncoding.EncodeToString(sig),
	})
}
