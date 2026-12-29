//go:build windows

package main

import (
	"testing"
	"time"
	"unsafe"
)

func TestNotifyIconDataWStructSize(t *testing.T) {
	// Win64 NOTIFYICONDATAW (Vista+) 必须严格为 976 字节，否则 Shell_NotifyIconW 拒收。
	if unsafe.Sizeof(uintptr(0)) == 8 {
		if got := unsafe.Sizeof(notifyIconDataW{}); got != 976 {
			t.Fatalf("notifyIconDataW size = %d, want 976", got)
		}
		if got := unsafe.Sizeof(wndClassExW{}); got != 80 {
			t.Fatalf("wndClassExW size = %d, want 80", got)
		}
		if got := unsafe.Sizeof(winMsg{}); got != 48 {
			t.Fatalf("winMsg size = %d, want 48", got)
		}
	}
}

func TestEmbeddedTrayIconLoadable(t *testing.T) {
	if len(embeddedTrayIconICO) < 22 {
		t.Fatalf("embedded icon.ico too small: %d", len(embeddedTrayIconICO))
	}
	for _, px := range []int{16, 24, 32} {
		h, owned := loadTrayIconFromICO(embeddedTrayIconICO, px)
		if h == 0 {
			t.Fatalf("loadTrayIconFromICO(%d) returned 0", px)
		}
		if !owned {
			t.Fatalf("loadTrayIconFromICO(%d) fell back to generic system icon instead of embedded app icon", px)
		}
		_, _, _ = procDestroyIcon.Call(h)
	}
}

func TestSingleInstanceWakeSignal(t *testing.T) {
	marker := t.TempDir()
	woken := make(chan struct{}, 2)
	stop := startSingleInstanceWakeListener(marker, func() {
		woken <- struct{}{}
	})
	defer stop()

	signalExistingInstance(marker)

	select {
	case <-woken:
		// ok
	case <-time.After(2 * time.Second):
		t.Fatal("single-instance wake listener did not receive wake signal within 2s")
	}
}
