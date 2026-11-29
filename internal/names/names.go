// Package names generates Docker-style environment names. It is provider- and
// filesystem-neutral and never touches the host config directory.
package names

import (
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
)

var adjectives = []string{
	"brave", "calm", "clever", "curious", "eager", "gentle", "happy", "jolly",
	"keen", "lively", "merry", "nimble", "proud", "quiet", "rapid", "sharp",
	"silly", "swift", "tidy", "witty",
}

var animals = []string{
	"badger", "beaver", "bison", "cat", "dobie", "dolphin", "falcon", "fox",
	"gecko", "heron", "koala", "lemur", "lynx", "otter", "panda", "puffin",
	"raven", "tiger", "whale", "wolf",
}

// randomIndex is package-level so tests can make generation deterministic.
var randomIndex = cryptoIndex

// Generate returns an unused adjective_animal name. The collision check lets
// callers pass a store lookup without this package knowing about environments.
func Generate(used func(string) bool) (string, error) {
	if used == nil {
		used = func(string) bool { return false }
	}
	for attempt := 0; attempt < 100; attempt++ {
		adjective, err := pick(adjectives)
		if err != nil {
			return "", err
		}
		animal, err := pick(animals)
		if err != nil {
			return "", err
		}
		candidate := adjective + "_" + animal
		if !used(candidate) {
			return candidate, nil
		}
		for suffix := 2; suffix <= 20; suffix++ {
			next := fmt.Sprintf("%s_%d", candidate, suffix)
			if !used(next) {
				return next, nil
			}
		}
	}
	return "", errors.New("could not generate a unique environment name")
}

func pick(values []string) (string, error) {
	index, err := randomIndex(len(values))
	if err != nil {
		return "", fmt.Errorf("generate environment name: %w", err)
	}
	return values[index], nil
}

func cryptoIndex(length int) (int, error) {
	value, err := rand.Int(rand.Reader, big.NewInt(int64(length)))
	if err != nil {
		return 0, err
	}
	return int(value.Int64()), nil
}
