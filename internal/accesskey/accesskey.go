// Package accesskey is the key the admin creates in the panel for someone to sign up:
// SHADE-XXXX-XXXX-XXXX, whose last character checks the others.
package accesskey

import (
	"io"
	"regexp"
	"strings"
)

const (
	Prefix = "SHADE-"

	// alphabet leaves out letters and digits that read alike, as room codes do. Its length is
	// prime, which is what lets checksum catch any wrong character and any two swapped.
	alphabet = "ABCDEFGHJKMNPQRSTUVWXYZ23456789"
	groupLen = 4
	keyLen   = 3 * groupLen
)

var (
	pattern = regexp.MustCompile(`\bSHADE[- ]?([A-Z0-9]{4})[- ]?([A-Z0-9]{4})[- ]?([A-Z0-9]{4})\b`)
	bare    = regexp.MustCompile(`^([A-Z0-9]{4})[- ]?([A-Z0-9]{4})[- ]?([A-Z0-9]{4})$`)
)

// New draws a key: 11 random characters, 54 bits, and their check character.
func New(random io.Reader) (string, error) {
	chars := make([]byte, 0, keyLen)
	b := make([]byte, 1)
	for len(chars) < keyLen-1 {
		if _, err := io.ReadFull(random, b); err != nil {
			return "", err
		}
		// Past the last multiple of the alphabet, the first letters would come up more often.
		if limit := 256 / len(alphabet) * len(alphabet); int(b[0]) < limit {
			chars = append(chars, alphabet[int(b[0])%len(alphabet)])
		}
	}
	sum, _ := checksum(string(chars) + alphabet[:1])
	return format(string(chars) + string(alphabet[(len(alphabet)-sum)%len(alphabet)])), nil
}

// Parse finds a key in what a person typed or pasted, alone or inside the message it came in,
// and returns it as New spells it. ok is false when there is none or it has a typo.
func Parse(text string) (key string, ok bool) {
	text = strings.ToUpper(strings.TrimSpace(text))
	found := pattern.FindAllStringSubmatch(text, -1)
	if groups := bare.FindStringSubmatch(text); groups != nil {
		found = append(found, groups)
	}
	for _, groups := range found {
		chars := strings.Join(groups[1:], "")
		if sum, valid := checksum(chars); valid && sum == 0 {
			return format(chars), true
		}
	}
	return "", false
}

// checksum weighs each character by its place: 0 for a right key. ok is false for a character
// outside the alphabet.
func checksum(chars string) (sum int, ok bool) {
	for i := range len(chars) {
		value := strings.IndexByte(alphabet, chars[i])
		if value < 0 {
			return 0, false
		}
		sum += (keyLen - i) * value
	}
	return sum % len(alphabet), true
}

func format(chars string) string {
	return Prefix + chars[:groupLen] + "-" + chars[groupLen:2*groupLen] + "-" + chars[2*groupLen:]
}
