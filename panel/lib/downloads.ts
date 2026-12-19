/** The GitHub Releases the auto-update reads too, with every version and system. */
export const RELEASES_URL = 'https://github.com/bumaruf/discord-go-vpn/releases/latest'

const INSTALL_COMMAND =
  'curl -fsSL https://raw.githubusercontent.com/bumaruf/discord-go-vpn/main/install.sh | sudo sh'

/** Release file names never change between versions, so `latest/download/<name>` always works. */
const RELEASE_FILES = {
  windowsInstaller: 'shade-setup-windows-amd64.exe',
  deb: 'shade-linux-amd64.deb',
  rpm: 'shade-linux-amd64.rpm',
  arch: 'shade-linux-amd64.pkg.tar.zst',
  apk: 'shade.apk',
} as const

export type LinuxPackage = { format: 'deb' | 'rpm' | 'arch'; url: string }

export type DownloadChoice =
  | { system: 'windows' | 'android' | 'other'; url: string }
  | { system: 'linux'; command: string; packages: LinuxPackage[] }

function releaseFile(name: string): string {
  return `${RELEASES_URL}/download/${name}`
}

/** What "Baixar o app" offers to the system the user agent names. */
export function chooseDownload(userAgent: string | null): DownloadChoice {
  const agent = userAgent ?? ''
  if (/Windows NT/.test(agent)) {
    return { system: 'windows', url: releaseFile(RELEASE_FILES.windowsInstaller) }
  }
  // Android's user agent names Linux too.
  if (/Android/.test(agent)) return { system: 'android', url: releaseFile(RELEASE_FILES.apk) }
  if (/Linux/.test(agent)) {
    return {
      system: 'linux',
      command: INSTALL_COMMAND,
      packages: (['deb', 'rpm', 'arch'] as const).map((format) => ({
        format,
        url: releaseFile(RELEASE_FILES[format]),
      })),
    }
  }
  return { system: 'other', url: RELEASES_URL }
}
