package core

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// Presets, yaygın paylaşım hedeflerinin boyut limitleri.
//
// Değerler Aralık 2026'da gözden geçirildi. Platformlar limitlerini değiştirir;
// kullanıcı her zaman --to ile ezebilir.
//
// E-posta hedefleri neden limitin altında: ekler MIME içinde base64
// kodlanır ve bu dosyayı ~%33 şişirir. 25 MB'lik bir dosya postada
// ~33 MB'a çıkar ve Gmail'in 25 MB sınırını aşar. Bu yüzden ham dosya
// hedefi limit/1.33 olarak alınıyor.
var Presets = map[string]string{
	"whatsapp": "64mb", // satır içi video sınırı (yavaş bağlantıda düşebilir)
	"email":    "18mb", // Gmail 25 MB gönderim sınırı / 1.33 base64 payı
	"outlook":  "14mb", // Outlook.com 20 MB sınırı / 1.33
	"discord":  "20mb", // ücretsiz katman; Nitro ve sunucu boost'u yükseltir
	"telegram": "2gb",  // ücretsiz katman; Premium 4 GB
	"slack":    "1gb",
}

func PresetNames() string {
	names := make([]string, 0, len(Presets))
	for k := range Presets {
		names = append(names, k)
	}
	sort.Strings(names)
	return strings.Join(names, ", ")
}

// ParseSize, "25mb" / "1.5gb" / "500kb" gibi girdileri bayta çevirir.
//
// Ondalık birim (1000 tabanı) kullanılır: bir platform limiti MiB cinsindense
// bile decimal MB hedefi her zaman onun altında kalır. Güvenli taraf.
func ParseSize(s string) (int64, error) {
	s = strings.ToLower(strings.ReplaceAll(strings.TrimSpace(s), " ", ""))
	if s == "" {
		return 0, fmt.Errorf("boş boyut")
	}

	mult := int64(1000 * 1000) // birimsiz sayı = MB
	switch {
	case strings.HasSuffix(s, "gb"), strings.HasSuffix(s, "g"):
		mult = 1000 * 1000 * 1000
	case strings.HasSuffix(s, "mb"), strings.HasSuffix(s, "m"):
		mult = 1000 * 1000
	case strings.HasSuffix(s, "kb"), strings.HasSuffix(s, "k"):
		mult = 1000
	case strings.HasSuffix(s, "b"):
		mult = 1
	}

	f, err := strconv.ParseFloat(strings.TrimRight(s, "gmkb"), 64)
	if err != nil || f <= 0 {
		return 0, fmt.Errorf("geçersiz boyut %q (örnek: 25mb)", s)
	}
	return int64(f * float64(mult)), nil
}

func HumanSize(b int64) string {
	switch {
	case b >= 1000*1000*1000:
		return fmt.Sprintf("%.1f GB", float64(b)/1e9)
	case b >= 1000*1000:
		return fmt.Sprintf("%.1f MB", float64(b)/1e6)
	case b >= 1000:
		return fmt.Sprintf("%.0f KB", float64(b)/1e3)
	default:
		return fmt.Sprintf("%d B", b)
	}
}

func HumanDuration(sec float64) string {
	m := int(sec) / 60
	s := int(sec) % 60
	if m >= 60 {
		return fmt.Sprintf("%d:%02d:%02d", m/60, m%60, s)
	}
	return fmt.Sprintf("%d:%02d", m, s)
}
