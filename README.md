# shrink

**Videoyu tam olarak istediğin boyuta indirir.** Kalite ayarı yok — hedef boyutu söyle, çözünürlüğü ve bitrate'i shrink seçsin.

```
$ shrink tatil.mov --for whatsapp

  tatil.mov 1.8 GB | 1920x1080 | 60fps | 0:40
  hedef  16.0 MB (whatsapp)

  plan   1600x900 | 30fps | h264 3008k | aac 128k stereo
  kalite [###-] kabul edilebilir (bpp 0.070)
  ödün   çözünürlük 1080p -> 900p | 60fps -> 30fps

  devam? [E/h] e

  ok /tmp/tatil-shrunk.mp4
    1.8 GB -> 15.5 MB  %99 küçüldü
```

## Neden

Videoyu bir yere göndereceksin ve "dosya çok büyük" diyor. Mevcut seçeneklerin hepsi yanlış soruyu soruyor:

- **Komut satırı kodlayıcıları** kalite parametresi ister, boyut değil. Deneme yanılmayla tutturursun: bir değer denersin 41 MB çıkar, düşürürsün 17 MB olur ve gereksiz kalite kaybedersin, üçüncü denemede yaklaşırsın.
- **Masaüstü kodlayıcılarda** hedef boyut ya hiç yok ya da yıllar önce "güvenilmez" gerekçesiyle kaldırıldı. Kullanıcılar hâlâ istiyor.
- **Web tabanlı sıkıştırıcılar** videonu tanımadığın bir sunucuya yüklemeni ister.

shrink tek soru sorar: kaç MB olsun?

## Kullanım

Argümansız çalıştır, videoyu sürükleyip bırak:

```
$ shrink

  shrink -- videoyu tam olarak istediğin boyuta indirir

  Videoyu buraya sürükleyip bırak, Enter'a bas:
  > ~/tatil.mov

  tatil.mov 121.5 MB | 2804x1210 | 34.5fps | 0:28

  Hedef boyut:
    1) WhatsApp   16.0 MB
    2) E-posta    18.0 MB
    3) Discord    10.0 MB
    4) Telegram   2.0 GB
    5) Kendim yazayım
  Seçim [1-5]: 1
```

Ya da doğrudan komutla:

```bash
shrink video.mp4 --to 25mb            # açık hedef
shrink video.mp4 --for whatsapp       # hazır hedef
shrink video.mp4 --to 10mb --trim 0:30  # sadece ilk 30 saniye
shrink *.mov --to 10mb --out ./out    # toplu
shrink video.mp4 --to 25mb --dry-run  # sadece planı göster
shrink video.mp4                      # bayraksız: 25 MB
```

Hazır hedefler:

| Ad | Hedef | Not |
|---|---|---|
| `whatsapp` | 16 MB | Satır içi video sınırı |
| `email` | 18 MB | Gmail 25 MB sınırı, base64 payı düşülmüş |
| `outlook` | 14 MB | Outlook.com 20 MB sınırı, base64 payı düşülmüş |
| `discord` | 10 MB | Ücretsiz katman; Nitro ve sunucu boost'u yükseltir |
| `telegram` | 2 GB | Ücretsiz katman; Premium 4 GB |
| `slack` | 1 GB | |

**E-posta hedefleri neden limitin altında:** ekler MIME içinde base64 kodlanır, bu da dosyayı yaklaşık %33 şişirir. 25 MB'lik dosya postada ~33 MB olur ve Gmail'in sınırını aşar. Bu yüzden ham dosya hedefi `limit / 1.33`.

Limitler Ağustos 2026'da doğrulandı. Kendi hedefin için `--to` kullan.

| Bayrak | Ne yapar |
|---|---|
| `--to BOYUT` | Hedef boyut: `25mb`, `1.5gb`, `500kb` |
| `--for AD` | Hazır hedef |
| `--trim ARALIK` | Bir bölümü al: `0:30` (ilk 30 sn) veya `0:10-1:20` |
| `--out KLASÖR` | Çıktı klasörü (varsayılan: kaynağın yanı) |
| `--keep-res` | Çözünürlüğe dokunma, sadece bitrate'ten ver |
| `--dry-run` | Kodlama, sadece planı göster |
| `-y` | Onay sorma |
| `--quiet` | Sadece sonucu yaz |

## Nasıl çalışır

**1. Hedef boyut -> bitrate**

```
video_bitrate = (hedef_bayt x 8 x 0.98) / süre - ses_bitrate
```

**2. Bitrate -> çözünürlük.** Asıl iş burada. 900 kbps'yi 1080p60'a uygularsan sonuç bloklu çıkar. Ölçüt piksel başına bit:

```
bpp = bitrate / (genişlik x yükseklik x fps)
```

h264 için ~0.065 bpp altı gözle görülür bozulma demek. shrink, hedefi tutturan bitrate'te **kabul edilebilir görünecek en yüksek çözünürlüğü** seçer — önce fps'i düşürür (60->30, en az fark edilen ödün), sonra gerekirse çözünürlüğü.

**3. İki geçiş + doğrulama.** Hedef bitrate iki geçişle kodlanır, sonra çıktı ölçülür. Hedefin üstündeyse bitrate düzeltilip yeniden kodlanır. Boyut hedeflemesini "güvenilmez" bulan araçların atladığı adım bu: tek geçişte tahmin edersen tutmaz, ölçüp düzeltirsen tutar.

**4. Ödünler açıkça yazılır.** 1080p'den 240p'ye ineceksen bunu kodlamadan önce söyler ve alternatif önerir:

```
  ödün   çözünürlük 1080p -> 240p | 60fps -> 30fps
  öneriler:
    --to 21.1 MB  -> 1080p korunur
    --trim 0:30   -> süreyi kısalt, çözünürlük korunsun
```

## Kurulum

Kodlama için ffmpeg gerekir (shrink onu çağırır):

```bash
brew install ffmpeg          # macOS
sudo apt install ffmpeg      # Debian/Ubuntu
winget install ffmpeg        # Windows
```

Sonra:

```bash
go build -o shrink ./cmd/shrink
```

## Kapsam

shrink tek iş yapar: hedef boyuta indirmek. Kesme, kırpma, filtre, altyazı, watermark, format dönüştürme **yoktur** ve eklenmeyecek — bunlar için genel amaçlı kodlama araçları zaten var. `--trim` tek istisna, çünkü o hedefe ulaşmanın bir yolu: kaliteden değil süreden ödün vermek.

## Durum

Çalışıyor, testleri var.

- [ ] Preset limitlerinin doğrulanması — platform limitleri değişiyor
- [ ] Windows ve Linux'ta test
- [ ] h265/AV1 opsiyonel bayrak olarak

## Lisans

MIT
