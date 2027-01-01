package main

import "testing"

func TestV13NativeModalDepthTrackedByModalWindowOpen(t *testing.T) {
	oldWindow := modalIsWindow
	oldDepth := nativeModalDepth.Swap(0)
	oldMain := mainWindow
	defer func() {
		modalIsWindow = oldWindow
		nativeModalDepth.Store(oldDepth)
		mainWindow = oldMain
	}()
	modalIsWindow = func(uintptr) bool { return false }
	mainWindow = 0
	if modalWindowOpen() {
		t.Fatal("modal open before native dialog")
	}
	end1 := beginNativeModal()
	if !modalWindowOpen() {
		t.Fatal("native modal not tracked")
	}
	end2 := beginNativeModal()
	end1()
	if !modalWindowOpen() {
		t.Fatal("outer native modal lost after inner closed")
	}
	end2()
	if modalWindowOpen() {
		t.Fatal("modal still open after native dialogs closed")
	}
	end2()
	if nativeModalDepth.Load() != 0 {
		t.Fatalf("native depth leaked: %d", nativeModalDepth.Load())
	}
}

func TestV13DeferredStartupModalsResume(t *testing.T) {
	oldWindow := modalIsWindow
	oldPost := modalPostMessage
	oldMain := mainWindow
	oldEnc := encDialogWindow
	defer func() {
		modalIsWindow = oldWindow
		modalPostMessage = oldPost
		mainWindow = oldMain
		encDialogWindow = oldEnc
	}()
	modalIsWindow = func(uintptr) bool { return true }
	mainWindow = 1
	encDialogWindow = 0x1234
	wndProc(0, wmWhatsNew, 0, 0)
	wndProc(0, wmWeakOffer, 0, 0)
	wndProc(0, wmStartUpdateInstall, 0, 0)
	deferredUiMu.Lock()
	if !deferredWhatsNew || !deferredWeakOffer {
		deferredUiMu.Unlock()
		t.Fatal("startup modal messages were not deferred while modal open")
	}
	deferredUiMu.Unlock()
	pendingUpdateMu.Lock()
	oldHasPending := hasPending
	hasPending = false
	pendingUpdateMu.Unlock()
	mu.Lock()
	oldProgress := pendingProgress
	oldStatus := statusUpdates
	pendingProgress = nil
	statusUpdates = nil
	mu.Unlock()
	updPendingMu.Lock()
	oldUpdPending := updPendingOK
	updPendingOK = true
	updPendingMu.Unlock()
	defer func() {
		pendingUpdateMu.Lock()
		hasPending = oldHasPending
		pendingUpdateMu.Unlock()
		mu.Lock()
		pendingProgress = oldProgress
		statusUpdates = oldStatus
		mu.Unlock()
		updPendingMu.Lock()
		updPendingOK = oldUpdPending
		updPendingMu.Unlock()
	}()
	encDialogWindow = 0
	modalIsWindow = func(uintptr) bool { return false }
	var posted []uint32
	modalPostMessage = func(msg uint32) { posted = append(posted, msg) }
	resumePendingUpdates()
	want := map[uint32]bool{wmWhatsNew: false, wmWeakOffer: false, wmStartUpdateInstall: false}
	for _, msg := range posted {
		if _, ok := want[msg]; ok {
			want[msg] = true
		}
	}
	for msg, seen := range want {
		if !seen {
			t.Fatalf("deferred message %#x not re-posted: %#x", msg, posted)
		}
	}
	deferredUiMu.Lock()
	if deferredWhatsNew || deferredWeakOffer {
		deferredUiMu.Unlock()
		t.Fatal("deferred flags not cleared after resume")
	}
	deferredUiMu.Unlock()
}
