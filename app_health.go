package main

import (
	"netpulse/internal/envcheck"
	"netpulse/internal/health"
)

func (a *App) CurrentWiFi() (envcheck.Link, error) { return envcheck.ActiveLink() }
func (a *App) StartQuickHealth() error {
	e := a.health.Start(a.ctx)
	if e == nil {
		a.recipe.Note("health")
	}
	return e
}
func (a *App) QuickHealthProgress() health.HealthProgress { return a.health.View() }
func (a *App) StopQuickHealth()                           { a.health.Stop() }

func (a *App) DefaultNetwork() (envcheck.Link, error) { return envcheck.DefaultLink() }
