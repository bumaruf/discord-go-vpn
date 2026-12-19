import { describe, expect, it } from 'vitest'
import { chooseDownload } from './downloads'

const LATEST = 'https://github.com/bumaruf/discord-go-vpn/releases/latest'

const userAgents = {
  windowsChrome:
    'Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36',
  windowsFirefox:
    'Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:133.0) Gecko/20100101 Firefox/133.0',
  linuxFirefox: 'Mozilla/5.0 (X11; Linux x86_64; rv:133.0) Gecko/20100101 Firefox/133.0',
  ubuntuFirefox: 'Mozilla/5.0 (X11; Ubuntu; Linux x86_64; rv:133.0) Gecko/20100101 Firefox/133.0',
  linuxChrome:
    'Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36',
  android:
    'Mozilla/5.0 (Linux; Android 14; Pixel 8) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Mobile Safari/537.36',
  macSafari:
    'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.1 Safari/605.1.15',
  iphone:
    'Mozilla/5.0 (iPhone; CPU iPhone OS 18_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.1 Mobile/15E148 Safari/604.1',
  chromeOS:
    'Mozilla/5.0 (X11; CrOS x86_64 14541.0.0) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36',
}

describe('chooseDownload', () => {
  it.each([userAgents.windowsChrome, userAgents.windowsFirefox])(
    'gives Windows the x64 installer, with the arm64 one beside it: %s',
    (userAgent) => {
      expect(chooseDownload(userAgent)).toEqual({
        system: 'windows',
        url: `${LATEST}/download/shade-setup-windows-amd64.exe`,
        arm64Url: `${LATEST}/download/shade-setup-windows-arm64.exe`,
      })
    },
  )

  it.each([userAgents.linuxFirefox, userAgents.ubuntuFirefox, userAgents.linuxChrome])(
    'gives Linux the install.sh command and the three packages: %s',
    (userAgent) => {
      expect(chooseDownload(userAgent)).toEqual({
        system: 'linux',
        command:
          'curl -fsSL https://raw.githubusercontent.com/bumaruf/discord-go-vpn/main/install.sh | sudo sh',
        packages: [
          { format: 'deb', url: `${LATEST}/download/shade-linux-amd64.deb` },
          { format: 'rpm', url: `${LATEST}/download/shade-linux-amd64.rpm` },
          { format: 'arch', url: `${LATEST}/download/shade-linux-amd64.pkg.tar.zst` },
        ],
      })
    },
  )

  it('gives Android the APK, not the Linux command its user agent would match', () => {
    expect(chooseDownload(userAgents.android)).toEqual({
      system: 'android',
      url: `${LATEST}/download/shade.apk`,
    })
  })

  it.each([userAgents.macSafari, userAgents.iphone, userAgents.chromeOS, '', null])(
    'sends any other system to the Releases page: %s',
    (userAgent) => {
      expect(chooseDownload(userAgent)).toEqual({ system: 'other', url: LATEST })
    },
  )
})
