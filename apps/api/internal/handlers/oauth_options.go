package handlers

import "golang.org/x/oauth2"

// oauthAccessType is a helper to force consent + offline access where supported,
// so we receive refresh tokens consistently across providers.
func oauthAccessType() oauth2.AuthCodeOption {
	return oauth2.SetAuthURLParam("access_type", "offline")
}
