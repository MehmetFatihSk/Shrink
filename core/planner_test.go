package core

import (
	"errors"
	"math"
	"testing"
)

func src(w, h int, fps, dur float64) *MediaInfo {
	return &MediaInfo{
		Path: "test.mp4", Width: w, Height: h, FPS: fps,
		Duration: dur, HasAudio: true, Channels: 2, SizeBytes: 1 << 30,
	}
}

// Aracın temel vaadi: planlanan bitrate hedef boyuta oturmalı.
func TestBitrateMathHitsTarget(t *testing.T) {
	info := src(1920, 1080, 60, 204) // 3:24
	target, _ := ParseSize("25mb")

	p, err := BuildPlan(info, target, PlanOptions{})
	if err != nil {
		t.Fatal(err)
	}

	totalKbps := float64(p.VideoKbps + p.AudioKbps)
	predicted := totalKbps * 1000 * info.Duration / 8 / (1 - containerOverhead)

	// Konteyner payı dahil, hedefin %5'i içinde olmalı.
	if diff := math.Abs(predicted-float64(target)) / float64(target); diff > 0.05 {
		t.Errorf("tahmin %s, hedef %s (sapma %%%.1f)",
			HumanSize(int64(predicted)), HumanSize(target), diff*100)
	}
}

// Ayırt edici davranış: düşük bitrate'te çözünürlük otomatik düşmeli.
func TestLowBudgetDropsResolution(t *testing.T) {
	info := src(1920, 1080, 60, 204)
	target, _ := ParseSize("25mb")

	p, err := BuildPlan(info, target, PlanOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if p.Height >= 1080 {
		t.Errorf("1080p60 için 25MB yetersiz, çözünürlük düşmeliydi (kaldı: %dp)", p.Height)
	}
	if p.BPP < bppPoor {
		t.Errorf("seçilen ayar izlenemez seviyede: bpp %.3f", p.BPP)
	}
}

// Bol bütçede kaynak çözünürlük korunmalı -- gereksiz ödün verilmemeli.
func TestGenerousBudgetKeepsSource(t *testing.T) {
	info := src(1280, 720, 30, 60)
	target, _ := ParseSize("200mb")

	p, err := BuildPlan(info, target, PlanOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if p.Width != 1280 || p.Height != 720 {
		t.Errorf("bütçe bol, kaynak korunmalıydı: %dx%d", p.Width, p.Height)
	}
	if p.Quality != QualityGood {
		t.Errorf("kalite iyi olmalıydı: %v", p.Quality)
	}
}

// --keep-res verildiğinde çözünürlüğe dokunulmamalı.
func TestKeepResolution(t *testing.T) {
	info := src(1920, 1080, 60, 204)
	target, _ := ParseSize("25mb")

	p, err := BuildPlan(info, target, PlanOptions{KeepResolution: true})
	if err != nil {
		t.Fatal(err)
	}
	if p.Height != 1080 {
		t.Errorf("--keep-res ile 1080 kalmalıydı: %d", p.Height)
	}
}

// İmkânsız hedef sessizce çöp üretmemeli, hata dönmeli.
func TestImpossibleTargetFails(t *testing.T) {
	info := src(1920, 1080, 30, 3600) // 1 saat
	target, _ := ParseSize("1mb")

	if _, err := BuildPlan(info, target, PlanOptions{}); err == nil {
		t.Error("1 saatlik video 1MB'a sığmaz, hata beklenirdi")
	}
}

func TestParseSize(t *testing.T) {
	cases := map[string]int64{
		"25mb": 25_000_000, "25MB": 25_000_000, "1.5gb": 1_500_000_000,
		"500kb": 500_000, "25": 25_000_000,
	}
	for in, want := range cases {
		got, err := ParseSize(in)
		if err != nil || got != want {
			t.Errorf("ParseSize(%q) = %d, %v; beklenen %d", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "abc", "-5mb", "0mb"} {
		if _, err := ParseSize(bad); err == nil {
			t.Errorf("ParseSize(%q) hata dönmeliydi", bad)
		}
	}
}

// Dikey videoda merdiven kısa kenara uygulanmalı: 1080x1920 kaynak
// 810x1440 gibi standart dışı boyuta değil, 720x1280'e inmeli.
func TestPortraitUsesMinorSide(t *testing.T) {
	info := src(1080, 1920, 30, 60)
	target, _ := ParseSize("8mb")

	p, err := BuildPlan(info, target, PlanOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if p.Width >= p.Height {
		t.Errorf("dikey kaynak dikey kalmalı: %dx%d", p.Width, p.Height)
	}
	if p.Width%2 != 0 || p.Height%2 != 0 {
		t.Errorf("h264 çift boyut ister: %dx%d", p.Width, p.Height)
	}
	// Kısa kenar merdivendeki bir değer olmalı.
	valid := false
	for _, m := range minorLadder {
		if p.Width == m {
			valid = true
		}
	}
	if !valid && p.Width != 1080 {
		t.Errorf("kısa kenar merdivende değil: %d", p.Width)
	}
}

// En-boy oranı korunmalı.
func TestAspectRatioPreserved(t *testing.T) {
	for _, dims := range [][2]int{{1920, 1080}, {1080, 1920}, {1440, 1080}} {
		info := src(dims[0], dims[1], 30, 120)
		target, _ := ParseSize("5mb")
		p, err := BuildPlan(info, target, PlanOptions{})
		if err != nil {
			t.Fatal(err)
		}
		srcRatio := float64(dims[0]) / float64(dims[1])
		outRatio := float64(p.Width) / float64(p.Height)
		if diff := (outRatio - srcRatio) / srcRatio; diff > 0.02 || diff < -0.02 {
			t.Errorf("%dx%d -> %dx%d: oran bozuldu (%.3f vs %.3f)",
				dims[0], dims[1], p.Width, p.Height, outRatio, srcRatio)
		}
	}
}

// Kaynak zaten hedeften küçükse yeniden kodlanmamalı -- dosyayı büyütürdü.
func TestAlreadySmallIsSkipped(t *testing.T) {
	info := src(640, 360, 30, 10)
	info.SizeBytes = 600_000 // 600 KB
	target, _ := ParseSize("5mb")

	_, err := BuildPlan(info, target, PlanOptions{})
	if !errors.Is(err, ErrAlreadySmall) {
		t.Errorf("ErrAlreadySmall beklenirdi, alınan: %v", err)
	}

	// Kırpma istenmişse iş yapmak gerekir, atlanmamalı.
	tr, _ := ParseTrim("0:05")
	if _, err := BuildPlan(info, target, PlanOptions{Trim: tr}); err != nil {
		t.Errorf("kırpma varken atlanmamalıydı: %v", err)
	}
}
