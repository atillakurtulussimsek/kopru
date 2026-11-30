//go:build darwin || linux

package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"net"
	"net/netip"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/xjasonlyu/tun2socks/v2/core"
	"github.com/xjasonlyu/tun2socks/v2/core/device/tun"
	"github.com/xjasonlyu/tun2socks/v2/log"
	"github.com/xjasonlyu/tun2socks/v2/tunnel"
	"github.com/xjasonlyu/tun2socks/v2/tunnel/statistic"
)

var version = "0.4.0"

type options struct {
	port     int
	dns      []string
	serial   string
	adbPath  string
	mtu      int
	logLevel string
	noADB    bool
	always   bool
	daemon   bool
}

func usage() {
	fmt.Fprintf(os.Stderr, `Köprü %s — Android telefonun mobil verisini USB ile bilgisayara paylaşır

Kullanım:
  sudo ./kopru install    Kur ve aç (arka planda çalışır)
  kopru on                Aç
  kopru off               Kapat (bilgisayar hemen kendi ağına döner)
  kopru status            Durumu göster
  sudo kopru uninstall    Kaldır
  sudo kopru              Terminalde çalıştır (Ctrl+C ile çık)
  sudo kopru cleanup      Çökme sonrası kalan ağ ayarlarını geri al

Seçenekler:
`, version)
}

func parseOptions(args []string) *options {
	fs := flag.NewFlagSet("kopru", flag.ExitOnError)
	o := &options{}
	dns := ""
	fs.IntVar(&o.port, "port", 28080, "telefondaki Köprü sunucusunun portu")
	fs.StringVar(&dns, "dns", "1.1.1.1,8.8.8.8", "kullanılacak DNS sunucuları (virgülle)")
	fs.StringVar(&o.serial, "serial", "", "birden fazla cihaz varsa adb seri numarası")
	fs.StringVar(&o.adbPath, "adb", "", "adb yolu (boşsa otomatik bulunur)")
	fs.IntVar(&o.mtu, "mtu", 1500, "TUN arayüzü MTU")
	fs.StringVar(&o.logLevel, "log", "warn", "günlük seviyesi: debug, info, warn, error, silent")
	fs.BoolVar(&o.noADB, "no-adb", false, "adb kullanma (port yönlendirmesi elle yapılmışsa)")
	fs.BoolVar(&o.always, "always", false, "servis modunda Wi-Fi bağlıyken de telefonu kullan")
	fs.Usage = func() { usage(); fs.PrintDefaults() }
	fs.Parse(args)
	o.dns = splitList(dns)
	return o
}

func main() {
	cmd, args := "", os.Args[1:]
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		cmd, args = args[0], args[1:]
	}
	o := parseOptions(args)

	switch cmd {
	case "status":
		printStatus()
		return
	case "", "daemon", "install", "uninstall", "cleanup", "on", "off":
	default:
		usage()
		os.Exit(2)
	}

	requireRoot()

	switch cmd {
	case "cleanup":
		if cleanupStale() {
			fmt.Println("Kalan ayarlar temizlendi.")
		} else {
			fmt.Println("Temizlenecek bir şey yok.")
		}
	case "install":
		install(o)
	case "on":
		serviceOn()
	case "off":
		if serviceOff() {
			fmt.Println("✓ Köprü kapatıldı.")
		} else {
			fmt.Println("Köprü zaten kapalı.")
		}
	case "uninstall":
		uninstall()
	case "daemon":
		o.daemon = true
		run(o)
	default:
		run(o)
	}
}

func requireRoot() {
	if os.Geteuid() == 0 {
		return
	}
	// TUN arayüzü ve rota ayarı root ister; kendimizi sudo ile yeniden çalıştır.
	self, _ := os.Executable()
	args := append([]string{"sudo", self}, os.Args[1:]...)
	if err := syscall.Exec("/usr/bin/sudo", args, os.Environ()); err != nil {
		fatal("sudo çalıştırılamadı: %v", err)
	}
}

// say, terminal modunda kullanıcıya, servis modunda günlüğe yazar.
func (o *options) say(format string, a ...any) {
	msg := fmt.Sprintf(format, a...)
	if o.daemon {
		fmt.Printf("%s %s\n", time.Now().Format("2006-01-02 15:04:05"), msg)
	} else {
		fmt.Printf("\r\033[K%s\n", msg)
	}
}

// run, ana döngüdür: telefon sunucusu hazır olunca tüneli kurar, sunucu
// kaybolunca (kablo çıktı, uygulamada "Durdur"a basıldı) her şeyi geri alır,
// böylece bilgisayar kendi Wi-Fi'sine döner. Sonra yeniden bekler.
func run(o *options) {
	if cleanupStale() {
		o.say("Önceki oturumdan kalan ayarlar temizlendi.")
	}
	lvl, err := log.ParseLevel(o.logLevel)
	if err != nil {
		fatal("geçersiz günlük seviyesi: %s", o.logLevel)
	}
	if l, err := log.NewLeveled(lvl); err == nil {
		log.SetLogger(l)
	}

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
	defer cancel()

	dialer := &KopruDialer{Addr: fmt.Sprintf("127.0.0.1:%d", o.port)}
	var adb *ADB
	if !o.noADB {
		// adb yoksa yalnız Wi-Fi hotspot üzerinden bağlanılabilir.
		if p, err := findADB(o.adbPath); err != nil {
			o.say("%v (USB kullanılamaz, yalnız Wi-Fi hotspot)", err)
		} else {
			adb = &ADB{Path: p, Serial: o.serial}
		}
	}

	firstRound := true
	for ctx.Err() == nil {
		writeStatus("bekleniyor", "", "")
		phone, ok := waitForServer(ctx, o, adb, dialer, firstRound)
		if !ok {
			break
		}
		firstRound = false
		if err := session(ctx, o, adb, dialer, phone); err != nil {
			o.say("Hata: %v", err)
			writeStatus("hata", "", err.Error())
			if !o.daemon {
				os.Exit(1)
			}
			sleepCtx(ctx, 5*time.Second)
		}
	}
	writeStatus("durdu", "", "")
	if adb != nil {
		adb.RemoveForward(o.port)
	}
	if !o.daemon {
		fmt.Println("\nÇıkıldı, ağ ayarları geri alındı.")
	}
}

// waitForServer, telefondaki Köprü sunucusu USB'den ya da telefonun Wi-Fi
// hotspot'undan PING'e yanıt verene kadar bekler ve d.Addr'ı ona ayarlar.
// Bağlantı hotspot üzerindense telefonun IP adresini döndürür (USB'de "").
func waitForServer(ctx context.Context, o *options, adb *ADB, d *KopruDialer, first bool) (string, bool) {
	local := fmt.Sprintf("127.0.0.1:%d", o.port)
	lastMsg := ""
	tell := func(msg string) {
		if msg != lastMsg {
			o.say("%s", msg)
			lastMsg = msg
		}
	}
	startedApp := false
	for ctx.Err() == nil {
		usbReady, msg := false, ""
		switch {
		case adb != nil && os.Geteuid() == 0 && invokingUser() == "":
			// Açılışta henüz kimse giriş yapmadı: adb'yi root olarak başlatırsak
			// telefon farklı bir anahtar görür ve yeniden yetki ister. Girişi bekle.
			msg = "Kullanıcı girişi bekleniyor…"
		case adb != nil:
			serial, state, err := adb.DeviceState()
			switch {
			case err != nil:
				msg = err.Error()
			case state == "":
				msg = "Telefon bekleniyor (USB kablosu ya da telefonun Köprü Wi-Fi hotspot'u)…"
			case state == "unauthorized":
				msg = "Telefon ekranındaki \"USB hata ayıklamaya izin ver\" sorusunu onaylayın."
			case state != "device":
				msg = "Telefon durumu: " + state
			default:
				if o.serial == "" {
					adb.Serial = serial
				}
				adb.Forward(o.port)
				// Terminal modunda ilk seferde uygulamayı biz açarız. Serviste açmayız:
				// telefon şarj için takıldığında mobil veri izinsiz harcanmasın;
				// paylaşımı telefondaki "Başlat" düğmesi başlatır.
				if !o.daemon && first && !startedApp {
					adb.StartApp(o.port)
					startedApp = true
				}
				d.Addr = local
				usbReady = d.Ping(2*time.Second) == nil
				if o.daemon {
					msg = "Telefon bağlı; paylaşım için telefondaki Köprü uygulamasında \"Başlat\"a basın."
				} else {
					msg = "Telefondaki Köprü sunucusu bekleniyor (uygulamada \"Başlat\"a basın)…"
				}
			}
		case o.noADB:
			d.Addr = local
			usbReady = d.Ping(2*time.Second) == nil
			msg = fmt.Sprintf("127.0.0.1:%d üzerinde sunucu bekleniyor…", o.port)
		default:
			msg = "Telefon bekleniyor (telefonun Köprü Wi-Fi hotspot'una bağlanın)…"
		}

		phone := ""
		if !usbReady {
			phone = findHotspotPhone(o.port)
		}
		if usbReady || phone != "" {
			if iface := blockingNetwork(o, phone); iface != "" {
				msg = fmt.Sprintf("Telefon hazır ama bilgisayar %s üzerinden bağlı; Köprü devreye girmiyor.", iface)
				writeStatus("beklemede ("+iface+" bağlı)", "", "")
			} else {
				if phone != "" {
					d.Addr = net.JoinHostPort(phone, fmt.Sprint(o.port))
				}
				return phone, true
			}
		}
		tell(msg)
		sleepCtx(ctx, 2*time.Second)
	}
	return "", false
}

// findHotspotPhone, bilgisayar telefonun Köprü hotspot'una bağlıysa telefonun
// adresini döndürür: hotspot'ta telefon ağ geçididir ve Köprü PING'ine yanıt verir.
func findHotspotPhone(port int) string {
	for _, l := range otherNetworks() {
		ip, err := netip.ParseAddr(l.Router)
		if err != nil || !ip.Is4() || !ip.IsPrivate() {
			continue
		}
		d := &KopruDialer{Addr: net.JoinHostPort(l.Router, fmt.Sprint(port))}
		if d.Ping(time.Second) == nil {
			return l.Router
		}
	}
	return ""
}

// hotspotLinked, bilgisayarın hâlâ telefonun hotspot'una bağlı olup olmadığını
// söyler. Wi-Fi koparsa telefona giden bağlantılar tünelin kendisine dönmesin
// diye oturum hemen kapatılmalı.
func hotspotLinked(phone string) bool {
	for _, l := range otherNetworks() {
		if l.Router == phone {
			return true
		}
	}
	return false
}

// session, tüneli kurar ve sunucu kaybolana ya da çıkış istenene kadar çalışır.
func session(ctx context.Context, o *options, adb *ADB, d *KopruDialer, phone string) error {
	dev, err := tun.Open(tunName, uint32(o.mtu))
	if err != nil {
		return fmt.Errorf("TUN arayüzü açılamadı: %w", err)
	}
	tunnel.T().SetDialer(d)
	tunnel.T().SetUDPTimeout(60 * time.Second)
	stk, err := core.CreateStack(&core.Config{LinkEndpoint: dev, TransportHandler: tunnel.T()})
	if err != nil {
		dev.Close()
		return fmt.Errorf("ağ yığını oluşturulamadı: %w", err)
	}
	st := &netState{Iface: dev.Name(), Port: o.port, DNS: o.dns}
	if adb != nil {
		st.ADB = adb.Path
	}
	defer func() {
		teardownNetwork(st)
		stk.Close()
		dev.Close()
	}()
	if err := setupNetwork(st); err != nil {
		return fmt.Errorf("ağ ayarlanamadı: %w", err)
	}
	statistic.DefaultManager.ResetStatistic()
	since := time.Now()
	via := "USB"
	if phone != "" {
		via = "Wi-Fi hotspot (" + phone + ")"
	}
	if o.daemon {
		o.say("Bağlandı: internet telefon üzerinden (%s, %s)", st.Iface, via)
	} else {
		o.say("✓ İnternet telefon üzerinden yönlendiriliyor (%s, %s). Çıkmak için Ctrl+C.", st.Iface, via)
	}
	writeStatusFull(statusInfo{State: "bağlı", Iface: st.Iface, Via: via, Since: since})

	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	var lostAt time.Time
	n := 0
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-tick.C:
		}
		n++
		if phone != "" && !hotspotLinked(phone) {
			o.say("Telefonun Wi-Fi hotspot'u ile bağlantı kesildi; ağ ayarları geri alındı, yeniden bekleniyor.")
			return nil
		}
		if n%5 == 0 {
			if iface := blockingNetwork(o, phone); iface != "" {
				o.say("Bilgisayar %s ağına bağlandı; Köprü devreden çıktı.", iface)
				return nil
			}
		}
		if err := d.Ping(1500 * time.Millisecond); err != nil {
			if lostAt.IsZero() {
				lostAt = time.Now()
				if !o.daemon {
					fmt.Print("\r\033[K⚠ Telefon yanıt vermiyor…")
				}
			}
			if adb != nil && phone == "" {
				if _, state, _ := adb.DeviceState(); state == "device" {
					adb.Forward(o.port)
				}
			}
			// Telefon sunucusu kapandıysa (bağlantı reddedildi) hemen, diğer
			// hatalarda kısa bir süre bekleyip bilgisayarı kendi ağına bırak.
			limit := 3 * time.Second
			if strings.Contains(err.Error(), "refused") {
				limit = 0
			}
			if time.Since(lostAt) >= limit {
				o.say("Telefon bağlantısı kesildi; ağ ayarları geri alındı, yeniden bekleniyor.")
				return nil
			}
			continue
		}
		if !lostAt.IsZero() {
			o.say("✓ Bağlantı geri geldi")
			lostAt = time.Time{}
		}
		snap := statistic.DefaultManager.Snapshot()
		writeStatusFull(statusInfo{
			State: "bağlı", Iface: st.Iface, Via: via, Since: since,
			Up: snap.UploadTotal, Down: snap.DownloadTotal, Conns: len(snap.Connections),
		})
		if !o.daemon {
			up, down := statistic.DefaultManager.Now()
			fmt.Printf("\r\033[K↑ %s/s  ↓ %s/s   toplam ↑ %s ↓ %s   bağlantı: %d",
				human(up), human(down), human(snap.UploadTotal), human(snap.DownloadTotal), len(snap.Connections))
		}
	}
}

// --- Durum dosyası (kopru status) ---

const statusFile = "/var/run/kopru.status"

type statusInfo struct {
	State   string    `json:"state"`
	Iface   string    `json:"iface,omitempty"`
	Via     string    `json:"via,omitempty"`
	Error   string    `json:"error,omitempty"`
	Since   time.Time `json:"since,omitempty"`
	Up      int64     `json:"up"`
	Down    int64     `json:"down"`
	Conns   int       `json:"conns"`
	Updated time.Time `json:"updated"`
}

func writeStatus(state, iface, errMsg string) {
	writeStatusFull(statusInfo{State: state, Iface: iface, Error: errMsg})
}

func writeStatusFull(s statusInfo) {
	s.Updated = time.Now()
	b, _ := json.Marshal(s)
	os.WriteFile(statusFile, b, 0o644)
}

func printStatus() {
	installed := serviceInstalled()
	running := installed && serviceRunning()
	b, err := os.ReadFile(statusFile)
	var s statusInfo
	if !running || err != nil || json.Unmarshal(b, &s) != nil {
		s = statusInfo{State: "-"}
	}
	switch {
	case !installed:
		fmt.Println("Köprü:  kurulu değil (sudo ./kopru install)")
	case !running:
		fmt.Println("Köprü:  kapalı (açmak için: kopru on)")
	default:
		fmt.Println("Köprü:  açık (kapatmak için: kopru off)")
	}
	if !running {
		return
	}
	fmt.Printf("Durum:  %s\n", s.State)
	if s.State == "bağlı" {
		fmt.Printf("Arayüz: %s, %s süredir\n", s.Iface, time.Since(s.Since).Round(time.Second))
		if s.Via != "" {
			fmt.Printf("Yol:    %s\n", s.Via)
		}
		fmt.Printf("Trafik: ↑ %s  ↓ %s  (%d bağlantı)\n", human(s.Up), human(s.Down), s.Conns)
	}
	if s.Error != "" {
		fmt.Printf("Hata:   %s\n", s.Error)
	}
	if installed {
		fmt.Printf("Günlük: %s\n", logPath)
	}
}

// blockingNetwork, servis modunda Köprü'nün devreye girmesini engelleyen
// başka bir bağlantı (Wi-Fi vb.) varsa adını döndürür. Telefonun kendi
// hotspot'u (ağ geçidi phone olan bağlantı) engel sayılmaz.
func blockingNetwork(o *options, phone string) string {
	if !o.daemon || o.always {
		return ""
	}
	for _, l := range otherNetworks() {
		if phone != "" && l.Router == phone {
			continue
		}
		return l.Iface
	}
	return ""
}

// --- yardımcılar ---

func sleepCtx(ctx context.Context, d time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(d):
	}
}

func fileExists(p string) bool { _, err := os.Stat(p); return err == nil }

func splitList(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func human(b int64) string {
	const unit = 1024
	if b < unit {
		return fmt.Sprintf("%d B", b)
	}
	div, exp := int64(unit), 0
	for n := b / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(b)/float64(div), "KMGT"[exp])
}

func fatal(format string, a ...any) {
	fmt.Fprintf(os.Stderr, "Hata: "+format+"\n", a...)
	os.Exit(1)
}
