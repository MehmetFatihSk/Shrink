package core

import "testing"

func TestParseTrim(t *testing.T) {
	cases := []struct {
		in         string
		start, dur float64
	}{
		{"30", 0, 30},
		{"0:30", 0, 30},
		{"1:20", 0, 80},
		{"1:02:03", 0, 3723},
		{"0:10-1:20", 10, 70},
	}
	for _, tc := range cases {
		got, err := ParseTrim(tc.in)
		if err != nil {
			t.Errorf("ParseTrim(%q): %v", tc.in, err)
			continue
		}
		if got.Start != tc.start || got.Duration != tc.dur {
			t.Errorf("ParseTrim(%q) = %.0f+%.0f; beklenen %.0f+%.0f",
				tc.in, got.Start, got.Duration, tc.start, tc.dur)
		}
	}

	for _, bad := range []string{"", "abc", "1:20-0:10", "0:0", "-5"} {
		if _, err := ParseTrim(bad); err == nil {
			t.Errorf("ParseTrim(%q) hata dönmeliydi", bad)
		}
	}
}

// Kaynağın dışına taşan istek kırpılmalı, hata vermemeli.
func TestTrimClampsToSource(t *testing.T) {
	tr, _ := ParseTrim("5:00")
	start, dur := tr.Apply(60)
	if start != 0 || dur != 60 {
		t.Errorf("60sn kaynakta 5dk istendi, %.0f+%.0f alındı", start, dur)
	}

	tr, _ = ParseTrim("0:50-9:00")
	start, dur = tr.Apply(60)
	if start != 50 || dur != 10 {
		t.Errorf("beklenen 50+10, alınan %.0f+%.0f", start, dur)
	}
}

func TestNilTrimIsWholeSource(t *testing.T) {
	var tr *Trim
	start, dur := tr.Apply(120)
	if start != 0 || dur != 120 {
		t.Errorf("trim yokken tüm kaynak beklenir: %.0f+%.0f", start, dur)
	}
}

// Trim, planlamayı gerçekten etkilemeli: aynı hedef boyut daha kısa
// süreye yayılınca daha yüksek kalite çıkmalı.
func TestTrimImprovesQuality(t *testing.T) {
	info := src(1920, 1080, 60, 600) // 10 dakika
	target, _ := ParseSize("25mb")

	full, err := BuildPlan(info, target, PlanOptions{})
	if err != nil {
		t.Fatal(err)
	}
	tr, _ := ParseTrim("0:30")
	short, err := BuildPlan(info, target, PlanOptions{Trim: tr})
	if err != nil {
		t.Fatal(err)
	}

	if short.BPP <= full.BPP {
		t.Errorf("kısaltılmış plan daha kaliteli olmalıydı: %.3f vs %.3f", short.BPP, full.BPP)
	}
	if short.Duration != 30 {
		t.Errorf("kodlanacak süre 30 olmalıydı: %.0f", short.Duration)
	}
}
