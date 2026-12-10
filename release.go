package main

import (
	"crypto/mldsa"
	_ "embed"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"strings"
)

// Releases carry two signatures: Ed25519 (ssh-keygen, .sig) and ML-DSA-65 (FIPS 204, .mldsa).
// An update is installed only if both verify, so it stays safe if either scheme is broken,
// including Ed25519 by a future quantum computer.

//go:embed deploy/release-signers-mldsa
var releaseMLDSA string

const releaseContext = "yet-another-pi-frame release v1"

func verifyRelease(file, sigFile string) error {
	pkb, err := base64.StdEncoding.DecodeString(strings.TrimSpace(releaseMLDSA))
	if err != nil {
		return err
	}
	pk, err := mldsa.NewPublicKey(mldsa.MLDSA65(), pkb)
	if err != nil {
		return err
	}
	msg, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	s, err := os.ReadFile(sigFile)
	if err != nil {
		return err
	}
	sig, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(s)))
	if err != nil {
		return err
	}
	if err := mldsa.Verify(pk, msg, sig, &mldsa.Options{Context: releaseContext}); err != nil {
		return errors.New("ML-DSA signature does not match")
	}
	return nil
}

// releaseTool: -release-key / -release-sign, used by deploy/release.sh on the maintainer's PC.
// The 32-byte seed is the whole private key; it never enters the repo.
func releaseTool(gen bool, keyPath, file string) error {
	if gen {
		k, err := mldsa.GenerateKey(mldsa.MLDSA65())
		if err != nil {
			return err
		}
		if err := os.WriteFile(keyPath, []byte(base64.StdEncoding.EncodeToString(k.Bytes())+"\n"), 0600); err != nil {
			return err
		}
		fmt.Println(base64.StdEncoding.EncodeToString(k.PublicKey().Bytes()))
		return nil
	}
	s, err := os.ReadFile(keyPath)
	if err != nil {
		return err
	}
	seed, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(s)))
	if err != nil {
		return err
	}
	k, err := mldsa.NewPrivateKey(mldsa.MLDSA65(), seed)
	if err != nil {
		return err
	}
	msg, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	sig, err := k.Sign(nil, msg, &mldsa.Options{Context: releaseContext})
	if err != nil {
		return err
	}
	return os.WriteFile(file+".mldsa", []byte(base64.StdEncoding.EncodeToString(sig)+"\n"), 0644)
}
