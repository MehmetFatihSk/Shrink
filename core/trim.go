package core

import (
	"fmt"
	"strconv"
	"strings"
)

// Trim, kaynağın hangi bölümünün kodlanacağını belirler.
type Trim struct {
	Start    float64 // saniye
	Duration float64 // saniye; 0 ise sona kadar
}

// ParseTrim, "30", "0:30", "1:20", "0:10-1:20" biçimlerini kabul eder.
// Tek değer baştan itibaren süre, aralık ise başlangıç-bitiş anlamına gelir.
func ParseTrim(s string) (*Trim, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, fmt.Errorf("boş aralık")
	}

	from, to, isRange := strings.Cut(s, "-")
	start, err := parseClock(from)
	if err != nil {
		return nil, err
	}
	if !isRange {
		// Tek değer: baştan itibaren bu kadar süre.
		return &Trim{Start: 0, Duration: start}, nil
	}

	end, err := parseClock(to)
	if err != nil {
		return nil, err
	}
	if end <= start {
		return nil, fmt.Errorf("bitiş başlangıçtan sonra olmalı: %s", s)
	}
	return &Trim{Start: start, Duration: end - start}, nil
}

// parseClock, "90" veya "1:30" veya "1:02:03" biçimini saniyeye çevirir.
func parseClock(s string) (float64, error) {
	parts := strings.Split(strings.TrimSpace(s), ":")
	if len(parts) > 3 {
		return 0, fmt.Errorf("geçersiz zaman %q", s)
	}

	var total float64
	for _, p := range parts {
		v, err := strconv.ParseFloat(p, 64)
		if err != nil || v < 0 {
			return 0, fmt.Errorf("geçersiz zaman %q (örnek: 0:30)", s)
		}
		total = total*60 + v
	}
	if total <= 0 {
		return 0, fmt.Errorf("zaman sıfırdan büyük olmalı: %q", s)
	}
	return total, nil
}

// Apply, kaynak süresine göre gerçek başlangıç ve süreyi verir.
// Kaynağın dışına taşan istekler kırpılır.
func (t *Trim) Apply(sourceDuration float64) (start, duration float64) {
	if t == nil {
		return 0, sourceDuration
	}
	start = t.Start
	if start >= sourceDuration {
		return 0, sourceDuration
	}
	duration = sourceDuration - start
	if t.Duration > 0 && t.Duration < duration {
		duration = t.Duration
	}
	return start, duration
}

func (t *Trim) String() string {
	if t == nil {
		return ""
	}
	if t.Start == 0 {
		return fmt.Sprintf("ilk %s", HumanDuration(t.Duration))
	}
	return fmt.Sprintf("%s - %s", HumanDuration(t.Start), HumanDuration(t.Start+t.Duration))
}
