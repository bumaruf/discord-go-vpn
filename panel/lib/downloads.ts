// The fixed names in README.md → "Arquivos da release". The landing page offers the same files,
// and site/site_test.go checks both against the Makefile's release list.
import RELEASE_FILES from './release-files.json'

/** The newest release on GitHub, the one the auto-update reads too, with the files of every system. */
export const LATEST_RELEASE_URL = 'https://github.com/bumaruf/discord-go-vpn/releases/latest'

const INSTALL_COMMAND =
  'curl -fsSL https://raw.githubusercontent.com/bumaruf/discord-go-vpn/main/install.sh | sudo sh'

export type LinuxPackage = {
  format: keyof typeof RELEASE_FILES.linuxPackages
  url: string
}

export type DownloadChoice =
  | { system: 'android' | 'other'; url: string }
  // Browsers on Windows on ARM usually claim x64, so the arm64 installer is only offered beside it.
  | { system: 'windows'; url: string; arm64Url: string }
  | { system: 'linux'; command: string; packages: LinuxPackage[] }

function releaseFile(name: string): string {
  return `${LATEST_RELEASE_URL}/download/${name}`
}

/** What "Baixar o app" offers to the system the user agent names. */
export function chooseDownload(userAgent: string | null): DownloadChoice {
  const agent = userAgent ?? ''
  if (/Windows NT/.test(agent)) {
    return {
      system: 'windows',
      url: releaseFile(RELEASE_FILES.windowsInstaller.amd64),
      arm64Url: releaseFile(RELEASE_FILES.windowsInstaller.arm64),
    }
  }
  // Android's user agent names Linux too.
  if (/Android/.test(agent)) return { system: 'android', url: releaseFile(RELEASE_FILES.apk) }
  if (/Linux/.test(agent)) {
    return {
      system: 'linux',
      command: INSTALL_COMMAND,
      packages: Object.entries(RELEASE_FILES.linuxPackages).map(([format, name]) => ({
        format: format as LinuxPackage['format'],
        url: releaseFile(name),
      })),
    }
  }
  return { system: 'other', url: LATEST_RELEASE_URL }
}
