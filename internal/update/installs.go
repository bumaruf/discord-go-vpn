package update

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"strings"
	"time"

	"github.com/bumaruf/discord-go-vpn/internal/platform/appdir"
)

const (
	installedFile = "update-installed"
	// installAgainAfter is how long a release this computer already installed waits for another
	// try, when something put the old executable back.
	installAgainAfter = 24 * time.Hour
)

// installedBefore keeps a release from being installed over and over by a binary that still
// reports the old version. The executable tells by itself when it is that release; the record
// covers one that something put back.
func installedBefore(exe string, asset Asset, now time.Time) bool {
	if sum, err := hashFile(exe); err == nil && sum == asset.SHA256 {
		return true
	}
	path, err := appdir.Path(installedFile)
	if err != nil {
		return false
	}
	data, _ := os.ReadFile(path)
	sum, at, _ := strings.Cut(strings.TrimSpace(string(data)), " ")
	installed, err := time.Parse(time.RFC3339, at)
	return err == nil && sum == asset.SHA256 && now.Sub(installed).Abs() < installAgainAfter
}

func rememberInstall(asset Asset, now time.Time) {
	_ = appdir.WriteFile(installedFile, []byte(asset.SHA256+" "+now.UTC().Format(time.RFC3339)+"\n"))
}

func hashFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}
