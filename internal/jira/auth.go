package jira

import (
	"errors"
	"fmt"
	"strings"

	"github.com/zalando/go-keyring"
)

const TokenService = "jira-herdr"

type TokenStore interface {
	Get(service, user string) (string, error)
	Set(service, user, secret string) error
}

type Keyring struct{}

func (Keyring) Get(service, user string) (string, error) {
	return keyring.Get(service, user)
}

func (Keyring) Set(service, user, secret string) error {
	return keyring.Set(service, user, secret)
}

func LoadToken(email string, store TokenStore) (string, error) {
	token, err := store.Get(TokenService, email)

	if errors.Is(err, keyring.ErrNotFound) {
		return "", ErrNoToken
	}

	if err != nil {
		return "", fmt.Errorf("read jira token from the system keyring: %w", err)
	}

	token = strings.TrimSpace(token)

	if token == "" {
		return "", ErrNoToken
	}

	return token, nil
}

func SaveToken(email, token string, store TokenStore) error {
	token = strings.TrimSpace(token)

	if token == "" {
		return ErrEmptyToken
	}

	if err := store.Set(TokenService, email, token); err != nil {
		return fmt.Errorf("store jira token in the system keyring: %w", err)
	}

	return nil
}
