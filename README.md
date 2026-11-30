# Köprü

Android telefonun mobil verisini USB kablosuyla ya da Wi-Fi hotspot üzerinden bilgisayara (macOS ve Ubuntu/Linux) paylaşan, PdaNet benzeri bir araç. Root gerekmez.

```
Uygulamalar ──► sanal arayüz (tun2socks) ──► 127.0.0.1:28080 ──adb forward/USB──► Telefon: Köprü sunucusu ──► mobil veri
```

- **Telefon (`android/`)**: Ön planda çalışan bir servis, `127.0.0.1:28080` üzerinde SOCKS5 tabanlı Köprü sunucusunu açar. Dış bağlantılar Wi-Fi açık olsa bile hücresel ağa bağlanır (ayardan kapatılabilir). Trafik operatöre normal telefon trafiği olarak görünür.
- **Bilgisayar (`desktop/`)**: Tek dosyalık Go programı (macOS ve Linux). `adb forward` ile USB tünelini kurar, sanal bir ağ arayüzü açar (macOS'ta `utun`, Linux'ta `kopru0`), tüm IPv4 trafiğini ve DNS'i bu arayüze yönlendirir. Kapanırken her şeyi geri alır.

## Kurulum

Dosyalar [Releases](https://github.com/atillakurtulussimsek/kopru/releases/latest) sayfasında.

### 1. Telefon
1. Ayarlar › Telefon hakkında › **Yapı numarası**na 7 kez dokunun. Geliştirici seçeneklerinden **USB hata ayıklama**yı açın.
2. `kopru.apk`'yı indirip kurun.

### 2a. Ubuntu / Debian
```bash
sudo apt install ./kopru_*_amd64.deb     # adb de birlikte kurulur
kopru on
```
Raspberry Pi gibi ARM cihazlarda `_arm64.deb` dosyasını kullanın. Diğer dağıtımlarda `kopru-linux-*.tar.gz`'yi açıp `sudo ./kopru install` çalıştırın; `ip` ve `adb` kurulu olmalı, DNS için systemd-resolved kullanılır.

Kaldırmak için: `sudo apt remove kopru`.

### 2b. macOS
```bash
brew install android-platform-tools      # adb
xattr -d com.apple.quarantine ./kopru    # indirilen dosyanın karantinasını kaldır
sudo ./kopru install
```
Kaldırmak için: `sudo kopru uninstall`.

### İlk bağlantı
Telefonu USB ile takın ve telefonda çıkan **"USB hata ayıklamaya izin ver"** sorusunu onaylayın ("Her zaman izin ver" işaretli olsun).

## Kullanım

```bash
kopru on       # aç (şifre sormaz)
kopru off      # kapat: bilgisayar hemen kendi ağına döner
kopru status   # açık/kapalı, bağlı mı, ne kadar trafik geçti
```

Bilgisayar yeniden başlayınca Köprü **kapalı** başlar.

Açıkken **Wi-Fi (ya da başka bir bağlantı) varsa devreye girmez.** Wi-Fi yokken:
- Telefondaki Köprü uygulamasında **Başlat** → bilgisayar internete telefondan çıkar.
- **Durdur**, kabloyu çıkarmak ya da Wi-Fi'nin geri gelmesi → bilgisayar birkaç saniye içinde kendi ağına döner.

Wi-Fi bağlıyken de telefonu kullanmak isterseniz: `sudo kopru install -always` (yalnız macOS ve tar.gz kurulumu).

Günlük `/var/log/kopru.log` dosyasındadır.

### Wi-Fi hotspot ile (kablosuz)
1. Telefondaki Köprü uygulamasında **"Wi-Fi hotspot aç"** seçeneğini işaretleyin (ilk seferde konum ya da "yakındaki cihazlar" izni istenir) ve **Başlat**'a basın.
2. Uygulamada görünen ağ adına ve şifreye bilgisayardan bağlanın. Bu bilgiler hotspot her açıldığında değişebilir.
3. Bilgisayarda Köprü açıksa (`kopru on` ya da `sudo kopru`) telefonu kendiliğinden bulur; adb ve kablo gerekmez.

Bu hotspot telefonun normal hotspot'undan farklıdır: internet paylaşmaz, trafik yalnız Köprü sunucusu üzerinden, USB'deki gibi telefonun kendi trafiği olarak çıkar. Telefonun kendi hotspot'u açıkken bu seçenek çalışmaz. USB ve hotspot birlikte hazırsa USB kullanılır.

### Servis olmadan, terminalde
`sudo kopru` ile çalıştırıp `Ctrl+C` ile kapatabilirsiniz. Bu modda telefondaki uygulama otomatik açılır. Program beklenmedik biçimde kapanırsa `sudo kopru cleanup` rota ve DNS ayarlarını geri alır; bir sonraki çalıştırmada bu temizlik otomatik yapılır.

Seçenekler: `-port`, `-dns 1.1.1.1,8.8.8.8`, `-serial` (birden fazla telefon bağlıysa), `-log debug`, `-no-adb`.

## Protokol

Standart SOCKS5 el sıkışması ve iki özel komut kullanılır:

| Komut | Anlamı |
|---|---|
| `0x01` CONNECT | Standart TCP bağlantısı |
| `0x80` UDP_TUNNEL | Tek hedefe UDP. Veriler TCP içinde `[2 bayt uzunluk][veri]` çerçeveleriyle taşınır. `adb forward` yalnız TCP taşıdığı için gerekli; DNS, QUIC ve oyunlar bununla çalışır. |
| `0x81` PING | Canlılık kontrolü |

## Kaynaktan derleme

```bash
cd desktop && make mac      # dist/kopru (Intel + Apple Silicon, macOS'ta)
cd desktop && make linux    # dist/kopru-linux-{amd64,arm64}
packaging/build-deb.sh 0.5.0 amd64 dist/kopru-linux-amd64 dist
cd android && ./gradlew assembleRelease
```

Not: `desktop/go.mod` içindeki `replace` satırları, golang.org proxy'sine erişilemeyen ortamlar için eklenmiş GitHub aynalarıdır. Normal bir ortamda bu satırları silip `go mod tidy` çalıştırabilirsiniz.

## Bilinen sınırlar
- Yalnız IPv4 tünellenir. Bilgisayarın başka bir IPv6 bağlantısı varsa IPv6 trafiği o bağlantıdan gider.
- Yalnız USB destekleniyor; Wi-Fi modu henüz yok.
- `ping` (ICMP) tünelden geçmez.
- Tethering'in hat sözleşmesine göre kısıtlı olup olmadığını kontrol etmek kullanıcının sorumluluğundadır.
