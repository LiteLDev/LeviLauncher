//go:build windows || darwin

package main

import "testing"

func TestFitSize(t *testing.T) {
	for _, tc := range []struct{ w, h, areaW, areaH, wantW, wantH int }{
		{1024, 640, 640, 440, 640, 440},    // the default on a 640x480 screen
		{1024, 640, 1920, 1040, 1024, 640}, // fits
		{1024, 640, 0, 0, 1024, 640},       // unknown screen
		{1024, 640, 500, 300, 600, 400},    // never under the minimum
		{300, 200, 1920, 1040, 600, 400},   // a too small saved size
	} {
		if w, h := fitSize(tc.w, tc.h, tc.areaW, tc.areaH); w != tc.wantW || h != tc.wantH {
			t.Errorf("fitSize(%d, %d, %d, %d) = %d, %d; want %d, %d", tc.w, tc.h, tc.areaW, tc.areaH, w, h, tc.wantW, tc.wantH)
		}
	}
}
