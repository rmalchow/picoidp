package oidc

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/db"
	"gitlab.rand0m.me/share/idp/backend/internal/kek"
)

// The key schedule (design.md Decision 12): windows of 30 days on a grid fixed to the Unix
// epoch; a key is published from 7 days before its window until 1 day after it.
const (
	keyWindow    = 30 * 24 * time.Hour
	publishEarly = 7 * 24 * time.Hour
	publishLate  = 24 * time.Hour
	cacheTTL     = time.Minute
)

type signingKey struct {
	ID          uuid.UUID `gorm:"column:id;primaryKey"`
	WindowStart time.Time `gorm:"column:window_start"`
	PrivateKey  string    `gorm:"column:private_key"`
	PublicJWK   string    `gorm:"column:public_jwk"`
	CreatedAt   time.Time `gorm:"column:created_at"`
}

func (signingKey) TableName() string { return "signing_keys" }

// windowStart is the start of the window containing t.
func windowStart(t time.Time) time.Time {
	w := int64(keyWindow / time.Second)
	u := t.Unix()
	k := u / w
	if u < 0 && u%w != 0 {
		k--
	}
	return time.Unix(k*w, 0).UTC()
}

type keyCache struct {
	loaded    time.Time
	window    time.Time       // the current window when loaded
	kid       string          // the current key
	signer    *rsa.PrivateKey // the current key's private part
	published map[string]*rsa.PublicKey
	jwks      []byte
}

type jwk struct {
	Kty string `json:"kty"`
	Kid string `json:"kid"`
	Use string `json:"use"`
	Alg string `json:"alg"`
	N   string `json:"n"`
	E   string `json:"e"`
}

func publicJWK(kid string, pub *rsa.PublicKey) jwk {
	return jwk{Kty: "RSA", Kid: kid, Use: "sig", Alg: "RS256",
		N: b64.EncodeToString(pub.N.Bytes()), E: b64.EncodeToString(big.NewInt(int64(pub.E)).Bytes())}
}

func (k jwk) public() (*rsa.PublicKey, error) {
	n, err := b64.DecodeString(k.N)
	if err != nil {
		return nil, err
	}
	e, err := b64.DecodeString(k.E)
	if err != nil {
		return nil, err
	}
	return &rsa.PublicKey{N: new(big.Int).SetBytes(n), E: int(new(big.Int).SetBytes(e).Int64())}, nil
}

// ensureKey creates the key of the window starting at ws unless one exists. Two replicas
// creating it at once collide on UNIQUE (window_start); the loser keeps the winner's key.
func (s *Service) ensureKey(ctx context.Context, ws time.Time) error {
	gdb := s.db.WithContext(ctx)
	var n int64
	if err := gdb.Model(&signingKey{}).Where("window_start = ?", ws).Count(&n).Error; err != nil || n > 0 {
		return err
	}
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return err
	}
	der, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		return err
	}
	id := uuid.Must(uuid.NewV7())
	pub, err := json.Marshal(publicJWK(id.String(), &priv.PublicKey))
	if err != nil {
		return err
	}
	k := signingKey{
		ID: id, WindowStart: ws, PrivateKey: s.keys.Encrypt(kek.SigningKey, der, []byte(id.String())),
		PublicJWK: string(pub), CreatedAt: s.ts(),
	}
	if err := gdb.Create(&k).Error; err != nil && !errors.Is(err, gorm.ErrDuplicatedKey) {
		return err
	}
	return nil
}

// Maintain ensures the current window's key and, within 7 days of the next window, its key;
// deletes keys past their publication; and purges ended grants.
func (s *Service) Maintain(ctx context.Context) error {
	now := s.now()
	cur := windowStart(now)
	if err := s.ensureKey(ctx, cur); err != nil {
		return err
	}
	if next := cur.Add(keyWindow); next.Sub(now) <= publishEarly {
		if err := s.ensureKey(ctx, next); err != nil {
			return err
		}
	}
	gdb := s.db.WithContext(ctx)
	if err := gdb.Where("window_start < ?", db.UTC(now.Add(-keyWindow-publishLate))).Delete(&signingKey{}).Error; err != nil {
		return err
	}
	if err := gdb.Where("expires_at <= ?", db.UTC(now)).Delete(&grant{}).Error; err != nil {
		return err
	}
	if err := s.purgeDevices(gdb, now); err != nil {
		return err
	}
	// Load at once, so that a current key that does not decrypt refuses the start.
	_, err := s.keyset(ctx, true)
	return err
}

// RunMaintain runs Maintain every interval until ctx is done. A failed run is logged.
func (s *Service) RunMaintain(ctx context.Context, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		if err := s.Maintain(ctx); err != nil && ctx.Err() == nil {
			s.log.Error("signing key maintenance failed", "error", err)
		}
	}
}

// keyset returns the cached keys, reloading them when older than a minute, when the window
// changed, or when force is set. With no key for the current window it creates one inline.
func (s *Service) keyset(ctx context.Context, force bool) (*keyCache, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	cur := windowStart(now)
	if c := s.cache; !force && c != nil && now.Sub(c.loaded) < cacheTTL && c.window.Equal(cur) {
		return c, nil
	}
	c, err := s.loadKeys(ctx, now)
	if err == nil && c.signer == nil {
		if err = s.ensureKey(ctx, cur); err == nil {
			c, err = s.loadKeys(ctx, now)
		}
	}
	if err != nil {
		return nil, err
	}
	if c.signer == nil {
		return nil, errors.New("no signing key for the current window")
	}
	s.cache = c
	return c, nil
}

func (s *Service) loadKeys(ctx context.Context, now time.Time) (*keyCache, error) {
	var rows []signingKey
	err := s.db.WithContext(ctx).
		Where("window_start <= ? AND window_start >= ?", db.UTC(now.Add(publishEarly)), db.UTC(now.Add(-keyWindow-publishLate))).
		Order("window_start").Find(&rows).Error
	if err != nil {
		return nil, err
	}
	cur := windowStart(now)
	c := &keyCache{loaded: now, window: cur, published: map[string]*rsa.PublicKey{}}
	set := struct {
		Keys []json.RawMessage `json:"keys"`
	}{Keys: []json.RawMessage{}}
	for _, r := range rows {
		var j jwk
		if err := json.Unmarshal([]byte(r.PublicJWK), &j); err != nil {
			return nil, fmt.Errorf("signing key %s: %w", r.ID, err)
		}
		pub, err := j.public()
		if err != nil {
			return nil, fmt.Errorf("signing key %s: %w", r.ID, err)
		}
		kid := r.ID.String()
		c.published[kid] = pub
		set.Keys = append(set.Keys, json.RawMessage(r.PublicJWK))
		if r.WindowStart.Equal(cur) {
			der, err := s.keys.Decrypt(kek.SigningKey, r.PrivateKey, []byte(kid))
			if err != nil {
				return nil, fmt.Errorf("signing key %s does not decrypt: %w", kid, err)
			}
			k, err := x509.ParsePKCS8PrivateKey(der)
			if err != nil {
				return nil, fmt.Errorf("signing key %s: %w", kid, err)
			}
			priv, ok := k.(*rsa.PrivateKey)
			if !ok {
				return nil, fmt.Errorf("signing key %s: not RSA", kid)
			}
			c.kid, c.signer = kid, priv
		}
	}
	if c.jwks, err = json.Marshal(set); err != nil {
		return nil, err
	}
	return c, nil
}

// signToken signs with the current key.
func (s *Service) signToken(ctx context.Context, typ string, c claims, extra map[string]any) (string, error) {
	ks, err := s.keyset(ctx, false)
	if err != nil {
		return "", err
	}
	return sign(ks.signer, ks.kid, typ, c, extra)
}

// verifyToken verifies a token of the idp against the published keys.
func (s *Service) verifyToken(ctx context.Context, token, typ string, acceptExpired bool) (claims, error) {
	ks, err := s.keyset(ctx, false)
	if err != nil {
		return claims{}, err
	}
	return verify(token, typ, ks.published, s.issuer, s.now(), acceptExpired)
}
