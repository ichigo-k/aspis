package main

import (
	"context"
	"fmt"
	"time"

	"aspis/internal/model"
	"aspis/internal/secrets"
	"aspis/internal/shield"
	"aspis/internal/store"
	"aspis/internal/svc"
)

// The secret store and the failure counter are set up before every other
// component (Order -10), so sign-in and enrollment find them in Init.
// Alerts already go to the activity log through Deps.Alert; email and
// webhook delivery come with the mailer work (Phase 5).
func init() {
	svc.Register(svc.Component{
		Name:  "core-wiring",
		Order: -10,
		Init: func(d *svc.Deps) error {
			if d.Secrets == nil {
				d.Secrets = &secrets.FileStore{
					Path:    d.Path("secrets", "secrets.json"),
					KeyPath: d.Path("secrets", "secrets.key"),
					Now:     d.Time,
				}
			}
			if d.Shield == nil {
				m := shield.New(d.Time)
				// Limits an admin saved in the dashboard (dash.shield_limits).
				var lim shield.Settings
				if store.Load(d.Path("shield.json"), &lim) == nil && lim.Max > 0 {
					if err := m.Set(lim); err != nil {
						return fmt.Errorf("shield.json: %w", err)
					}
				}
				m.Exempt = func(ip string) bool {
					if d.Directory == nil {
						return false
					}
					for _, a := range d.Directory.AdminIPs() {
						if a == ip {
							return true
						}
					}
					return false
				}
				m.OnBlock = func(ip string, until time.Time) {
					d.Alert(context.Background(), model.Alert{Kind: model.AlertFailedBurst,
						Summary: fmt.Sprintf("%s was blocked at the enrollment endpoint until %s after repeated failures", ip, until.UTC().Format(time.RFC3339))})
				}
				d.Shield = m
			}
			return nil
		},
	})
}
