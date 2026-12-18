// Package state reads unauthenticated PIV card state (CHUID, PIN retries,
// populated certificates, SSH public keys, and expiry warnings) for piv-tray.
package state

import (
	"context"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"strings"
	"time"
	"uuid"

	"github.com/smartcard-go/piv"
	"golang.org/x/crypto/ssh"
)

// Health classifies the severity of a card or certificate state.
type Health uint8

const (
	HealthOK Health = iota
	HealthWarn
	HealthAlert
)

// Slot holds public certificate info for one PIV slot.
type Slot struct {
	Slot         piv.Slot
	Name         string
	Algorithm    string
	Subject      string
	Issuer       string
	Serial       string
	NotAfter     time.Time
	DaysLeft     int
	Health       Health
	SSHPublicKey string // authorized_keys line if convertible
	CertPEM      string
}

// Card holds the unauthenticated summary of a PIV card in one reader.
type Card struct {
	Reader    string
	Version   string
	CardUUID  string
	PINStatus piv.VerificationStatus
	PINName   string
	Slots     []Slot
	Health    Health
}

// Inspect reads public PIV metadata from tr without prompting for a PIN.
func Inspect[T piv.Transmitter](ctx context.Context, reader string, tr piv.Transport[T], warnDays int, now time.Time) (*Card, error) {
	return piv.Do(ctx, tr, func(c *piv.Card) (*Card, error) {
		out := &Card{
			Reader:  reader,
			Version: c.Application().Version.String(),
			PINName: piv.ApplicationPIN.Name(),
		}
		ref := piv.ApplicationPIN
		if r, err := c.PrimaryPIN(ctx); err == nil {
			ref = r
			out.PINName = r.Name()
		}
		if st, err := c.VerificationStatus(ctx, ref); err == nil {
			out.PINStatus = st
			if st.Blocked {
				out.Health = HealthAlert
			} else if st.Retries >= 0 && st.Retries <= 1 && out.Health < HealthWarn {
				out.Health = HealthWarn
			}
		}
		if ch, err := c.CHUID(ctx); err == nil && ch.CardUUID != (uuid.UUID{}) {
			out.CardUUID = ch.CardUUID.String()
		}
		for s := range piv.Slots() {
			cert, err := c.Certificate(ctx, s)
			if err != nil {
				continue
			}
			days := int(cert.NotAfter.Sub(now).Hours() / 24)
			h := HealthOK
			if now.After(cert.NotAfter) {
				h = HealthAlert
			} else if warnDays > 0 && days <= warnDays {
				h = HealthWarn
			}
			if h > out.Health {
				out.Health = h
			}
			var sshPub string
			if pk, err := ssh.NewPublicKey(cert.PublicKey); err == nil {
				comment := fmt.Sprintf("%s, %s (%s), in %s", cert.Subject.CommonName, s, s.Name(), reader)
				sshPub = strings.TrimSpace(string(ssh.MarshalAuthorizedKey(pk))) + " " + comment
			}
			certPEM := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert.Raw}))
			out.Slots = append(out.Slots, Slot{
				Slot:         s,
				Name:         s.Name(),
				Algorithm:    keyName(cert),
				Subject:      cert.Subject.String(),
				Issuer:       cert.Issuer.String(),
				Serial:       fmt.Sprintf("%X", cert.SerialNumber),
				NotAfter:     cert.NotAfter,
				DaysLeft:     days,
				Health:       h,
				SSHPublicKey: sshPub,
				CertPEM:      certPEM,
			})
		}
		return out, nil
	})
}

func keyName(c *x509.Certificate) string {
	switch k := c.PublicKey.(type) {
	case *ecdsa.PublicKey:
		return "ECC " + k.Curve.Params().Name
	case *rsa.PublicKey:
		return fmt.Sprintf("RSA-%d", k.N.BitLen())
	case ed25519.PublicKey:
		return "Ed25519"
	default:
		return c.PublicKeyAlgorithm.String()
	}
}
