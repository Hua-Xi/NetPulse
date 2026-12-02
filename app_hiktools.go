package main

import "netpulse/internal/cctvprov"

// OpenHikvisionRecoveryTool opens an installed vendor application. Device selection
// and the XML export remain under the operator's control in that application.
func (a *App) OpenHikvisionRecoveryTool() (string, error) { return cctvprov.OpenRecoveryTool(a.ctx) }
