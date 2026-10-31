//go:build linux

package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const (
	unitName    = "kopru.service"
	unitPath    = "/etc/systemd/system/" + unitName // elle kurulum
	pkgUnitPath = "/lib/systemd/system/" + unitName // .deb paketi
	installBin  = "/usr/local/bin/kopru"
	pkgBin      = "/usr/bin/kopru"
	logPath     = "/var/log/kopru.log"
	sudoersPath = "/etc/sudoers.d/kopru"
)

// installedFromPackage: .deb ile kurulduysa servis dosyası, sudoers kuralı ve
// ikili dosya paket tarafından yönetilir.
func installedFromPackage() bool { return fileExists(pkgUnitPath) && fileExists(pkgBin) }

func serviceInstalled() bool { return fileExists(unitPath) || fileExists(pkgUnitPath) }

func serviceRunning() bool {
	return exec.Command("systemctl", "is-active", "--quiet", unitName).Run() == nil
}

// unitFile, systemd servis tanımını üretir. Servis "enable" edilmez: bilgisayar
// açıldığında Köprü kapalı başlar, yalnız "kopru on" ile çalışır.
func unitFile(execStart string) string {
	return fmt.Sprintf(`[Unit]
Description=Köprü — Android telefonun mobil verisini USB ile paylaşır
After=network.target

[Service]
Type=simple
ExecStart=%s
Restart=always
RestartSec=5
StandardOutput=append:%s
StandardError=append:%s

[Install]
WantedBy=multi-user.target
`, execStart, logPath, logPath)
}

func sudoersRule(bin string) string {
	return fmt.Sprintf("# Köprü: şifresiz aç/kapat\n%%sudo ALL=(root) NOPASSWD: %[1]s on, %[1]s off\n%%admin ALL=(root) NOPASSWD: %[1]s on, %[1]s off\n", bin)
}

func install(o *options) {
	if installedFromPackage() {
		fmt.Println("Köprü paket olarak kurulu; ek kuruluma gerek yok.")
		printUsageHint()
		return
	}
	adbPath, err := findADB(o.adbPath)
	if err != nil {
		fatal("%v", err)
	}
	self, err := os.Executable()
	if err != nil {
		fatal("%v", err)
	}
	self, _ = filepath.EvalSymlinks(self)

	serviceOff()
	if self != installBin {
		if err := copyFile(self, installBin); err != nil {
			fatal("%s kopyalanamadı: %v", installBin, err)
		}
	}
	args := []string{installBin, "daemon", "-port", fmt.Sprint(o.port),
		"-dns", strings.Join(o.dns, ","), "-adb", adbPath, "-log", o.logLevel}
	if o.serial != "" {
		args = append(args, "-serial", o.serial)
	}
	if o.always {
		args = append(args, "-always")
	}
	if err := os.WriteFile(unitPath, []byte(unitFile(strings.Join(args, " "))), 0o644); err != nil {
		fatal("%s yazılamadı: %v", unitPath, err)
	}
	sh("systemctl", "daemon-reload")
	installSudoers(installBin)
	fmt.Println("✓ Köprü kuruldu.")
	serviceOn()
	printUsageHint()
}

func printUsageHint() {
	fmt.Printf(`
  kopru on       Aç   (arka planda çalışır)
  kopru off      Kapat
  kopru status   Durum
  Günlük:        %s

Bilgisayar yeniden başlayınca Köprü kapalı başlar; istediğinizde "kopru on" ile açın.
`, logPath)
}

func installSudoers(bin string) {
	tmp := sudoersPath + ".tmp"
	if os.WriteFile(tmp, []byte(sudoersRule(bin)), 0o440) != nil {
		return
	}
	if exec.Command("visudo", "-cf", tmp).Run() != nil {
		os.Remove(tmp)
		return
	}
	os.Rename(tmp, sudoersPath)
}

func serviceOn() {
	if !serviceInstalled() {
		fatal("Köprü kurulu değil. Önce: sudo ./kopru install")
	}
	if serviceRunning() {
		fmt.Println("Köprü zaten açık.")
		return
	}
	if err := sh("systemctl", "start", unitName); err != nil {
		fatal("servis başlatılamadı: %v", err)
	}
	fmt.Println("✓ Köprü açıldı. Wi-Fi yokken telefondaki uygulamada \"Başlat\"a basınca internet telefondan gelir.")
}

func serviceOff() bool {
	if !serviceRunning() {
		return false
	}
	// stop, SIGTERM gönderir ve servisin ağ ayarlarını geri alıp kapanmasını bekler.
	sh("systemctl", "stop", unitName)
	cleanupStale()
	os.Remove(statusFile)
	return true
}

func uninstall() {
	if installedFromPackage() {
		serviceOff()
		fmt.Println("Köprü paket olarak kurulu. Kaldırmak için: sudo apt remove kopru")
		return
	}
	serviceOff()
	removed := false
	for _, p := range []string{unitPath, installBin, statusFile, sudoersPath} {
		if os.Remove(p) == nil {
			removed = true
		}
	}
	sh("systemctl", "daemon-reload")
	cleanupStale()
	if removed {
		fmt.Println("✓ Köprü kaldırıldı, ağ ayarları geri alındı.")
	} else {
		fmt.Println("Kurulu bir Köprü bulunamadı.")
	}
}

func copyFile(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := dst + ".new"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, dst)
}
