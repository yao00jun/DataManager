package service

import (
	"sync"
	"sync/atomic"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// AppController manages internal Wails runtime window, tray lifecycle, and shutdown hooks.
type AppController struct {
	mu           sync.RWMutex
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
	c.mu.Lock()
	defer c.mu.Unlock()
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
	c.mu.RLock()
	win := c.mainWindow
	c.mu.RUnlock()
	if win == nil {
		return
	}
	win.Show()
	win.Restore()
	win.Focus()
}

// HideToTray hides the primary window so the app stays resident in the tray.
func (c *AppController) HideToTray() {
	c.mu.RLock()
	win := c.mainWindow
	c.mu.RUnlock()
	if win == nil {
		return
	}
	win.Hide()
}

// Quit stops managed services cleanly and shuts down the Wails runtime.
func (c *AppController) Quit() {
	if !c.quitting.CompareAndSwap(false, true) {
		return
	}
	c.mu.RLock()
	beforeQuit := c.beforeQuitFn
	app := c.app
	c.mu.RUnlock()
	go func() {
		if beforeQuit != nil {
			beforeQuit()
		}
		if app != nil {
			app.Quit()
		}
	}()
}
