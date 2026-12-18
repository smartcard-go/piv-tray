package state_test

import (
	"bytes"
	"context"
	"image/png"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/smartcard-go/piv"
	"github.com/smartcard-go/piv-tray/internal/icon"
	"github.com/smartcard-go/piv-tray/internal/state"
	"github.com/smartcard-go/piv/pivtest"
)

func TestInspect_AndSSHKey(t *testing.T) {
	c := pivtest.NewCard()
	c.SetPIN("123456", 3)
	c.GenerateKey(piv.SlotAuthentication, piv.ECCP256)
	c.SetCHUID(piv.CHUID{CardUUID: uuid.UUID{1, 2, 3, 4}, Expiry: time.Now().AddDate(2, 0, 0)})

	card, err := state.Inspect(context.Background(), "Test Reader 00", c, 0, time.Now())
	if err != nil {
		t.Fatalf("Inspect: %v", err)
	}
	if card.CardUUID == "" || len(card.Slots) != 1 {
		t.Fatalf("unexpected card: %+v", card)
	}
	sl := card.Slots[0]
	if !strings.HasPrefix(sl.SSHPublicKey, "ecdsa-sha2-nistp256 ") {
		t.Fatalf("unexpected SSH key: %q", sl.SSHPublicKey)
	}
	if !strings.Contains(sl.CertPEM, "BEGIN CERTIFICATE") {
		t.Fatalf("missing PEM")
	}
	if card.Health != state.HealthOK {
		t.Fatalf("expected HealthOK, got %v", card.Health)
	}

	warnCard, err := state.Inspect(context.Background(), "Test Reader 00", c, 30, sl.NotAfter.Add(-5*24*time.Hour))
	if err != nil || warnCard.Health != state.HealthWarn {
		t.Fatalf("expected HealthWarn, got %+v (%v)", warnCard, err)
	}
}

func TestIconsValidPNG(t *testing.T) {
	for _, k := range []icon.Kind{icon.Idle, icon.Active, icon.Warn, icon.Alert} {
		data := icon.PNG(k)
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil || img.Bounds().Dx() != 32 || img.Bounds().Dy() != 32 {
			t.Fatalf("invalid icon %v: err=%v", k, err)
		}
	}
}
