package main

import (
	"context"
	"fmt"
	"os"
	"runtime"
	"sort"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/smartcard-go/clikit/cobrax"
	clikitcfg "github.com/smartcard-go/clikit/config"
	"github.com/smartcard-go/pcsc"
	"github.com/smartcard-go/piv-tray/internal/actions"
	"github.com/smartcard-go/piv-tray/internal/icon"
	"github.com/smartcard-go/piv-tray/internal/state"
	"github.com/spf13/cobra"
)

var (
	version = "dev"
	commit  = "none"
)

type config struct {
	configFile   string
	reader       string
	warnDays     int
	notifyEvents bool
	notifyExpiry bool
	lockCommand  string
}

type controller struct {
	ctx      context.Context
	cfg      config
	tray     *mygo.Tray
	mu       sync.Mutex
	cards    map[string]*state.Card
	notified map[string]bool
	icons    map[icon.Kind][]byte
}

func newController(ctx context.Context, cfg config) *controller {
	return &controller{
		ctx:      ctx,
		cfg:      cfg,
		cards:    make(map[string]*state.Card),
		notified: make(map[string]bool),
		icons: map[icon.Kind][]byte{
			icon.Idle:   icon.PNG(icon.Idle),
			icon.Active: icon.PNG(icon.Active),
			icon.Warn:   icon.PNG(icon.Warn),
			icon.Alert:  icon.PNG(icon.Alert),
		},
	}
}

func notify(title, body string) {
	n := mygo.NewNotification(mygo.NotificationOptions{
		Title: title,
		Body:  body,
	})
	_ = n.Show()
}

func (c *controller) start() {
	tray, err := mygo.NewTray(mygo.TrayOptions{
		ID:      "piv-tray",
		Icon:    c.icons[icon.Idle],
		ToolTip: "PIV Tray — no card inserted",
		Menu:    c.buildMenu(nil),
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "piv-tray: create tray: %v\n", err)
		mygo.App.Quit()
		return
	}
	c.tray = tray

	go c.watchLoop()
	go c.scanAll()
}

func (c *controller) watchLoop() {
	for ev, err := range pcsc.Watch(c.ctx) {
		if err != nil {
			return
		}
		reader := string(ev.Reader)
		if c.cfg.reader != "" && !cobrax.MatchReader(reader, c.cfg.reader, -1) {
			continue
		}
		if !ev.Present() {
			c.mu.Lock()
			_, existed := c.cards[reader]
			delete(c.cards, reader)
			c.mu.Unlock()
			if existed && c.cfg.notifyEvents {
				notify("PIV card removed", reader)
			}
			c.refreshUI()
			continue
		}
		go c.probeReader(reader)
	}
}

func (c *controller) scanAll() {
	rs, err := pcsc.ReadersContext(c.ctx)
	if err != nil {
		return
	}
	for _, r := range rs {
		reader := string(r)
		if c.cfg.reader != "" && !cobrax.MatchReader(reader, c.cfg.reader, -1) {
			continue
		}
		c.probeReader(reader)
	}
}

func (c *controller) probeReader(reader string) {
	conn, err := pcsc.Reader(reader).Connect(c.ctx)
	if err != nil {
		c.mu.Lock()
		delete(c.cards, reader)
		c.mu.Unlock()
		c.refreshUI()
		return
	}
	defer func() { _ = conn.Close() }()

	card, err := state.Inspect(c.ctx, reader, conn, c.cfg.warnDays, time.Now())
	if err != nil {
		c.mu.Lock()
		delete(c.cards, reader)
		c.mu.Unlock()
		c.refreshUI()
		return
	}

	c.mu.Lock()
	_, existed := c.cards[reader]
	c.cards[reader] = card
	c.mu.Unlock()

	if !existed && c.cfg.notifyEvents {
		notify("PIV card inserted", reader)
	}
	if c.cfg.notifyExpiry {
		c.checkExpiryNotifications(card)
	}
	c.refreshUI()
}

func (c *controller) checkExpiryNotifications(card *state.Card) {
	for _, sl := range card.Slots {
		if sl.Health == state.HealthOK {
			continue
		}
		key := fmt.Sprintf("%s:%s:%s", card.CardUUID, sl.Slot, sl.Serial)
		c.mu.Lock()
		already := c.notified[key]
		c.notified[key] = true
		c.mu.Unlock()
		if already {
			continue
		}
		if sl.Health == state.HealthAlert {
			notify("PIV certificate expired", fmt.Sprintf("Slot %s (%s) expired on %s", sl.Slot, sl.Name, sl.NotAfter.Format("2006-01-02")))
		} else {
			notify("PIV certificate expiring soon", fmt.Sprintf("Slot %s (%s) expires in %d days (%s)", sl.Slot, sl.Name, sl.DaysLeft, sl.NotAfter.Format("2006-01-02")))
		}
	}
}

func (c *controller) refreshUI() {
	c.mu.Lock()
	list := make([]*state.Card, 0, len(c.cards))
	worst := state.HealthOK
	for _, card := range c.cards {
		list = append(list, card)
		if card.Health > worst {
			worst = card.Health
		}
	}
	c.mu.Unlock()

	sort.Slice(list, func(i, j int) bool { return list[i].Reader < list[j].Reader })

	kind := icon.Idle
	tip := "PIV Tray — no card inserted"
	if len(list) > 0 {
		switch worst {
		case state.HealthAlert:
			kind = icon.Alert
		case state.HealthWarn:
			kind = icon.Warn
		default:
			kind = icon.Active
		}
		if len(list) == 1 {
			tip = fmt.Sprintf("PIV Tray — %s (%d certs)", list[0].Reader, len(list[0].Slots))
		} else {
			tip = fmt.Sprintf("PIV Tray — %d PIV cards inserted", len(list))
		}
	}

	if c.tray != nil {
		_ = c.tray.SetIcon(c.icons[kind], false)
		c.tray.SetToolTip(tip)
		c.tray.SetMenu(c.buildMenu(list))
	}
}

func (c *controller) buildMenu(cards []*state.Card) *mygo.Menu {
	var items []*mygo.MenuItem
	if len(cards) == 0 {
		items = append(items, &mygo.MenuItem{Label: "No PIV card inserted", Disabled: true})
	} else {
		for i, card := range cards {
			if i > 0 {
				items = append(items, mygo.Separator())
			}
			cardItems := c.buildCardItems(card)
			if len(cards) == 1 {
				items = append(items, cardItems...)
			} else {
				items = append(items, &mygo.MenuItem{
					Label:   card.Reader,
					Submenu: cardItems,
				})
			}
		}
	}

	items = append(items,
		mygo.Separator(),
		&mygo.MenuItem{
			Label: "Reload piv-ssh-agent",
			Click: func(*mygo.MenuItem, *mygo.Window) {
				go func() {
					if err := actions.ReloadSSHAgent(c.ctx); err != nil {
						notify("piv-ssh-agent reload failed", err.Error())
					} else {
						notify("piv-ssh-agent reloaded", "Certificates refreshed from card.")
					}
				}()
			},
		},
		&mygo.MenuItem{
			Label: "Lock Screen",
			Click: func(*mygo.MenuItem, *mygo.Window) {
				go func() {
					if err := actions.LockScreen(c.ctx, c.cfg.lockCommand); err != nil {
						notify("Lock failed", err.Error())
					}
				}()
			},
		},
		mygo.Separator(),
		&mygo.MenuItem{
			Label: "Refresh",
			Click: func(*mygo.MenuItem, *mygo.Window) {
				go c.scanAll()
			},
		},
		&mygo.MenuItem{
			Label: "Quit",
			Role:  mygo.RoleQuit,
			Click: func(*mygo.MenuItem, *mygo.Window) {
				mygo.App.Quit()
			},
		},
	)
	return mygo.NewMenu(items)
}

func (c *controller) buildCardItems(card *state.Card) []*mygo.MenuItem {
	pinText := "PIN: unknown"
	switch {
	case card.PINStatus.Blocked:
		pinText = "PIN: BLOCKED"
	case card.PINStatus.Retries >= 0:
		pinText = fmt.Sprintf("PIN: %d tries left", card.PINStatus.Retries)
	}
	items := []*mygo.MenuItem{
		{
			Label:    card.Reader,
			Subtitle: pinText,
			Badge:    "PIV " + card.Version,
			Disabled: true,
		},
	}
	if card.CardUUID != "" {
		uuidCopy := card.CardUUID
		items = append(items, &mygo.MenuItem{
			Label:    "Copy Card UUID",
			Subtitle: uuidCopy,
			Click: func(*mygo.MenuItem, *mygo.Window) {
				mygo.Clipboard.WriteText(uuidCopy)
				notify("Copied Card UUID", uuidCopy)
			},
		})
	}
	if len(card.Slots) == 0 {
		items = append(items, &mygo.MenuItem{Label: "No certificates found", Disabled: true})
		return items
	}
	for _, sl := range card.Slots {
		badge := sl.NotAfter.Format("2006-01-02")
		switch sl.Health {
		case state.HealthAlert:
			badge = "EXPIRED"
		case state.HealthWarn:
			badge = fmt.Sprintf("%dd left", sl.DaysLeft)
		}
		sub := []*mygo.MenuItem{
			{Label: "Subject: " + sl.Subject, Disabled: true},
			{Label: "Issuer: " + sl.Issuer, Disabled: true},
			{Label: fmt.Sprintf("Key: %s", sl.Algorithm), Disabled: true},
			{Label: fmt.Sprintf("Expires: %s (%dd)", sl.NotAfter.Format("2006-01-02"), sl.DaysLeft), Disabled: true},
			mygo.Separator(),
		}
		if sl.SSHPublicKey != "" {
			sshKey := sl.SSHPublicKey
			slotLabel := sl.Slot.String()
			sub = append(sub, &mygo.MenuItem{
				Label: "Copy SSH Public Key",
				Click: func(*mygo.MenuItem, *mygo.Window) {
					mygo.Clipboard.WriteText(sshKey)
					notify("Copied SSH public key", "Slot "+slotLabel)
				},
			})
		}
		certPEM := sl.CertPEM
		slotLabel := sl.Slot.String()
		sub = append(sub, &mygo.MenuItem{
			Label: "Copy Certificate PEM",
			Click: func(*mygo.MenuItem, *mygo.Window) {
				mygo.Clipboard.WriteText(certPEM)
				notify("Copied certificate PEM", "Slot "+slotLabel)
			},
		})
		items = append(items, &mygo.MenuItem{
			Label:   fmt.Sprintf("%s · %s", sl.Slot, sl.Name),
			Badge:   badge,
			Submenu: sub,
		})
	}
	return items
}

func main() {
	var cfg config
	root := &cobra.Command{
		Use:   "piv-tray",
		Short: "Native system tray companion for PIV smartcards",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			v, _, err := clikitcfg.Load(cmd, clikitcfg.Options{
				AppName:       "piv-tray",
				EnvPrefix:     "PIV_TRAY",
				ConfigFile:    cfg.configFile,
				ForbiddenKeys: clikitcfg.DefaultForbiddenSecretKeys,
				Defaults: map[string]any{
					"warn-days":     30,
					"notify-expiry": true,
				},
			})
			if err != nil {
				return err
			}
			cfg.reader = v.GetString("reader")
			if !cmd.Flags().Changed("reader") && os.Getenv("PIV_TRAY_READER") == "" {
				if r := os.Getenv("PIV_READER"); r != "" {
					cfg.reader = r
				}
			}
			cfg.warnDays = v.GetInt("warn-days")
			if v.IsSet("warn_days") {
				cfg.warnDays = v.GetInt("warn_days")
			}
			cfg.notifyEvents = v.GetBool("notify-events") || v.GetBool("notify_events")
			cfg.notifyExpiry = v.GetBool("notify-expiry") && (!v.IsSet("notify_expiry") || v.GetBool("notify_expiry"))
			cfg.lockCommand = v.GetString("lock-command")
			if cfg.lockCommand == "" {
				cfg.lockCommand = v.GetString("lock_command")
			}

			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()

			if runtime.GOOS == "darwin" {
				mygo.App.SetActivationPolicy("accessory")
			}
			mygo.App.OnWindowAllClosed(func() {})
			mygo.App.OnQuit(cancel)

			ctrl := newController(ctx, cfg)
			mygo.App.WhenReady(ctrl.start)
			return mygo.App.Run()
		},
	}
	root.Flags().StringVar(&cfg.configFile, "config", "", "path to config file (default: ~/.config/piv-tray/config.*)")
	root.Flags().StringVarP(&cfg.reader, "reader", "r", "", "filter to one PC/SC reader (name or substring; env PIV_TRAY_READER, PIV_READER)")
	root.Flags().IntVar(&cfg.warnDays, "warn-days", 30, "warn when a certificate expires within this many days")
	root.Flags().BoolVar(&cfg.notifyEvents, "notify-events", false, "show a desktop notification when a card is inserted or removed")
	root.Flags().BoolVar(&cfg.notifyExpiry, "notify-expiry", true, "show a desktop notification for expiring or expired certificates")
	root.Flags().StringVar(&cfg.lockCommand, "lock-command", "", "custom screen-lock command (default: auto-detect)")
	root.AddCommand(&cobra.Command{
		Use:   "version",
		Short: "Print version information",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			_, err := fmt.Fprintf(cmd.OutOrStdout(), "piv-tray %s (%s)\n", version, commit)
			return err
		},
	})
	if err := root.Execute(); err != nil {
		os.Exit(1)
	}
}
