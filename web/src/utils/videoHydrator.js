/**
 * videoHydrator.js — 阅读态 / 编辑内预览 / 历史版本中的平铺视频播放器 DOM 增强器。
 *
 * 与编辑态 AttachmentVideoCard.vue 保持完全一致的交互与视觉体验：
 * - <video preload="metadata" controls controlsList="nodownload noplaybackrate nofullscreen" playsinline>
 * - 右上角悬浮控制条：1X/1.5X/2X/3X 倍速（菜单内嵌于卡片容器，全屏态同样可用）、全屏、原文件名下载、⋮ 更多菜单
 * - 多视频互斥播放、编码异常降级提示 + 原文件名下载按钮
 */

function formatSpeedLabel(rate) {
  return `${rate}X`
}

export function hydrateTiledVideoCard(el, meta, ctx) {
  const {
    previewUrl,
    sizeLabel,
    icons,
    speedOptions = [1, 1.5, 2, 3],
    pauseOthers,
    onDownload,
    onMore
  } = ctx

  el.classList.remove('sn-att-pill', 'sn-att-pill-static')
  el.classList.add('sn-att-video-host')
  el.removeAttribute('role')
  el.removeAttribute('tabindex')
  el.removeAttribute('title')
  el.setAttribute('data-att-cat', 'video')
  el.textContent = ''

  const card = document.createElement('div')
  card.className = 'sn-vid-card'
  if (meta.width) {
    card.style.width = `${meta.width}px`
  }

  const stage = document.createElement('div')
  stage.className = 'sn-vid-stage'

  const video = document.createElement('video')
  video.className = 'sn-vid-el'
  video.preload = 'metadata'
  video.controls = true
  video.setAttribute('controlsList', 'nodownload noplaybackrate nofullscreen')
  video.setAttribute('playsinline', '')
  video.src = previewUrl

  let currentRate = 1
  const applyRate = () => {
    try { video.playbackRate = currentRate } catch { /* ignore */ }
  }
  video.addEventListener('loadedmetadata', applyRate)
  video.addEventListener('play', () => {
    applyRate()
    if (typeof pauseOthers === 'function') pauseOthers(video)
  })

  // 编码异常降级区
  const errBox = document.createElement('div')
  errBox.className = 'sn-vid-error'
  errBox.style.display = 'none'

  const errTitle = document.createElement('div')
  errTitle.className = 'sn-vid-error-msg'
  errTitle.textContent = '当前环境暂不支持直接播放该视频编码'

  const errBtn = document.createElement('button')
  errBtn.type = 'button'
  errBtn.className = 'sn-vid-error-dl'
  errBtn.textContent = '下载查看'
  errBtn.addEventListener('click', (ev) => {
    ev.preventDefault()
    ev.stopPropagation()
    onDownload(meta)
  })
  errBox.append(errTitle, errBtn)

  video.addEventListener('error', () => {
    video.style.display = 'none'
    errBox.style.display = 'flex'
  })

  // 右上角半透明悬浮控制条
  const bar = document.createElement('div')
  bar.className = 'sn-vid-bar'

  // 倍速选择（下拉菜单内嵌于 card 内，进入全屏依然可见可点击）
  const speedWrap = document.createElement('div')
  speedWrap.className = 'sn-vid-speed-wrap'

  const speedBtn = document.createElement('button')
  speedBtn.type = 'button'
  speedBtn.className = 'sn-vid-btn sn-vid-speed-btn'
  speedBtn.title = '播放倍速'
  speedBtn.setAttribute('aria-label', '播放倍速')
  speedBtn.textContent = '1X ▾'

  const speedMenu = document.createElement('div')
  speedMenu.className = 'sn-vid-speed-menu'
  speedMenu.style.display = 'none'

  const speedItemEls = []
  speedOptions.forEach((rate) => {
    const opt = document.createElement('button')
    opt.type = 'button'
    opt.className = 'sn-vid-speed-opt' + (rate === 1 ? ' is-active' : '')
    opt.setAttribute('data-speed', String(rate))
    opt.textContent = formatSpeedLabel(rate)
    opt.addEventListener('click', (ev) => {
      ev.preventDefault()
      ev.stopPropagation()
      currentRate = rate
      applyRate()
      speedBtn.textContent = `${formatSpeedLabel(rate)} ▾`
      speedItemEls.forEach((b) => b.classList.toggle('is-active', Number(b.getAttribute('data-speed')) === rate))
      speedMenu.style.display = 'none'
    })
    speedItemEls.push(opt)
    speedMenu.appendChild(opt)
  })

  speedBtn.addEventListener('click', (ev) => {
    ev.preventDefault()
    ev.stopPropagation()
    const open = speedMenu.style.display !== 'none'
    speedMenu.style.display = open ? 'none' : 'flex'
  })

  speedWrap.append(speedBtn, speedMenu)

  // 全屏按钮
  const fsBtn = document.createElement('button')
  fsBtn.type = 'button'
  fsBtn.className = 'sn-vid-btn sn-vid-fs-btn'
  fsBtn.title = '全屏播放'
  fsBtn.setAttribute('aria-label', '全屏播放')
  fsBtn.innerHTML = icons.fullscreen

  const syncFsUi = () => {
    const active = document.fullscreenElement === card || document.webkitFullscreenElement === card
    card.classList.toggle('is-fullscreen', active)
    fsBtn.title = active ? '退出全屏' : '全屏播放'
    fsBtn.setAttribute('aria-label', active ? '退出全屏' : '全屏播放')
    fsBtn.innerHTML = active ? icons.exitFullscreen : icons.fullscreen
  }

  fsBtn.addEventListener('click', async (ev) => {
    ev.preventDefault()
    ev.stopPropagation()
    const active = document.fullscreenElement === card || document.webkitFullscreenElement === card
    try {
      if (active) {
        if (document.exitFullscreen) await document.exitFullscreen()
        else if (document.webkitExitFullscreen) document.webkitExitFullscreen()
      } else if (card.requestFullscreen) {
        await card.requestFullscreen()
      } else if (card.webkitRequestFullscreen) {
        card.webkitRequestFullscreen()
      } else if (typeof video.webkitEnterFullscreen === 'function') {
        video.webkitEnterFullscreen()
      }
    } catch {
      try { video.webkitEnterFullscreen?.() } catch { /* ignore */ }
    }
  })

  document.addEventListener('fullscreenchange', syncFsUi)

  // 下载按钮（原文件名）
  const dlBtn = document.createElement('button')
  dlBtn.type = 'button'
  dlBtn.className = 'sn-vid-btn sn-vid-dl-btn'
  dlBtn.title = `下载 ${meta.name}`
  dlBtn.setAttribute('aria-label', `下载 ${meta.name}`)
  dlBtn.innerHTML = icons.download
  dlBtn.addEventListener('click', (ev) => {
    ev.preventDefault()
    ev.stopPropagation()
    onDownload(meta)
  })

  bar.append(speedWrap, fsBtn, dlBtn)

  if (typeof onMore === 'function') {
    const moreBtn = document.createElement('button')
    moreBtn.type = 'button'
    moreBtn.className = 'sn-vid-btn sn-vid-more-btn'
    moreBtn.title = '更多操作'
    moreBtn.setAttribute('aria-label', `${meta.name} 更多操作`)
    moreBtn.innerHTML = icons.more
    moreBtn.addEventListener('click', (ev) => {
      ev.preventDefault()
      ev.stopPropagation()
      speedMenu.style.display = 'none'
      onMore(meta, ev, el)
    })
    bar.appendChild(moreBtn)
  }

  stage.append(video, errBox, bar)

  const foot = document.createElement('div')
  foot.className = 'sn-vid-foot'
  const fname = document.createElement('span')
  fname.className = 'sn-vid-name'
  fname.textContent = meta.name
  fname.title = meta.name
  const fsize = document.createElement('span')
  fsize.className = 'sn-vid-size'
  fsize.textContent = sizeLabel
  foot.append(fname, fsize)

  card.append(stage, foot)
  el.appendChild(card)
}
