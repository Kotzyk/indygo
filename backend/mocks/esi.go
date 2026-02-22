package mocks

import (
	"context"
	"errors"

	esiclient "github.com/kotzyk/indygo/esi_client"
)

// OAuthAuthenticator is a test double for esiclient.OAuthAuthenticator.
type OAuthAuthenticator struct {
	ExchangeErr          error
	Identity             esiclient.OAuthIdentity
	LastState            string
	LastScopes           []string
	LastExchangeCode     string
	LastExchangeState    string
	LastExchangeExpected string
}

func (o *OAuthAuthenticator) AuthorizeURL(state string, scopes []string) string {
	o.LastState = state
	o.LastScopes = append([]string(nil), scopes...)
	return "https://login.example.test/authorize?state=" + state
}

func (o *OAuthAuthenticator) ExchangeCode(_ context.Context, code, state, expectedState string) (esiclient.OAuthIdentity, error) {
	o.LastExchangeCode = code
	o.LastExchangeState = state
	o.LastExchangeExpected = expectedState
	if o.ExchangeErr != nil {
		return esiclient.OAuthIdentity{}, o.ExchangeErr
	}
	if state != expectedState {
		return esiclient.OAuthIdentity{}, errors.New("invalid state")
	}
	return o.Identity, nil
}

// CharacterLookup is a test double for esiclient.CharacterLookup.
type CharacterLookup struct {
	Profile    esiclient.CharacterProfile
	Err        error
	CalledWith int64
}

func (c *CharacterLookup) GetCharacterProfile(_ context.Context, characterID int64) (esiclient.CharacterProfile, error) {
	c.CalledWith = characterID
	if c.Err != nil {
		return esiclient.CharacterProfile{}, c.Err
	}
	return c.Profile, nil
}
