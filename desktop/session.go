package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"log"

	"github.com/divyam234/aether/gen/oas"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"os"
)

func (a *app) sessionKey() string {
	return fmt.Sprintf("refresh-%x", sha256.Sum256([]byte(a.base.String())))
}

func (a *app) persistSession() {
	if a.preferencePath == "" {
		return
	}
	go func() {
		a.api.persist.Lock()
		defer a.api.persist.Unlock()
		current, _ := a.credentials()
		var err error
		if current.RefreshToken == "" {
			err = mygo.Secrets.Delete(a.sessionKey())
		} else {
			err = mygo.Secrets.Set(a.sessionKey(), []byte(current.RefreshToken))
		}
		if err != nil && !errors.Is(err, mygo.ErrSecretNotFound) {
			// The app remains usable for this process when there is no system keyring.
			log.Print("Desktop session could not be saved to the system credential store")
		}
	}()
}

func (a *app) restoreSession() *ui.Signal[bool] {
	envToken := os.Getenv("AETHER_DESKTOP_REFRESH_TOKEN")
	loading := ui.NewSignal(a.preferencePath != "" || envToken != "")
	if !loading.Peek() {
		return loading
	}
	c := ui.Current()
	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)
	go func() {
		var token []byte
		var err error
		if envToken != "" {
			token = []byte(envToken)
		} else {
			token, err = mygo.Secrets.Get(a.sessionKey())
		}
		var saved *oas.AuthResponse
		var expired bool
		if err == nil && len(token) > 0 {
			result, reqErr := a.client.RefreshToken(ctx, &oas.RefreshTokenRequest{RefreshToken: string(token)})
			saved, err = expect[*oas.AuthResponse](result, reqErr)
			_, expired = result.(*oas.RefreshTokenUnauthorized)
		}
		c.Post(func() {
			if ctx.Err() != nil {
				return
			}
			if err == nil && saved != nil && saved.AccessToken != "" {
				a.setSession(saved)
			}
			if expired {
				a.persistSession()
			}
			loading.Set(false)
		})
	}()
	return loading
}
