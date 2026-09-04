package main

import (
	"os"
	"path/filepath"
	"testing"
)

// Surukle-birak yolu kacis karakterleriyle gelir; temizleyici bunlari
// cozemezse kullanici gecerli dosyayi "bulunamadi" diye gorur.
func TestCleanPath(t *testing.T) {
	home, _ := os.UserHomeDir()

	cases := map[string]string{
		`/Users/fth/Ekran\ Kaydı\ 2026.mov`: "/Users/fth/Ekran Kaydı 2026.mov",
		`"/Users/fth/bir video.mp4"`:        "/Users/fth/bir video.mp4",
		`'/Users/fth/bir video.mp4'`:        "/Users/fth/bir video.mp4",
		`  /Users/fth/video.mp4  `:          "/Users/fth/video.mp4",
		`/Users/fth/klip\ \(1\).mp4`:        "/Users/fth/klip (1).mp4",
		`~/video.mp4`:                       filepath.Join(home, "video.mp4"),
		`/Users/fth/duz.mp4`:                "/Users/fth/duz.mp4",
	}
	for in, want := range cases {
		if got := cleanPath(in); got != want {
			t.Errorf("cleanPath(%q) = %q; beklenen %q", in, got, want)
		}
	}
}
