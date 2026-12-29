//go:build windows

package main

import (
	_ "embed"
	"encoding/binary"
	"errors"
	"log"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

//go:embed build/windows/icon.ico
var embeddedTrayIconICO []byte

type trayCallbacks struct {
	onOpen           func()
	onSync           func()
	canSync          func() bool
	onQuit           func()
	onSystemShutdown func()
}

type trayController struct {
	hwnd     atomic.Uintptr
	stopOnce sync.Once
	done     chan struct{}
}

func (t *trayController) HWND() uintptr {
	if t == nil {
		return 0
	}
	return t.hwnd.Load()
}

func (t *trayController) Stop() {
	if t == nil {
		return
	}
	t.stopOnce.Do(func() {
		if h := t.hwnd.Load(); h != 0 {
			_, _, _ = procPostMessageW.Call(h, wmClose, 0, 0)
		}
		if t.done != nil {
			<-t.done
		}
	})
}

var (
	modUser32   = windows.NewLazySystemDLL("user32.dll")
	modShell32  = windows.NewLazySystemDLL("shell32.dll")
	modKernel32 = windows.NewLazySystemDLL("kernel32.dll")

	procRegisterClassExW         = modUser32.NewProc("RegisterClassExW")
	procCreateWindowExW          = modUser32.NewProc("CreateWindowExW")
	procDestroyWindow            = modUser32.NewProc("DestroyWindow")
	procDefWindowProcW           = modUser32.NewProc("DefWindowProcW")
	procGetMessageW              = modUser32.NewProc("GetMessageW")
	procTranslateMessage         = modUser32.NewProc("TranslateMessage")
	procDispatchMessageW         = modUser32.NewProc("DispatchMessageW")
	procPostQuitMessage          = modUser32.NewProc("PostQuitMessage")
	procPostMessageW             = modUser32.NewProc("PostMessageW")
	procRegisterWindowMessageW   = modUser32.NewProc("RegisterWindowMessageW")
	procCreateIconFromResourceEx = modUser32.NewProc("CreateIconFromResourceEx")
	procLoadIconW                = modUser32.NewProc("LoadIconW")
	procDestroyIcon              = modUser32.NewProc("DestroyIcon")
	procGetSystemMetrics         = modUser32.NewProc("GetSystemMetrics")
	procCreatePopupMenu          = modUser32.NewProc("CreatePopupMenu")
	procAppendMenuW              = modUser32.NewProc("AppendMenuW")
	procSetMenuDefaultItem       = modUser32.NewProc("SetMenuDefaultItem")
	procTrackPopupMenu           = modUser32.NewProc("TrackPopupMenu")
	procDestroyMenu              = modUser32.NewProc("DestroyMenu")
	procGetCursorPos             = modUser32.NewProc("GetCursorPos")
	procSetForegroundWindow      = modUser32.NewProc("SetForegroundWindow")
	procBringWindowToTop         = modUser32.NewProc("BringWindowToTop")
	procShowWindow               = modUser32.NewProc("ShowWindow")
	procIsIconic                 = modUser32.NewProc("IsIconic")
	procIsWindowVisible          = modUser32.NewProc("IsWindowVisible")
	procEnumWindows              = modUser32.NewProc("EnumWindows")
	procGetWindowThreadProcessId = modUser32.NewProc("GetWindowThreadProcessId")
	procGetWindowTextW           = modUser32.NewProc("GetWindowTextW")
	procAllowSetForegroundWindow = modUser32.NewProc("AllowSetForegroundWindow")
	procShellNotifyIconW         = modShell32.NewProc("Shell_NotifyIconW")
	procGetModuleHandleW         = modKernel32.NewProc("GetModuleHandleW")
)

const (
	wmNull            = 0x0000
	wmDestroy         = 0x0002
	wmClose           = 0x0010
	wmQueryEndSession = 0x0011
	wmEndSession      = 0x0016
	wmApp             = 0x8000
	wmTrayIcon        = wmApp + 1
	wmLButtonUp       = 0x0202
	wmLButtonDblClk   = 0x0203
	wmRButtonUp       = 0x0205
	wmContextMenu     = 0x007B

	nimAdd    = 0x00000000
	nimDelete = 0x00000002

	nifMessage = 0x00000001
	nifIcon    = 0x00000002
	nifTip     = 0x00000004

	smCxSmIcon = 49

	mfString    = 0x00000000
	mfGrayed    = 0x00000001
	mfSeparator = 0x00000800

	tpmRightButton = 0x0002
	tpmNonotify    = 0x0080
	tpmReturnCmd   = 0x0100

	swShow    = 5
	swRestore = 9

	idiApplication = 32512
	asfwAny        = 0xFFFFFFFF

	cmdTrayOpen = 1001
	cmdTraySync = 1002
	cmdTrayQuit = 1003
)

type wndClassExW struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     uintptr
	hIcon         uintptr
	hCursor       uintptr
	hbrBackground uintptr
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       uintptr
}

type winPoint struct {
	x int32
	y int32
}

type winMsg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      winPoint
}

type notifyIconDataW struct {
	cbSize            uint32
	hWnd              uintptr
	uID               uint32
	uFlags            uint32
	uCallbackMessage  uint32
	hIcon             uintptr
	szTip             [128]uint16
	dwState           uint32
	dwStateMask       uint32
	szInfo            [256]uint16
	uTimeoutOrVersion uint32
	szInfoTitle       [64]uint16
	dwInfoFlags       uint32
	guidItem          windows.GUID
	hBalloonIcon      uintptr
}

type trayRuntime struct {
	hwnd              uintptr
	hIcon             uintptr
	taskbarCreatedMsg uint32
	callbacks         trayCallbacks
	iconAdded         bool
	ownsIcon          bool
}

var (
	trayRegistryMu sync.RWMutex
	trayRegistry   = map[uintptr]*trayRuntime{}
	trayClassOnce  sync.Once
	trayClassName  = "StickyNoteTrayWindowClass"
	trayWndProcPtr = syscall.NewCallback(trayWndProc)
)

// selectICOFrame 从标准 ICO 字节流中选择最贴合目标像素尺寸的帧（优先 >= targetPx 的最小帧）。
func selectICOFrame(ico []byte, targetPx int) ([]byte, error) {
	if len(ico) < 6 {
		return nil, errors.New("ico data too short")
	}
	reserved := binary.LittleEndian.Uint16(ico[0:2])
	typ := binary.LittleEndian.Uint16(ico[2:4])
	count := int(binary.LittleEndian.Uint16(ico[4:6]))
	if reserved != 0 || typ != 1 || count <= 0 {
		return nil, errors.New("invalid ico header")
	}
	if len(ico) < 6+count*16 {
		return nil, errors.New("ico directory truncated")
	}
	if targetPx <= 0 {
		targetPx = 16
	}
	bestIdx := -1
	bestWidth := 0
	for i := 0; i < count; i++ {
		base := 6 + i*16
		w := int(ico[base])
		if w == 0 {
			w = 256
		}
		size := int(binary.LittleEndian.Uint32(ico[base+8 : base+12]))
		off := int(binary.LittleEndian.Uint32(ico[base+12 : base+16]))
		if size <= 0 || off < 0 || off+size > len(ico) {
			continue
		}
		if bestIdx == -1 {
			bestIdx, bestWidth = i, w
			continue
		}
		bestGe := bestWidth >= targetPx
		curGe := w >= targetPx
		if curGe && (!bestGe || w < bestWidth) {
			bestIdx, bestWidth = i, w
		} else if !bestGe && !curGe && w > bestWidth {
			bestIdx, bestWidth = i, w
		}
	}
	if bestIdx == -1 {
		return nil, errors.New("no valid ico frame")
	}
	base := 6 + bestIdx*16
	size := int(binary.LittleEndian.Uint32(ico[base+8 : base+12]))
	off := int(binary.LittleEndian.Uint32(ico[base+12 : base+16]))
	return ico[off : off+size], nil
}

func loadTrayIconFromICO(ico []byte, targetPx int) (hIcon uintptr, owned bool) {
	if targetPx <= 0 {
		m, _, _ := procGetSystemMetrics.Call(smCxSmIcon)
		if int(m) > 0 {
			targetPx = int(m)
		} else {
			targetPx = 16
		}
	}
	frame, err := selectICOFrame(ico, targetPx)
	if err == nil && len(frame) > 0 {
		h, _, _ := procCreateIconFromResourceEx.Call(
			uintptr(unsafe.Pointer(&frame[0])),
			uintptr(len(frame)),
			1,          // fIcon = TRUE
			0x00030000, // dwVer
			uintptr(targetPx),
			uintptr(targetPx),
			0, // LR_DEFAULTCOLOR
		)
		if h != 0 {
			return h, true
		}
	}
	h, _, _ := procLoadIconW.Call(0, idiApplication)
	return h, false
}

func startSystemTray(cb trayCallbacks) (*trayController, error) {
	ctrl := &trayController{
		done: make(chan struct{}),
	}
	ready := make(chan error, 1)

	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		defer close(ctrl.done)

		hInstance, _, _ := procGetModuleHandleW.Call(0)
		classPtr, err := syscall.UTF16PtrFromString(trayClassName)
		if err != nil {
			ready <- err
			return
		}
		trayClassOnce.Do(func() {
			wc := wndClassExW{
				cbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
				lpfnWndProc:   trayWndProcPtr,
				hInstance:     hInstance,
				lpszClassName: classPtr,
			}
			_, _, _ = procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
		})

		titlePtr, _ := syscall.UTF16PtrFromString("StickyNoteTrayHost")
		hwnd, _, createErr := procCreateWindowExW.Call(
			0,
			uintptr(unsafe.Pointer(classPtr)),
			uintptr(unsafe.Pointer(titlePtr)),
			0,
			0, 0, 0, 0,
			0, 0, hInstance, 0,
		)
		if hwnd == 0 {
			ready <- createErr
			return
		}

		hIcon, ownsIcon := loadTrayIconFromICO(embeddedTrayIconICO, 0)
		tbMsgPtr, _ := syscall.UTF16PtrFromString("TaskbarCreated")
		tbMsg, _, _ := procRegisterWindowMessageW.Call(uintptr(unsafe.Pointer(tbMsgPtr)))

		rt := &trayRuntime{
			hwnd:              hwnd,
			hIcon:             hIcon,
			taskbarCreatedMsg: uint32(tbMsg),
			callbacks:         cb,
			ownsIcon:          ownsIcon,
		}
		trayRegistryMu.Lock()
		trayRegistry[hwnd] = rt
		trayRegistryMu.Unlock()

		if err := rt.addTrayIcon(); err != nil {
			trayRegistryMu.Lock()
			delete(trayRegistry, hwnd)
			trayRegistryMu.Unlock()
			if ownsIcon && hIcon != 0 {
				_, _, _ = procDestroyIcon.Call(hIcon)
			}
			_, _, _ = procDestroyWindow.Call(hwnd)
			ready <- err
			return
		}

		ctrl.hwnd.Store(hwnd)
		ready <- nil

		var msg winMsg
		for {
			ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
			if int32(ret) <= 0 {
				break
			}
			_, _, _ = procTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
			_, _, _ = procDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
		}

		trayRegistryMu.Lock()
		delete(trayRegistry, hwnd)
		trayRegistryMu.Unlock()
		rt.removeTrayIcon()
		if rt.ownsIcon && rt.hIcon != 0 {
			_, _, _ = procDestroyIcon.Call(rt.hIcon)
		}
		ctrl.hwnd.Store(0)
	}()

	if err := <-ready; err != nil {
		return nil, err
	}
	return ctrl, nil
}

func (r *trayRuntime) buildNID() notifyIconDataW {
	var nid notifyIconDataW
	nid.cbSize = uint32(unsafe.Sizeof(nid))
	nid.hWnd = r.hwnd
	nid.uID = 1
	nid.uFlags = nifMessage | nifIcon | nifTip
	nid.uCallbackMessage = wmTrayIcon
	nid.hIcon = r.hIcon
	if tip, err := syscall.UTF16FromString("Sticky note"); err == nil {
		copy(nid.szTip[:], tip)
	}
	return nid
}

func (r *trayRuntime) addTrayIcon() error {
	nid := r.buildNID()
	ok, _, err := procShellNotifyIconW.Call(nimAdd, uintptr(unsafe.Pointer(&nid)))
	if ok == 0 {
		return err
	}
	r.iconAdded = true
	return nil
}

func (r *trayRuntime) removeTrayIcon() {
	if !r.iconAdded {
		return
	}
	var nid notifyIconDataW
	nid.cbSize = uint32(unsafe.Sizeof(nid))
	nid.hWnd = r.hwnd
	nid.uID = 1
	_, _, _ = procShellNotifyIconW.Call(nimDelete, uintptr(unsafe.Pointer(&nid)))
	r.iconAdded = false
}

func (r *trayRuntime) showContextMenu() {
	hMenu, _, _ := procCreatePopupMenu.Call()
	if hMenu == 0 {
		return
	}
	defer procDestroyMenu.Call(hMenu)

	appendItem := func(flags uintptr, id uintptr, label string) {
		if ptr, err := syscall.UTF16PtrFromString(label); err == nil {
			_, _, _ = procAppendMenuW.Call(hMenu, flags, id, uintptr(unsafe.Pointer(ptr)))
		}
	}

	appendItem(mfString, cmdTrayOpen, "打开 Sticky note")
	_, _, _ = procSetMenuDefaultItem.Call(hMenu, cmdTrayOpen, 0)

	canSync := r.callbacks.canSync != nil && r.callbacks.canSync()
	if canSync {
		appendItem(mfString, cmdTraySync, "立即同步")
	} else {
		appendItem(mfString|mfGrayed, cmdTraySync, "立即同步（未登录）")
	}
	_, _, _ = procAppendMenuW.Call(hMenu, mfSeparator, 0, 0)
	appendItem(mfString, cmdTrayQuit, "退出 Sticky note")

	var pt winPoint
	_, _, _ = procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	_, _, _ = procSetForegroundWindow.Call(r.hwnd)
	cmd, _, _ := procTrackPopupMenu.Call(
		hMenu,
		tpmRightButton|tpmReturnCmd|tpmNonotify,
		uintptr(pt.x),
		uintptr(pt.y),
		0,
		r.hwnd,
		0,
	)
	_, _, _ = procPostMessageW.Call(r.hwnd, wmNull, 0, 0)

	switch cmd {
	case cmdTrayOpen:
		if r.callbacks.onOpen != nil {
			go r.callbacks.onOpen()
		}
	case cmdTraySync:
		if canSync && r.callbacks.onSync != nil {
			go r.callbacks.onSync()
		}
	case cmdTrayQuit:
		if r.callbacks.onQuit != nil {
			go r.callbacks.onQuit()
		}
	}
}

func trayWndProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	trayRegistryMu.RLock()
	rt := trayRegistry[hwnd]
	trayRegistryMu.RUnlock()

	if rt != nil && rt.taskbarCreatedMsg != 0 && msg == rt.taskbarCreatedMsg {
		if err := rt.addTrayIcon(); err != nil {
			log.Printf("[tray] re-add tray icon after Explorer restart failed: %v", err)
		}
		return 0
	}

	switch msg {
	case wmTrayIcon:
		if rt != nil {
			ev := uint32(lParam & 0xFFFF)
			switch ev {
			case wmLButtonUp, wmLButtonDblClk:
				if rt.callbacks.onOpen != nil {
					go rt.callbacks.onOpen()
				}
			case wmRButtonUp, wmContextMenu:
				rt.showContextMenu()
			}
		}
		return 0
	case wmQueryEndSession:
		if rt != nil && rt.callbacks.onSystemShutdown != nil {
			rt.callbacks.onSystemShutdown()
		}
		return 1
	case wmEndSession:
		if wParam != 0 && rt != nil && rt.callbacks.onQuit != nil {
			go rt.callbacks.onQuit()
		}
		return 0
	case wmClose:
		if rt != nil {
			rt.removeTrayIcon()
		}
		_, _, _ = procDestroyWindow.Call(hwnd)
		return 0
	case wmDestroy:
		_, _, _ = procPostQuitMessage.Call(0)
		return 0
	}
	ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
	return ret
}

var (
	enumMainWindowMu    sync.Mutex
	enumMainWindowState struct {
		pid         uint32
		excludeHWND uintptr
		target      uintptr
	}
)

var enumMainWindowCb = syscall.NewCallback(func(hwnd uintptr, _ uintptr) uintptr {
	if hwnd == enumMainWindowState.excludeHWND {
		return 1
	}
	var winPID uint32
	_, _, _ = procGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&winPID)))
	if winPID != enumMainWindowState.pid {
		return 1
	}
	vis, _, _ := procIsWindowVisible.Call(hwnd)
	if vis == 0 {
		return 1
	}
	var titleBuf [64]uint16
	n, _, _ := procGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&titleBuf[0])), uintptr(len(titleBuf)))
	if n == 0 {
		return 1
	}
	enumMainWindowState.target = hwnd
	return 0 // stop enumeration
})

// bringProcessMainWindowToFront 将当前进程的主窗口恢复并置顶（排除托盘隐藏宿主窗口）。
func bringProcessMainWindowToFront(excludeHWND uintptr) {
	enumMainWindowMu.Lock()
	enumMainWindowState.pid = windows.GetCurrentProcessId()
	enumMainWindowState.excludeHWND = excludeHWND
	enumMainWindowState.target = 0
	_, _, _ = procEnumWindows.Call(enumMainWindowCb, 0)
	target := enumMainWindowState.target
	enumMainWindowMu.Unlock()
	if target == 0 {
		return
	}
	iconic, _, _ := procIsIconic.Call(target)
	if iconic != 0 {
		_, _, _ = procShowWindow.Call(target, swRestore)
	} else {
		_, _, _ = procShowWindow.Call(target, swShow)
	}
	_, _, _ = procBringWindowToTop.Call(target)
	_, _, _ = procSetForegroundWindow.Call(target)
}

func allowAnyForegroundWindow() {
	_, _, _ = procAllowSetForegroundWindow.Call(asfwAny)
}
