//go:build windows || darwin

package main

import "github.com/wailsapp/wails/v3/pkg/application"

// The smallest window: small enough to be a window on a 640x480 screen,
// whose work area (the screen without the taskbar or menu bar) is about
// 640x440.
const (
	minLauncherWindowWidth  = 600
	minLauncherWindowHeight = 400
)

// fitSize is width x height made to fit an area of areaW x areaH (when it
// is known, not 0), but not under the minimum window size.
func fitSize(width, height, areaW, areaH int) (int, int) {
	if areaW > 0 && width > areaW {
		width = areaW
	}
	if areaH > 0 && height > areaH {
		height = areaH
	}
	return max(width, minLauncherWindowWidth), max(height, minLauncherWindowHeight)
}

// primaryWorkArea is the size of the primary screen's work area; 0, 0 when
// it is not known yet.
func primaryWorkArea(app *application.App) (int, int) {
	if app == nil || app.Screen == nil {
		return 0, 0
	}
	if screen := app.Screen.GetPrimary(); screen != nil {
		return screen.WorkArea.Width, screen.WorkArea.Height
	}
	return 0, 0
}

// fitWindowToScreen shrinks w to the work area of the screen it is on when
// it is larger (a size saved on a bigger screen, or the default size on a
// small one) and centers it there.
func fitWindowToScreen(w *application.WebviewWindow) {
	if w == nil || w.IsMaximised() || w.IsFullscreen() {
		return
	}
	screen, err := w.GetScreen()
	if err != nil || screen == nil {
		return
	}
	curW, curH := w.Width(), w.Height()
	fitW, fitH := fitSize(curW, curH, screen.WorkArea.Width, screen.WorkArea.Height)
	if fitW != curW || fitH != curH {
		w.SetSize(fitW, fitH)
		w.Center()
	}
}
