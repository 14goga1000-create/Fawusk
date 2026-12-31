package main

import "testing"

func TestModalWindowOpenIncludesAllModals(t *testing.T) {
	handles := []struct {
		name string
		ptr  *uintptr
	}{
		{"f4", &f4Hwnd},
		{"settings", &cfgWindow},
		{"manager", &managerHwnd},
		{"update", &updWindow},
		{"packReview", &packReviewWindow},
		{"updateInstall", &updInstHwnd},
		{"peChoice", &peChoiceHwnd},
		{"whatsNew", &wsnHwnd},
		{"encryptedReport", &encDialogWindow},
	}
	oldProbe := modalIsWindow
	defer func() { modalIsWindow = oldProbe }()
	saved := make([]uintptr, len(handles))
	for i, h := range handles {
		saved[i] = *h.ptr
		*h.ptr = 0
	}
	defer func() {
		for i, h := range handles {
			*h.ptr = saved[i]
		}
	}()
	var target uintptr
	modalIsWindow = func(h uintptr) bool { return h != 0 && h == target }
	if modalWindowOpen() {
		t.Fatal("modalWindowOpen reported a modal with all handles zero")
	}
	for i, h := range handles {
		target = uintptr(0x1000 + i)
		*h.ptr = target
		if !modalWindowOpen() {
			t.Fatalf("modalWindowOpen missed %s handle", h.name)
		}
		*h.ptr = 0
	}
}

func TestEncryptedReportDialogDestroyResetsState(t *testing.T) {
	oldWindow, oldControls := encDialogWindow, encDialogControls
	defer func() {
		encDialogWindow = oldWindow
		encDialogControls = oldControls
	}()
	encDialogWindow = 0x777
	encDialogControls = map[int]uintptr{encEditPass: 1}
	if got := encDialogProc(0x777, 2, 0, 0); got != 0 {
		t.Fatalf("WM_DESTROY returned %d", got)
	}
	if encDialogWindow != 0 {
		t.Fatalf("encDialogWindow not reset: %#x", encDialogWindow)
	}
	if encDialogControls != nil {
		t.Fatal("encDialogControls not reset")
	}
}

func TestModalWindowDestroyResetsHandles(t *testing.T) {
	oldUpd := updWindow
	defer func() { updWindow = oldUpd }()
	updWindow = 0x123
	if got := updProc(0x123, 2, 0, 0); got != 0 {
		t.Fatalf("updProc WM_DESTROY returned %d", got)
	}
	if updWindow != 0 {
		t.Fatalf("updWindow not reset: %#x", updWindow)
	}

	oldReview, oldControls := packReviewWindow, packReviewControls
	defer func() {
		packReviewWindow = oldReview
		packReviewControls = oldControls
	}()
	packReviewWindow = 0x456
	packReviewControls = map[int]uintptr{packReviewSave: 1}
	if got := reviewProc(0x456, 2, 0, 0); got != 0 {
		t.Fatalf("reviewProc WM_DESTROY returned %d", got)
	}
	if packReviewWindow != 0 || packReviewControls != nil {
		t.Fatalf("pack review state not reset: %#x %v", packReviewWindow, packReviewControls)
	}
}

func TestFinishModalLoopQuitAndError(t *testing.T) {
	oldAlive, oldDestroy, oldQuit := modalIsWindow, modalDestroyWindow, modalPostQuitMessage
	defer func() {
		modalIsWindow = oldAlive
		modalDestroyWindow = oldDestroy
		modalPostQuitMessage = oldQuit
	}()
	alive := true
	var destroyed, quits []uintptr
	modalIsWindow = func(h uintptr) bool { return alive && h != 0 }
	modalDestroyWindow = func(h uintptr) {
		destroyed = append(destroyed, h)
		alive = false
	}
	modalPostQuitMessage = func(code uintptr) { quits = append(quits, code) }

	finishModalLoop(0, 7, 0x100)
	if len(destroyed) != 1 || destroyed[0] != 0x100 {
		t.Fatalf("WM_QUIT did not destroy modal window: %v", destroyed)
	}
	if len(quits) != 1 || quits[0] != 7 {
		t.Fatalf("WM_QUIT did not re-post exit code: %v", quits)
	}

	destroyed, quits, alive = nil, nil, false
	finishModalLoop(0, 9, 0x200)
	if len(destroyed) != 0 {
		t.Fatalf("destroyed already-dead window: %v", destroyed)
	}
	if len(quits) != 1 || quits[0] != 9 {
		t.Fatalf("WM_QUIT without window did not re-post: %v", quits)
	}

	destroyed, quits, alive = nil, nil, true
	finishModalLoop(-1, 0, 0x300)
	if len(destroyed) != 1 || destroyed[0] != 0x300 {
		t.Fatalf("GetMessage error did not destroy window: %v", destroyed)
	}
	if len(quits) != 0 {
		t.Fatalf("GetMessage error must not post WM_QUIT: %v", quits)
	}

	destroyed, quits = nil, nil
	finishModalLoop(1, 0, 0x400)
	if len(destroyed) != 0 || len(quits) != 0 {
		t.Fatalf("positive result must be no-op: %v %v", destroyed, quits)
	}
}

func TestDropFileCountClamp(t *testing.T) {
	cases := []struct {
		raw  uintptr
		want int
	}{
		{0, 0},
		{1, 1},
		{maxDroppedFiles, maxDroppedFiles},
		{maxDroppedFiles + 1, maxDroppedFiles},
		{0xFFFFFFFF, 0},
		{^uintptr(0), 0},
	}
	for _, c := range cases {
		if got := clampDroppedFileCount(c.raw); got != c.want {
			t.Errorf("clampDroppedFileCount(%#x) = %d, want %d", c.raw, got, c.want)
		}
	}
}

func TestWMUpdateDeferredWhileEncryptedDialogOpen(t *testing.T) {
	handles := []*uintptr{&f4Hwnd, &cfgWindow, &managerHwnd, &updWindow, &packReviewWindow, &updInstHwnd, &peChoiceHwnd, &wsnHwnd, &encDialogWindow}
	savedHandles := make([]uintptr, len(handles))
	for i, p := range handles {
		savedHandles[i] = *p
		*p = 0
	}
	oldProbe := modalIsWindow
	oldProgress, oldUpdates := pendingProgress, statusUpdates
	defer func() {
		for i, p := range handles {
			*p = savedHandles[i]
		}
		modalIsWindow = oldProbe
		pendingProgress, statusUpdates = oldProgress, oldUpdates
	}()
	pendingProgress = &uiUpdate{percent: 50, text: "keep me"}
	statusUpdates = []uiUpdate{{done: true}}
	encDialogWindow = 0x222
	modalIsWindow = func(h uintptr) bool { return h != 0 && h == encDialogWindow }
	if got := wndProc(0, wmUpdate, 0, 0); got != 0 {
		t.Fatalf("wmUpdate returned %d", got)
	}
	if pendingProgress == nil || pendingProgress.text != "keep me" {
		t.Fatal("pending progress was consumed while modal dialog was open")
	}
	if len(statusUpdates) != 1 {
		t.Fatalf("status updates were consumed while modal dialog was open: %d", len(statusUpdates))
	}
}
