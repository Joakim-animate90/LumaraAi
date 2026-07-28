// Package auth holds API-side authentication state that outlives a single
// request — currently the access-token revocation list.
package auth

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

// Revocations invalidates access tokens before they expire on their own.
//
// Access tokens are stateless: once signed, nothing can withdraw them. That is
// what makes them cheap to verify, and it is also why deleting an account is
// not immediately effective — the old token keeps working until it expires.
// This store closes that window.
//
// The design is a per-user "not valid before" timestamp rather than a list of
// individual token ids. It costs one small key per affected user instead of one
// per token, and it revokes every device at once, which is the behaviour both
// account deletion and a "sign out everywhere" control want.
type Revocations struct {
	rdb *redis.Client
	// ttl is how long an entry is kept. It only needs to outlive the longest
	// access token: once every token issued before the cutoff has expired, the
	// entry cannot affect anything.
	ttl time.Duration
}

func NewRevocations(rdb *redis.Client, accessTTL time.Duration) *Revocations {
	// A generous margin over the access TTL absorbs clock skew between the
	// signer and this process.
	ttl := accessTTL + 5*time.Minute
	if ttl < time.Minute {
		ttl = time.Minute
	}
	return &Revocations{rdb: rdb, ttl: ttl}
}

func key(userID uuid.UUID) string { return "revoked:user:" + userID.String() }

// RevokeAllBefore invalidates every access token issued to this user before
// now. Call it on account deletion or a global sign-out.
func (r *Revocations) RevokeAllBefore(ctx context.Context, userID uuid.UUID) error {
	if r == nil || r.rdb == nil {
		return nil
	}
	// Store the cutoff as Unix nanoseconds so comparison needs no parsing.
	return r.rdb.Set(ctx, key(userID), time.Now().UnixNano(), r.ttl).Err()
}

// IsRevoked reports whether a token issued at issuedAt is still valid for this
// user.
//
// It fails open. If Redis is unreachable we allow the request: the alternative
// is locking every authenticated user out of the product during a cache
// outage, which is a far worse failure than briefly honouring a token that
// should have died. The blast radius is bounded by the access-token TTL.
func (r *Revocations) IsRevoked(ctx context.Context, userID uuid.UUID, issuedAt time.Time) bool {
	if r == nil || r.rdb == nil {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, 100*time.Millisecond)
	defer cancel()

	cutoff, err := r.rdb.Get(ctx, key(userID)).Int64()
	if err != nil {
		if !errors.Is(err, redis.Nil) {
			// Redis down or slow — fail open, as documented above.
			return false
		}
		return false // no revocation recorded for this user
	}
	if issuedAt.IsZero() {
		// A token with no issued-at cannot be proven to post-date the
		// revocation, so treat it as revoked. Our signer always sets iat.
		return true
	}
	return issuedAt.UnixNano() <= cutoff
}
