// Copyright 2025 The age Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.
//
// The stanza classification tables and Postquantum logic below are copied from
// filippo.io/age internal/inspect/inspect.go @ v1.4.0 (BSD-3-Clause), per
// D-006, because that package is not importable.

package inspect

import "strings"

// classicStanzas maps the recipient stanza types known not to be post-quantum
// to the public key algorithm they rely on.
var classicStanzas = map[string]string{
	"X25519":      "ECC",
	"ssh-ed25519": "ECC",
	"p256tagv2":   "ECC",
	"p256tag":     "ECC",
	"piv-p256":    "ECC", // age-plugin-yubikey, age-plugin-se
	"tpm-ecc":     "ECC", // age-plugin-tpm
	"tlock":       "ECC", // tlock, age-plugin-tlock (BLS12-381 pairings)
	"ledger-k256": "ECC", // age-plugin-ledger
	"ssh-rsa":     "RSA",
	// OpenPGP public key encryption, where the algorithm depends on the key.
	"gpg-v1":          "ECC or RSA", // age-plugin-gpg
	"resign-pkesk-v1": "ECC or RSA", // age-plugin-resign
}

// postquantumStanzas are the recipient stanza types known to be post-quantum.
var postquantumStanzas = map[string]bool{
	"mlkem768x25519":              true,
	"scrypt":                      true,
	"mlkem768p256tagv2":           true,
	"mlkem768p256tag":             true,
	"age-encryption.org/fido2prf": true, // typage, age-plugin-fido2prf (symmetric)
	"fido":                        true, // age-plugin-fido (symmetric)
	"sntrup761x25519":             true, // age-plugin-sntrup761x25519
}

// ClassicAlgorithm returns the public key algorithm that a recipient stanza
// type relies on ("ECC", "RSA", or "ECC or RSA"), if the type is known not to
// be post-quantum. Otherwise, it returns the empty string.
func ClassicAlgorithm(stanzaType string) string {
	return classicStanzas[stanzaType]
}

// Postquantum reports whether a file with the given recipient stanza types is
// secure against quantum computers: "no" if any type is known classic,
// otherwise "unknown" if any is unrecognised, otherwise "yes". Types ending
// in "-grease" are ignored.
func Postquantum(stanzaTypes []string) string {
	pq := "yes"
	for _, t := range stanzaTypes {
		switch {
		case ClassicAlgorithm(t) != "":
			return "no"
		case strings.HasSuffix(t, "-grease"):
		case !postquantumStanzas[t]:
			pq = "unknown"
		}
	}
	return pq
}

// StanzaPQ classifies a single stanza type: "yes", "no", "unknown", or
// "ignored" for "-grease" stanzas.
func StanzaPQ(t string) string {
	switch {
	case ClassicAlgorithm(t) != "":
		return "no"
	case strings.HasSuffix(t, "-grease"):
		return "ignored"
	case postquantumStanzas[t]:
		return "yes"
	}
	return "unknown"
}
