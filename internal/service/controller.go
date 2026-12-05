package service

import (
	"sync/atomic"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// AppController manages internal Wails runtime window, tray lifecycle, and shutdown hooks.
type AppController struct {
	app          *application.App
	mainWindow   *application.WebviewWindow
	quitting     atomic.Bool
	beforeQuitFn func()
}

// NewAppController creates an empty AppController to be bound after window creation.
func NewAppController() *AppController {
	return &AppController{}
}

// Bind attaches the initialized Wails app, primary window, and pre-quit cleanup hook.
func (c *AppController) Bind(app *application.App, mainWindow *application.WebviewWindow, beforeQuitFn func()) {
	c.app = app
	c.mainWindow = mainWindow
	c.beforeQuitFn = beforeQuitFn
}

// IsQuitting reports whether an explicit exit has been triggered.
func (c *AppController) IsQuitting() bool {
	return c.quitting.Load()
}

// ShowMainWindow restores and focuses the primary window.
func (c *AppController) ShowMainWindow() {
	if c.mainWindow == nil {
		return
	}
	c.mainWindow.Show()
	c.mainWindow.Restore()
	c.mainWindow.Focus()
}

// HideToTray hides the primary window so the app stays resident in the tray.
func (c *AppController) HideToTray() {
	if c.mainWindow == nil {
		return
	}
	c.mainWindow.Hide()
}

// Quit stops managed services cleanly and shuts down the Wails runtime.
func (c *AppController) Quit() {
	if !c.quitting.CompareAndSwap(false, true) {
		return
	}
	go func() {
		if c.beforeQuitFn != nil {
			c.beforeQuitFn()
		}
		if c.app != nil {
			c.app.Quit()
		}
	}()
}
