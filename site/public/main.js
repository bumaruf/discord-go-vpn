const reducedMotion = matchMedia('(prefers-reduced-motion: reduce)')

function detectSystem(userAgent) {
  // Android's user agent names Linux too.
  if (/Android/.test(userAgent)) return 'android'
  if (/Windows/.test(userAgent)) return 'windows'
  if (/Linux/.test(userAgent)) return 'linux'
  return 'other'
}

function setUpDownloads(system) {
  document.documentElement.dataset.system = system

  const toggle = document.querySelector('#options-toggle')
  const options = document.querySelector('#options')
  const otherSystems = document.querySelector('#other-systems')
  const showOptions = (open) => {
    options.hidden = !open
    toggle.setAttribute('aria-expanded', String(open))
  }
  toggle.addEventListener('click', () => showOptions(options.hidden))
  otherSystems.addEventListener('click', () => showOptions(true))

  if (system === 'other') return
  showOptions(false)
  toggle.querySelector('[data-options-label]').textContent = 'Outros sistemas e opções'
  otherSystems.textContent = 'Outros sistemas'
  const mine = document.querySelector(`[data-system-card="${system}"]`)
  mine.dataset.mine = ''
  mine.parentElement.prepend(mine)
}

function setUpCopy() {
  const buttons = [...document.querySelectorAll('[data-copy]')].map((button) => {
    const label = button.querySelector('[data-copy-label]')
    return { button, label, idle: label.textContent, copied: label.dataset.copiedLabel }
  })
  const announcement = document.querySelector('#announcement')
  const command = document.querySelector('[data-command]').textContent
  let reset

  const show = (state, message) => {
    for (const { button, label, idle, copied } of buttons) {
      button.toggleAttribute('data-copied', state === 'copied')
      label.textContent = { idle, copied, failed: 'Não deu para copiar' }[state]
    }
    announcement.textContent = message
  }
  const copy = async () => {
    clearTimeout(reset)
    try {
      await navigator.clipboard.writeText(command)
      show('copied', 'Comando copiado.')
    } catch {
      show('failed', 'Não deu para copiar. Selecione o comando e copie.')
    }
    reset = setTimeout(() => show('idle', ''), 2200)
  }
  for (const { button } of buttons) button.addEventListener('click', copy)
}

function setUpDemo() {
  const finished = { discord: 'on', roomA: 'on', roomB: 'off' }
  const off = { discord: 'off', roomA: 'off', roomB: 'off' }
  const connecting = { ...off, discord: 'connecting' }
  const discordOnly = { ...off, discord: 'on' }
  const joining = { ...discordOnly, roomA: 'connecting' }
  const loop = [off, connecting, connecting, discordOnly, joining, ...Array(5).fill(finished)]

  const demo = document.querySelector('#demo')
  const summary = document.querySelector('#demo-summary')
  const play = document.querySelector('#demo-play')
  const items = [...demo.querySelectorAll('[data-item]')]
  const timers = {}
  let state = finished
  let pausedByVisitor = false
  let ticking

  const render = (next) => {
    state = next
    for (const item of items) {
      const value = state[item.dataset.item]
      item.dataset.state = value
      item.querySelector('[data-line]').textContent = item.dataset[value]
      item.querySelector('[role="switch"]').setAttribute('aria-checked', String(value !== 'off'))
    }

    const rooms = [state.roomA, state.roomB].filter((value) => value === 'on').length
    const discord = { on: 'Discord no túnel', off: 'Túnel desligado', connecting: 'Conectando o Discord…' }[
      state.discord
    ]
    const inRooms = ['nenhuma sala ligada', '1 sala ligada', '2 salas ligadas'][rooms]
    summary.textContent = state.discord === 'off' && rooms === 0 ? 'Tudo desligado' : `${discord} · ${inRooms}`
    summary.dataset.tone = state.discord === 'off' && rooms > 0 ? 'on' : state.discord
    document.querySelector('[data-tile="discord"]').toggleAttribute('data-lit', state.discord === 'on')
    document.querySelector('[data-tile="rooms"]').toggleAttribute('data-lit', rooms > 0)
  }

  const stop = () => {
    clearInterval(ticking)
    ticking = undefined
    play.removeAttribute('data-playing')
    play.querySelector('[data-play-label]').textContent = 'Reproduzir'
  }
  const start = () => {
    stop()
    Object.values(timers).forEach(clearTimeout)
    let phase = 0
    render(loop[phase])
    ticking = setInterval(() => {
      phase = (phase + 1) % loop.length
      render(loop[phase])
    }, 1100)
    play.setAttribute('data-playing', '')
    play.querySelector('[data-play-label]').textContent = 'Pausar'
  }

  play.addEventListener('click', () => {
    pausedByVisitor = ticking !== undefined
    if (pausedByVisitor) stop()
    else start()
  })

  const connect = (name) => {
    clearTimeout(timers[name])
    timers[name] = setTimeout(() => render({ ...state, [name]: 'on' }), name === 'discord' ? 1800 : 900)
  }
  // Touching a switch takes over from the loop, so what the loop left connecting finishes here.
  const toggleItem = (name) => {
    stop()
    pausedByVisitor = true
    clearTimeout(timers[name])
    for (const other in state) if (other !== name && state[other] === 'connecting') connect(other)
    if (state[name] !== 'off') return render({ ...state, [name]: 'off' })
    if (reducedMotion.matches) return render({ ...state, [name]: 'on' })
    render({ ...state, [name]: 'connecting' })
    connect(name)
  }
  for (const item of items) {
    const button = item.querySelector('[role="switch"]')
    button.disabled = false
    button.addEventListener('click', () => toggleItem(item.dataset.item))
  }

  const followMotionPreference = () => {
    if (reducedMotion.matches) {
      stop()
      render(finished)
    } else if (!pausedByVisitor) start()
  }
  reducedMotion.addEventListener('change', followMotionPreference)
  followMotionPreference()
}

// Only the sections that start below the fold wait for the scroll.
function setUpReveals() {
  if (reducedMotion.matches) return
  const observer = new IntersectionObserver(
    (entries) => {
      for (const { isIntersecting, target } of entries) {
        if (!isIntersecting) continue
        observer.unobserve(target)
        target.dataset.reveal = 'shown'
      }
    },
    { threshold: 0.12 },
  )
  for (const section of document.querySelectorAll('[data-reveal]')) {
    if (section.getBoundingClientRect().top <= innerHeight * 0.9) continue
    section.dataset.reveal = 'waiting'
    observer.observe(section)
  }
}

setUpDownloads(detectSystem(navigator.userAgent))
setUpCopy()
setUpDemo()
setUpReveals()
