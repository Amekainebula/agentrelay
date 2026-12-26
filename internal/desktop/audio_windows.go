//go:build windows

package desktop

import (
	"errors"
	"fmt"
	"os"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

var (
	modMMDevAPI = syscall.NewLazyDLL("mmdevapi.dll")

	procCoTaskMemFree              = modOle32.NewProc("CoTaskMemFree")
	procActivateAudioInterfaceAsnc = modMMDevAPI.NewProc("ActivateAudioInterfaceAsync")
)

var (
	clsidMMDeviceEnumerator = comGUID{0xBCDE0395, 0xE52F, 0x467C, [8]byte{0x8E, 0x3D, 0xC4, 0x57, 0x92, 0x91, 0x69, 0x2E}}
	iidIMMDeviceEnumerator  = comGUID{0xA95664D2, 0x9614, 0x4F35, [8]byte{0xA7, 0x46, 0xDE, 0x8D, 0xB6, 0x36, 0x17, 0xE6}}
	iidIAudioClient         = comGUID{0x1CB9AD4C, 0xDBFA, 0x4C32, [8]byte{0xB1, 0x78, 0xC2, 0xF5, 0x68, 0xA7, 0x03, 0xB2}}
	iidIAudioCaptureClient  = comGUID{0xC8ADBD64, 0xE71E, 0x48A0, [8]byte{0xA4, 0xDE, 0x18, 0x5C, 0x39, 0x5C, 0xD3, 0x17}}
	iidIAudioEndpointVolume = comGUID{0x5CDF2C82, 0x841E, 0x4546, [8]byte{0x97, 0x22, 0x0C, 0xF7, 0x40, 0x78, 0x22, 0x9A}}
	iidIUnknown             = comGUID{0x00000000, 0x0000, 0x0000, [8]byte{0xC0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46}}
	iidIAgileObject         = comGUID{0x94EA2B94, 0xE9CC, 0x49E0, [8]byte{0xC0, 0xFF, 0xEE, 0x64, 0xCA, 0x8F, 0x5B, 0x90}}
	iidActivateHandler      = comGUID{0x41D949AB, 0x9862, 0x444A, [8]byte{0x80, 0xF6, 0xC2, 0x61, 0x33, 0x4D, 0xA5, 0xEB}}
	ksSubtypeIEEEFloat      = comGUID{0x00000003, 0x0000, 0x0010, [8]byte{0x80, 0x00, 0x00, 0xAA, 0x00, 0x38, 0x9B, 0x71}}
)

const (
	clsctxAll           = 23
	eRender             = 0
	eConsole            = 0
	sOK                 = 0
	sFalse              = 1
	eNoInterface        = 0x80004002

	audclntShareModeShared           = 0
	audclntStreamFlagsLoopback       = 0x00020000
	audclntStreamFlagsAutoConvertPCM = 0x80000000
	audclntStreamFlagsSrcDefaultQual = 0x08000000
	audclntBufferFlagsSilent         = 0x2

	waveFormatPCM        = 1
	waveFormatIEEEFloat  = 3
	waveFormatExtensible = 0xFFFE

	vtBlob                                  = 65
	audioClientActivationTypeProcessLoopbk  = 1
	processLoopbackModeExcludeTargetProcTre = 1

	// Cap buffered audio to ~350ms so network hiccups never accumulate stale audio lag.
	maxAudioBufferBytes = AudioSampleRate * AudioBytesPerFrame * 350 / 1000
	// Minimum chunk size to emit immediately when ready (~40ms = 3840 bytes at 24kHz stereo PCM16).
	targetAudioChunkBytes = AudioSampleRate * AudioBytesPerFrame * 40 / 1000
)

type waveFormatEx struct {
	WFormatTag      uint16
	NChannels       uint16
	NSamplesPerSec  uint32
	NAvgBytesPerSec uint32
	NBlockAlign     uint16
	WBitsPerSample  uint16
	CbSize          uint16
}

type waveFormatExtensibleStruct struct {
	Format              waveFormatEx
	WValidBitsPerSample uint16
	DwChannelMask       uint32
	SubFormat           comGUID
}

type audioClientActivationParams struct {
	ActivationType      uint32
	TargetProcessId     uint32
	ProcessLoopbackMode uint32
}

type propVariantBlob struct {
	vt         uint16
	wReserved1 uint16
	wReserved2 uint16
	wReserved3 uint16
	cbSize     uint32
	_          uint32
	pBlobData  uintptr
}

// comCall invokes COM vtable method index idx on COM object ptr.
func comCall(ptr uintptr, idx int, args ...uintptr) uintptr {
	fn := comVtbl(ptr, uintptr(idx))
	all := make([]uintptr, 0, len(args)+1)
	all = append(all, ptr)
	all = append(all, args...)
	r, _, _ := syscall.SyscallN(fn, all...)
	return r
}

func readMem(dst unsafe.Pointer, src uintptr, n uintptr) {
	if n > 0 && src != 0 {
		_, _, _ = procRtlMoveMemory.Call(uintptr(dst), src, n)
	}
}

func writePtr(dst uintptr, val uintptr) {
	if dst != 0 {
		_, _, _ = procRtlMoveMemory.Call(dst, uintptr(unsafe.Pointer(&val)), unsafe.Sizeof(val))
	}
}

func hrFailed(hr uintptr) bool {
	return int32(hr) < 0
}

// COM completion handler for ActivateAudioInterfaceAsync.
type activateHandlerVtbl struct {
	QueryInterface    uintptr
	AddRef            uintptr
	Release           uintptr
	ActivateCompleted uintptr
}

type activateHandlerObj struct {
	vtbl *activateHandlerVtbl
	id   uintptr
}

var (
	actHandlerMu   sync.Mutex
	actHandlerSeq  uintptr
	actHandlers    = map[uintptr]*activateWaiter{}
	actHandlerVtbl = activateHandlerVtbl{
		QueryInterface:    syscall.NewCallback(actQueryInterface),
		AddRef:            syscall.NewCallback(actAddRef),
		Release:           syscall.NewCallback(actRelease),
		ActivateCompleted: syscall.NewCallback(actCompleted),
	}
)

type activateWaiter struct {
	refCount atomic.Int32
	done     chan activateResult
	once     sync.Once
}

type activateResult struct {
	hr     int32
	client uintptr
}

func actQueryInterface(this, riid, ppv uintptr) uintptr {
	if ppv == 0 || riid == 0 {
		return eNoInterface
	}
	var g comGUID
	readMem(unsafe.Pointer(&g), riid, unsafe.Sizeof(g))
	if g == iidIUnknown || g == iidIAgileObject || g == iidActivateHandler {
		writePtr(ppv, this)
		actAddRef(this)
		return sOK
	}
	writePtr(ppv, 0)
	return eNoInterface
}

func actAddRef(this uintptr) uintptr {
	var obj activateHandlerObj
	readMem(unsafe.Pointer(&obj), this, unsafe.Sizeof(obj))
	actHandlerMu.Lock()
	w := actHandlers[obj.id]
	actHandlerMu.Unlock()
	if w == nil {
		return 1
	}
	return uintptr(w.refCount.Add(1))
}

func actRelease(this uintptr) uintptr {
	var obj activateHandlerObj
	readMem(unsafe.Pointer(&obj), this, unsafe.Sizeof(obj))
	actHandlerMu.Lock()
	w := actHandlers[obj.id]
	actHandlerMu.Unlock()
	if w == nil {
		return 0
	}
	return uintptr(w.refCount.Add(-1))
}

func actCompleted(this, asyncOp uintptr) uintptr {
	var obj activateHandlerObj
	readMem(unsafe.Pointer(&obj), this, unsafe.Sizeof(obj))
	actHandlerMu.Lock()
	w := actHandlers[obj.id]
	actHandlerMu.Unlock()
	if w == nil {
		return sOK
	}
	var actHR int32 = -1
	var iface uintptr
	if asyncOp != 0 {
		hr := comCall(asyncOp, 3, uintptr(unsafe.Pointer(&actHR)), uintptr(unsafe.Pointer(&iface)))
		if hrFailed(hr) {
			actHR = int32(hr)
		}
	}
	w.once.Do(func() {
		w.done <- activateResult{hr: actHR, client: iface}
	})
	return sOK
}

// activateProcessLoopbackClient tries Windows 10 (20348+) / Windows 11 process-tree exclude loopback,
// which captures all system audio upstream of the hardware speaker mute switch.
func activateProcessLoopbackClient() (uintptr, error) {
	if procActivateAudioInterfaceAsnc.Find() != nil {
		return 0, errors.New("ActivateAudioInterfaceAsync unavailable")
	}
	devPath, err := syscall.UTF16PtrFromString("VAD\\Process_Loopback")
	if err != nil {
		return 0, err
	}
	params := audioClientActivationParams{
		ActivationType:      audioClientActivationTypeProcessLoopbk,
		TargetProcessId:     uint32(os.Getpid()),
		ProcessLoopbackMode: processLoopbackModeExcludeTargetProcTre,
	}
	pv := propVariantBlob{
		vt:        vtBlob,
		cbSize:    uint32(unsafe.Sizeof(params)),
		pBlobData: uintptr(unsafe.Pointer(&params)),
	}

	w := &activateWaiter{done: make(chan activateResult, 1)}
	w.refCount.Store(1)
	actHandlerMu.Lock()
	actHandlerSeq++
	id := actHandlerSeq
	actHandlers[id] = w
	actHandlerMu.Unlock()

	obj := &activateHandlerObj{vtbl: &actHandlerVtbl, id: id}
	defer func() {
		// Wait briefly for Windows COM thread pool to drop its handler ref before unregistering.
		actHandlerMu.Lock()
		delete(actHandlers, id)
		actHandlerMu.Unlock()
		runtime.KeepAlive(obj)
		runtime.KeepAlive(params)
		runtime.KeepAlive(pv)
	}()

	var asyncOp uintptr
	hr, _, _ := procActivateAudioInterfaceAsnc.Call(
		uintptr(unsafe.Pointer(devPath)),
		uintptr(unsafe.Pointer(&iidIAudioClient)),
		uintptr(unsafe.Pointer(&pv)),
		uintptr(unsafe.Pointer(obj)),
		uintptr(unsafe.Pointer(&asyncOp)),
	)
	if hrFailed(hr) {
		return 0, fmt.Errorf("ActivateAudioInterfaceAsync failed: 0x%08x", uint32(hr))
	}
	defer comRelease(asyncOp)

	select {
	case res := <-w.done:
		if res.hr < 0 || res.client == 0 {
			return 0, fmt.Errorf("process loopback activation failed: 0x%08x", uint32(res.hr))
		}
		return res.client, nil
	case <-time.After(3 * time.Second):
		return 0, errors.New("process loopback activation timed out")
	}
}

// activateDefaultDeviceLoopback opens standard WASAPI loopback on the default playback device.
func activateDefaultDeviceLoopback() (uintptr, error) {
	var enumerator uintptr
	hr, _, _ := procCoCreateInstance.Call(
		uintptr(unsafe.Pointer(&clsidMMDeviceEnumerator)),
		0,
		clsctxAll,
		uintptr(unsafe.Pointer(&iidIMMDeviceEnumerator)),
		uintptr(unsafe.Pointer(&enumerator)),
	)
	if hrFailed(hr) || enumerator == 0 {
		return 0, fmt.Errorf("CoCreateInstance(MMDeviceEnumerator) failed: 0x%08x", uint32(hr))
	}
	defer comRelease(enumerator)

	var dev uintptr
	hr = comCall(enumerator, 4, eRender, eConsole, uintptr(unsafe.Pointer(&dev)))
	if hrFailed(hr) || dev == 0 {
		return 0, fmt.Errorf("GetDefaultAudioEndpoint failed: 0x%08x", uint32(hr))
	}
	defer comRelease(dev)

	var client uintptr
	hr = comCall(dev, 3, uintptr(unsafe.Pointer(&iidIAudioClient)), clsctxAll, 0, uintptr(unsafe.Pointer(&client)))
	if hrFailed(hr) || client == 0 {
		return 0, fmt.Errorf("IMMDevice.Activate(IAudioClient) failed: 0x%08x", uint32(hr))
	}
	return client, nil
}

// setDefaultEndpointMute sets or restores mute on the default render audio endpoint.
// Must be called on a COM-initialized thread.
func getSetDefaultEndpointMute(wantMute bool) (prevMuted bool, err error) {
	var enumerator uintptr
	hr, _, _ := procCoCreateInstance.Call(
		uintptr(unsafe.Pointer(&clsidMMDeviceEnumerator)),
		0,
		clsctxAll,
		uintptr(unsafe.Pointer(&iidIMMDeviceEnumerator)),
		uintptr(unsafe.Pointer(&enumerator)),
	)
	if hrFailed(hr) || enumerator == 0 {
		return false, fmt.Errorf("MMDeviceEnumerator failed: 0x%08x", uint32(hr))
	}
	defer comRelease(enumerator)

	var dev uintptr
	hr = comCall(enumerator, 4, eRender, eConsole, uintptr(unsafe.Pointer(&dev)))
	if hrFailed(hr) || dev == 0 {
		return false, fmt.Errorf("GetDefaultAudioEndpoint failed: 0x%08x", uint32(hr))
	}
	defer comRelease(dev)

	var epVol uintptr
	hr = comCall(dev, 3, uintptr(unsafe.Pointer(&iidIAudioEndpointVolume)), clsctxAll, 0, uintptr(unsafe.Pointer(&epVol)))
	if hrFailed(hr) || epVol == 0 {
		return false, fmt.Errorf("Activate(IAudioEndpointVolume) failed: 0x%08x", uint32(hr))
	}
	defer comRelease(epVol)

	var cur int32
	if hr := comCall(epVol, 15, uintptr(unsafe.Pointer(&cur))); !hrFailed(hr) {
		prevMuted = cur != 0
	}
	val := uintptr(0)
	if wantMute {
		val = 1
	}
	if hr := comCall(epVol, 14, val, 0); hrFailed(hr) {
		return prevMuted, fmt.Errorf("SetMute failed: 0x%08x", uint32(hr))
	}
	return prevMuted, nil
}

type winAudioEngine struct {
	mu           sync.Mutex
	running      bool
	stopCh       chan struct{}
	doneCh       chan struct{}
	startErr     error
	mode         string // "process" | "device"
	wantMute     bool
	mutedByUs    bool
	origMuted    bool
	buf          []byte
	seq          uint64
	notifyCh     chan struct{}
	lastPullAt   time.Time
	fatalErr     error
}

var audioEng = &winAudioEngine{
	notifyCh: make(chan struct{}, 1),
}

func (e *winAudioEngine) signalData() {
	select {
	case e.notifyCh <- struct{}{}:
	default:
	}
}

func (e *winAudioEngine) ensureStarted(muteHost bool) error {
	e.mu.Lock()
	e.lastPullAt = time.Now()
	e.wantMute = muteHost
	if e.running {
		err := e.fatalErr
		e.mu.Unlock()
		return err
	}
	stopCh := make(chan struct{})
	doneCh := make(chan struct{})
	readyCh := make(chan error, 1)
	e.stopCh = stopCh
	e.doneCh = doneCh
	e.running = true
	e.fatalErr = nil
	e.buf = e.buf[:0]
	e.mu.Unlock()

	go e.runLoop(stopCh, doneCh, readyCh)

	if err := <-readyCh; err != nil {
		e.mu.Lock()
		e.running = false
		e.fatalErr = err
		e.mu.Unlock()
		return err
	}
	return nil
}

func (e *winAudioEngine) stop() {
	e.mu.Lock()
	if !e.running {
		e.mu.Unlock()
		return
	}
	stopCh := e.stopCh
	doneCh := e.doneCh
	e.running = false
	e.wantMute = false
	e.buf = e.buf[:0]
	e.mu.Unlock()

	close(stopCh)
	<-doneCh
}

func (e *winAudioEngine) syncMuteOnCOMThread() {
	e.mu.Lock()
	want := e.wantMute
	mutedByUs := e.mutedByUs
	orig := e.origMuted
	e.mu.Unlock()

	if want && !mutedByUs {
		prev, err := getSetDefaultEndpointMute(true)
		if err == nil {
			e.mu.Lock()
			e.origMuted = prev
			e.mutedByUs = true
			e.mu.Unlock()
		}
	} else if !want && mutedByUs {
		_, _ = getSetDefaultEndpointMute(orig)
		e.mu.Lock()
		e.mutedByUs = false
		e.mu.Unlock()
	}
}

func (e *winAudioEngine) restoreMuteOnCOMThread() {
	e.mu.Lock()
	mutedByUs := e.mutedByUs
	orig := e.origMuted
	e.mutedByUs = false
	e.mu.Unlock()
	if mutedByUs {
		_, _ = getSetDefaultEndpointMute(orig)
	}
}

func (e *winAudioEngine) runLoop(stopCh chan struct{}, doneCh chan struct{}, readyCh chan error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(doneCh)

	hr, _, _ := procCoInitializeEx.Call(0, coinitMultithreaded)
	if !hrFailed(hr) {
		defer procCoUninitialize.Call()
	}
	defer e.restoreMuteOnCOMThread()

	var client uintptr
	var captureClient uintptr
	var mode string
	var srcRate = AudioSampleRate
	var srcCh = AudioChannels
	var srcFloat = false
	var blockAlign = AudioBytesPerFrame

	// 1. Try Process Loopback (Windows 10 20348+ / Windows 11) — captures audio upstream of speaker mute!
	if procClient, err := activateProcessLoopbackClient(); err == nil {
		desired := waveFormatEx{
			WFormatTag:      waveFormatPCM,
			NChannels:       AudioChannels,
			NSamplesPerSec:  AudioSampleRate,
			WBitsPerSample:  16,
			NBlockAlign:     AudioBytesPerFrame,
			NAvgBytesPerSec: AudioSampleRate * AudioBytesPerFrame,
			CbSize:          0,
		}
		flags := uintptr(audclntStreamFlagsLoopback | audclntStreamFlagsAutoConvertPCM | audclntStreamFlagsSrcDefaultQual)
		initHR := comCall(procClient, 3,
			audclntShareModeShared,
			flags,
			400000, // 40ms in 100-ns units
			0,
			uintptr(unsafe.Pointer(&desired)),
			0,
		)
		if !hrFailed(initHR) {
			var capPtr uintptr
			svcHR := comCall(procClient, 14, uintptr(unsafe.Pointer(&iidIAudioCaptureClient)), uintptr(unsafe.Pointer(&capPtr)))
			if !hrFailed(svcHR) && capPtr != 0 {
				client = procClient
				captureClient = capPtr
				mode = "process"
				srcRate = AudioSampleRate
				srcCh = AudioChannels
				srcFloat = false
				blockAlign = AudioBytesPerFrame
			} else {
				comRelease(procClient)
			}
		} else {
			comRelease(procClient)
		}
	}

	// 2. Fallback to standard WASAPI device loopback on default playback endpoint.
	if client == 0 {
		devClient, err := activateDefaultDeviceLoopback()
		if err != nil {
			readyCh <- fmt.Errorf("无法打开系统音频采集: %w", err)
			return
		}
		var wfPtr uintptr
		if hr := comCall(devClient, 8, uintptr(unsafe.Pointer(&wfPtr))); hrFailed(hr) || wfPtr == 0 {
			comRelease(devClient)
			readyCh <- fmt.Errorf("GetMixFormat 失败: 0x%08x", uint32(hr))
			return
		}
		var wf waveFormatEx
		readMem(unsafe.Pointer(&wf), wfPtr, unsafe.Sizeof(wf))
		srcRate = int(wf.NSamplesPerSec)
		srcCh = int(wf.NChannels)
		blockAlign = int(wf.NBlockAlign)
		if wf.WFormatTag == waveFormatIEEEFloat {
			srcFloat = true
		} else if wf.WFormatTag == waveFormatExtensible && wf.CbSize >= 22 {
			var wfe waveFormatExtensibleStruct
			readMem(unsafe.Pointer(&wfe), wfPtr, unsafe.Sizeof(wfe))
			srcFloat = wfe.SubFormat == ksSubtypeIEEEFloat
		}
		initHR := comCall(devClient, 3,
			audclntShareModeShared,
			audclntStreamFlagsLoopback,
			400000,
			0,
			wfPtr,
			0,
		)
		procCoTaskMemFree.Call(wfPtr)
		if hrFailed(initHR) {
			comRelease(devClient)
			readyCh <- fmt.Errorf("WASAPI Loopback 初始化失败: 0x%08x", uint32(initHR))
			return
		}
		var capPtr uintptr
		svcHR := comCall(devClient, 14, uintptr(unsafe.Pointer(&iidIAudioCaptureClient)), uintptr(unsafe.Pointer(&capPtr)))
		if hrFailed(svcHR) || capPtr == 0 {
			comRelease(devClient)
			readyCh <- fmt.Errorf("获取 IAudioCaptureClient 失败: 0x%08x", uint32(svcHR))
			return
		}
		client = devClient
		captureClient = capPtr
		mode = "device"
	}

	defer comRelease(captureClient)
	defer comRelease(client)

	if hr := comCall(client, 10); hrFailed(hr) {
		readyCh <- fmt.Errorf("启动音频采集失败: 0x%08x", uint32(hr))
		return
	}
	defer comCall(client, 11)

	e.mu.Lock()
	e.mode = mode
	e.mu.Unlock()
	e.syncMuteOnCOMThread()
	readyCh <- nil

	ticker := time.NewTicker(12 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-stopCh:
			return
		case <-ticker.C:
		}

		e.syncMuteOnCOMThread()

		// Auto-stop if no controller pulled audio for 6 seconds (safety guard against stuck mute!).
		e.mu.Lock()
		idleTooLong := !e.lastPullAt.IsZero() && time.Since(e.lastPullAt) > 6*time.Second
		e.mu.Unlock()
		if idleTooLong {
			e.mu.Lock()
			e.running = false
			e.buf = e.buf[:0]
			e.mu.Unlock()
			return
		}

		for {
			var packetFrames uint32
			if hr := comCall(captureClient, 5, uintptr(unsafe.Pointer(&packetFrames))); hrFailed(hr) || packetFrames == 0 {
				break
			}
			var dataPtr uintptr
			var numFrames uint32
			var flags uint32
			hr := comCall(captureClient, 3,
				uintptr(unsafe.Pointer(&dataPtr)),
				uintptr(unsafe.Pointer(&numFrames)),
				uintptr(unsafe.Pointer(&flags)),
				0,
				0,
			)
			if hrFailed(hr) || numFrames == 0 {
				break
			}

			var pcm []byte
			silent := (flags & audclntBufferFlagsSilent) != 0
			if !silent && dataPtr != 0 && blockAlign > 0 {
				byteLen := int(numFrames) * blockAlign
				raw := make([]byte, byteLen)
				readMem(unsafe.Pointer(&raw[0]), dataPtr, uintptr(byteLen))
				if mode == "process" && srcRate == AudioSampleRate && srcCh == AudioChannels && !srcFloat {
					if !isPCM16Silent(raw) {
						pcm = raw
					} else {
						silent = true
					}
				} else {
					pcm, silent = convertAndResampleToPCM16(raw, int(numFrames), srcRate, srcCh, srcFloat)
				}
			}
			comCall(captureClient, 4, uintptr(numFrames))

			if !silent && len(pcm) > 0 {
				e.mu.Lock()
				e.buf = append(e.buf, pcm...)
				if len(e.buf) > maxAudioBufferBytes {
					// Drop oldest frames to stay low-latency.
					excess := len(e.buf) - maxAudioBufferBytes
					// Keep 4-byte stereo frame alignment.
					excess -= excess % AudioBytesPerFrame
					e.buf = append(e.buf[:0], e.buf[excess:]...)
				}
				e.mu.Unlock()
				e.signalData()
			}
		}
	}
}

func pullAudioChunkImpl(muteHost bool, maxBytes int, waitDur time.Duration) (AudioChunk, error) {
	if err := audioEng.ensureStarted(muteHost); err != nil {
		return AudioChunk{}, err
	}
	if maxBytes <= 0 || maxBytes > 64<<10 {
		maxBytes = 24 << 10
	}
	maxBytes -= maxBytes % AudioBytesPerFrame
	if maxBytes < AudioBytesPerFrame {
		maxBytes = AudioBytesPerFrame
	}
	if waitDur <= 0 {
		waitDur = 45 * time.Millisecond
	}

	deadline := time.Now().Add(waitDur)
	for {
		audioEng.mu.Lock()
		audioEng.lastPullAt = time.Now()
		audioEng.wantMute = muteHost
		avail := len(audioEng.buf)
		mode := audioEng.mode
		muted := audioEng.mutedByUs
		if avail >= targetAudioChunkBytes || (avail > 0 && time.Now().After(deadline)) {
			n := avail
			if n > maxBytes {
				n = maxBytes
			}
			n -= n % AudioBytesPerFrame
			data := make([]byte, n)
			copy(data, audioEng.buf[:n])
			audioEng.buf = append(audioEng.buf[:0], audioEng.buf[n:]...)
			audioEng.seq++
			seq := audioEng.seq
			audioEng.mu.Unlock()
			return AudioChunk{
				Data:       data,
				SampleRate: AudioSampleRate,
				Channels:   AudioChannels,
				Seq:        seq,
				Silent:     false,
				HostMuted:  muted,
				Mode:       mode,
			}, nil
		}
		if !time.Now().Before(deadline) {
			audioEng.seq++
			seq := audioEng.seq
			audioEng.mu.Unlock()
			return AudioChunk{
				SampleRate: AudioSampleRate,
				Channels:   AudioChannels,
				Seq:        seq,
				Silent:     true,
				HostMuted:  muted,
				Mode:       mode,
			}, nil
		}
		audioEng.mu.Unlock()

		rem := time.Until(deadline)
		if rem <= 0 {
			continue
		}
		t := time.NewTimer(rem)
		select {
		case <-audioEng.notifyCh:
			t.Stop()
		case <-t.C:
		}
	}
}

func stopAudioCaptureImpl() {
	audioEng.stop()
}
