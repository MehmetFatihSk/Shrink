package core

import (
	"errors"
	"fmt"
	"math"
)

// Kalite eşikleri: piksel başına bit (bpp) = bitrate / (genişlik x yükseklik x fps).
// h264 için ~0.08 bpp pratikte "temiz" görüntünün alt sınırı; aşağısında blok
// artefaktları görünür hale gelir. Değerler yaygın kodlama pratiğinden alındı.
const (
	bppGood = 0.100
	bppOK   = 0.065
	bppPoor = 0.040

	// Çözünürlük düşürme eşiği. Kasıtlı olarak bppGood değil bppOK:
	// kullanıcı 1080p verdiyse 1080p almayı bekler. Sırf "iyi" bandına
	// çıkmak için çözünürlük feda etmek çoğu durumda yanlış takas --
	// sadece sonuç gerçekten bozulacaksa aşağı iniyoruz.
	bppSelect = bppOK

	containerOverhead = 0.02 // mp4 konteyner + moov atom payı
	minVideoKbps      = 40   // altında kodlamanın anlamı kalmıyor
	maxAudioShare     = 0.25 // ses toplam bütçenin en fazla dörtte biri
)

type Quality int

const (
	QualityGood Quality = iota
	QualityOK
	QualityPoor
	QualityUnusable
)

func (q Quality) String() string {
	switch q {
	case QualityGood:
		return "iyi"
	case QualityOK:
		return "kabul edilebilir"
	case QualityPoor:
		return "zayıf"
	default:
		return "izlenemez"
	}
}

// Bars, kalitenin metin göstergesi.
func (q Quality) Bars() string {
	switch q {
	case QualityGood:
		return "[####]"
	case QualityOK:
		return "[###-]"
	case QualityPoor:
		return "[##--]"
	default:
		return "[#---]"
	}
}

// Plan, kodlamadan önce belirlenen tüm parametreler.
type Plan struct {
	Source        *MediaInfo
	TargetBytes   int64
	Start         float64 // kaynakta başlangıç saniyesi
	Duration      float64 // kodlanacak süre
	Width, Height int
	FPS           float64
	VideoKbps     int
	AudioKbps     int
	AudioChannels int
	BPP           float64
	Quality       Quality
	Trim          *Trim
	Notes         []string // kaynaktan verilen ödünler
	Suggestions   []string
}

type PlanOptions struct {
	KeepResolution bool  // çözünürlüğe dokunma, sadece bitrate'ten ver
	Trim           *Trim // kaynağın yalnızca bir bölümünü kodla
}

// Çözünürlük merdiveni. Değerler KISA kenara uygulanır: "1080p" yatayda
// yüksekliği, dikeyde genişliği ifade eder. Dikey telefon videosunda
// yüksekliğe göre inersek 810x1440 gibi standart dışı boyutlar çıkar.
var minorLadder = []int{2160, 1440, 1080, 900, 720, 576, 480, 360, 240}

// ErrAlreadySmall, kaynak zaten hedefin altındayken döner. Hata değil,
// "yapılacak bir şey yok" durumu -- yeniden kodlamak dosyayı büyütürdü.
var ErrAlreadySmall = errors.New("dosya zaten hedeften küçük")

// BuildPlan, hedef boyutu tutturacak en yüksek kaliteli ayar kombinasyonunu seçer.
//
// Mantık: hedef boyut -> toplam bitrate -> (ses düşüldükten sonra) video bitrate.
// Sonra bu bitrate'in kabul edilebilir göründüğü EN YÜKSEK çözünürlük/fps aranır.
// Aracın tüm ayırt edici davranışı burada.
func BuildPlan(info *MediaInfo, targetBytes int64, opt PlanOptions) (*Plan, error) {
	if info.Duration <= 0 {
		return nil, fmt.Errorf("süre bilinmiyor, plan yapılamaz")
	}
	// Kaynak zaten hedefin altındaysa yeniden kodlamak dosyayı büyütür ve
	// kaliteyi boşuna düşürür. Kırpma istenmişse iş yapmak gerekir.
	if opt.Trim == nil && info.SizeBytes <= targetBytes {
		return nil, ErrAlreadySmall
	}
	start, dur := opt.Trim.Apply(info.Duration)

	totalKbps := float64(targetBytes) * 8 * (1 - containerOverhead) / dur / 1000
	audioKbps, channels := planAudio(info, totalKbps)
	videoKbps := totalKbps - float64(audioKbps)

	if videoKbps < minVideoKbps {
		need := bytesForBitrate(dur, minVideoKbps+float64(audioKbps))
		return nil, fmt.Errorf("hedef boyut bu süre için çok küçük -- %s'lik video en az ~%s ister",
			HumanDuration(dur), HumanSize(need))
	}

	// Adaylar kaliteden ödüne doğru sıralı: ilk sıra kaynak çözünürlük/fps.
	// Liste boyunca bpp monoton artar, dolayısıyla eşiği geçen ilk aday
	// aynı zamanda hedefi tutturan en yüksek kaliteli ayardır.
	var best candidate
	var bestBPP float64
	for _, c := range candidates(info, opt.KeepResolution) {
		bpp := videoKbps * 1000 / (float64(c.w) * float64(c.h) * c.fps)
		if bpp > bestBPP {
			best, bestBPP = c, bpp
		}
		if bpp >= bppSelect {
			break
		}
	}

	p := &Plan{
		Source:        info,
		TargetBytes:   targetBytes,
		Start:         start,
		Duration:      dur,
		Width:         best.w,
		Height:        best.h,
		FPS:           best.fps,
		VideoKbps:     int(videoKbps),
		AudioKbps:     audioKbps,
		AudioChannels: channels,
		BPP:           bestBPP,
		Quality:       rate(bestBPP),
		Trim:          opt.Trim,
	}

	// Verilen ödünleri açıkça yaz. bpp iyi olsa bile kullanıcı 1080p'den
	// 240p'ye indiğini görmeli -- "kabul edilebilir" etiketi bunu gizlememeli.
	srcMinor, outMinor := minorOf(info.Width, info.Height), minorOf(best.w, best.h)
	bigDrop := outMinor*2 <= srcMinor || outMinor < 480
	if outMinor < srcMinor {
		p.Notes = append(p.Notes, fmt.Sprintf("çözünürlük %dp -> %dp", srcMinor, outMinor))
	}
	if best.fps < info.FPS {
		p.Notes = append(p.Notes, fmt.Sprintf("%gfps -> %gfps", round2(info.FPS), best.fps))
	}
	if p.Quality >= QualityPoor || bigDrop {
		p.Suggestions = suggestions(info, best, dur, audioKbps, p.Quality)
	}
	return p, nil
}

func rate(bpp float64) Quality {
	switch {
	case bpp >= bppGood:
		return QualityGood
	case bpp >= bppOK:
		return QualityOK
	case bpp >= bppPoor:
		return QualityPoor
	default:
		return QualityUnusable
	}
}

type candidate struct {
	w, h int
	fps  float64
}

// candidates, kaliteden ödüne doğru sıralı aday listesi üretir.
// Önce fps düşürülür (60->30 gözle en az fark edilen ödün), sonra çözünürlük.
func candidates(info *MediaInfo, keepRes bool) []candidate {
	fpsList := []float64{info.FPS}
	if info.FPS > 31 {
		fpsList = append(fpsList, 30)
	}

	out := make([]candidate, 0, len(fpsList)+len(minorLadder))
	for _, f := range fpsList {
		out = append(out, candidate{info.Width, info.Height, f})
	}
	if keepRes {
		return out
	}

	lowFPS := fpsList[len(fpsList)-1]
	srcMinor := minorOf(info.Width, info.Height)
	for _, m := range minorLadder {
		if m >= srcMinor {
			continue
		}
		w, h := scaleToMinor(info.Width, info.Height, m)
		out = append(out, candidate{w, h, lowFPS})
	}
	return out
}

func minorOf(w, h int) int {
	if w < h {
		return w
	}
	return h
}

// scaleToMinor, kısa kenarı hedefe indirip en-boy oranını korur.
// h264 her iki boyutun da çift olmasını ister.
func scaleToMinor(sw, sh, targetMinor int) (int, int) {
	if sw < sh { // dikey: kısa kenar genişlik
		return even(targetMinor), even(int(float64(sh) * float64(targetMinor) / float64(sw)))
	}
	return even(int(float64(sw) * float64(targetMinor) / float64(sh))), even(targetMinor)
}

func even(v int) int {
	return v - v%2
}

// planAudio, bütçeye sığan en iyi ses ayarını seçer.
func planAudio(info *MediaInfo, totalKbps float64) (kbps, channels int) {
	if !info.HasAudio {
		return 0, 0
	}
	options := []struct{ kbps, ch int }{{128, 2}, {96, 1}, {64, 1}, {48, 1}}
	for _, o := range options {
		if o.ch == 2 && info.Channels < 2 {
			continue // kaynak zaten mono
		}
		if float64(o.kbps) <= totalKbps*maxAudioShare {
			return o.kbps, o.ch
		}
	}
	return 48, 1
}

// suggestions, ödün verildiğinde kullanıcıya somut alternatif üretir.
// Her öneri doğrudan komut satırına yapıştırılabilir olmalı.
func suggestions(info *MediaInfo, c candidate, dur float64, audioKbps int, q Quality) []string {
	var s []string

	// Kaynak çözünürlüğü korumak için gereken hedef boyut.
	if minorOf(c.w, c.h) < minorOf(info.Width, info.Height) {
		fps := math.Min(c.fps, info.FPS)
		need := bppSelect*float64(info.Width)*float64(info.Height)*fps/1000 + float64(audioKbps)
		s = append(s, fmt.Sprintf("--to %s  -> %dp korunur",
			HumanSize(bytesForBitrate(dur, need)), minorOf(info.Width, info.Height)))
	}

	// Seçilen ayarda kaliteyi kabul edilebilir banda çıkarmak için gereken boyut.
	if q >= QualityPoor {
		need := bppOK*float64(c.w)*float64(c.h)*c.fps/1000 + float64(audioKbps)
		s = append(s, fmt.Sprintf("--to %s  -> kabul edilebilir kalite",
			HumanSize(bytesForBitrate(dur, need))))
	}

	// Kaliteden değil süreden ödün vermenin yolu.
	if dur > 45 {
		s = append(s, "--trim 0:30  -> süreyi kısalt, çözünürlük korunsun")
	}
	return s
}

// bytesForBitrate, verilen toplam bitrate'in bu sürede kaç bayt edeceğini döner.
func bytesForBitrate(dur, totalKbps float64) int64 {
	return int64(totalKbps * 1000 * dur / 8 / (1 - containerOverhead))
}

func round2(f float64) float64 {
	return math.Round(f*100) / 100
}
