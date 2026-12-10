// SiYuan - https://github.com/siyuan-note/siyuan
// Copyright (c) 2020-present, b3log.org
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build windows

package modsaudio

import (
	"context"
	"errors"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/go-ole/go-ole"
	"golang.org/x/sys/windows"
)

// Supported 表示本系统能否采集每个输出设备的声音（仅 Windows）。
const Supported = true

var (
	clsidMMDeviceEnumerator = ole.NewGUID("{BCDE0395-E52F-467C-8E3D-C4579291692E}")
	iidIMMDeviceEnumerator  = ole.NewGUID("{A95664D2-9614-4F35-A746-DE8DB63617E6}")
	iidIAudioClient         = ole.NewGUID("{1CB9AD4C-DBFA-4C32-B178-C2F568A703B2}")
	iidIAudioCaptureClient  = ole.NewGUID("{C8ADBD64-E71E-48A0-A4DE-185C395CD317}")
)

const (
	eRender              = 0
	deviceStateActive    = 0x1
	clsctxAll            = 0x17
	shareModeShared      = 0
	streamFlagsLoopback  = 0x00020000
	bufferFlagsSilent    = 0x2
	waveFormatIEEEFloat  = 0x3
	waveFormatExtensible = 0xFFFE
	bufferDuration       = 2000000 // 200 ms，单位 100 ns
	pollInterval         = 20 * time.Millisecond
	rescanInterval       = 3 * time.Second
)

// 各 COM 接口的虚表序号（前三个是 IUnknown 的 QueryInterface、AddRef、Release）。
const (
	vRelease            = 2
	vEnumAudioEndpoints = 3 // IMMDeviceEnumerator
	vGetDevice          = 5 // IMMDeviceEnumerator
	vCollectionGetCount = 3 // IMMDeviceCollection
	vCollectionItem     = 4 // IMMDeviceCollection
	vActivate           = 3 // IMMDevice
	vGetID              = 5 // IMMDevice
	vInitialize         = 3 // IAudioClient
	vGetMixFormat       = 8 // IAudioClient
	vStart              = 10
	vStop               = 11
	vGetService         = 14
	vGetBuffer          = 3 // IAudioCaptureClient
	vReleaseBuffer      = 4
	vGetNextPacketSize  = 5
)

// comObj 是一个 COM 接口指针（由 COM 分配，不受 Go 垃圾回收管理）。
type comObj struct{ p unsafe.Pointer }

func (o comObj) call(method int, args ...uintptr) error {
	vtbl := *(*unsafe.Pointer)(o.p)
	fn := *(*uintptr)(unsafe.Add(vtbl, uintptr(method)*unsafe.Sizeof(uintptr(0))))
	hr, _, _ := syscall.SyscallN(fn, append([]uintptr{uintptr(o.p)}, args...)...)
	if int32(hr) < 0 {
		return ole.NewError(hr)
	}
	return nil
}

func (o comObj) release() {
	if o.p != nil {
		_ = o.call(vRelease)
	}
}

func ptr[T any](v *T) uintptr { return uintptr(unsafe.Pointer(v)) }

// withCOM 在锁定的系统线程上初始化 COM（多线程套间）后运行 f。
func withCOM(f func() error) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := ole.CoInitializeEx(0, ole.COINIT_MULTITHREADED); err != nil {
		var oleErr *ole.OleError
		if !errors.As(err, &oleErr) || oleErr.Code() != 1 { // 1 = S_FALSE：本线程已初始化，仍需配对反初始化
			return err
		}
	}
	defer ole.CoUninitialize()
	return f()
}

func enumerator() (comObj, error) {
	unk, err := ole.CreateInstance(clsidMMDeviceEnumerator, iidIMMDeviceEnumerator)
	if err != nil {
		return comObj{}, err
	}
	return comObj{unsafe.Pointer(unk)}, nil
}

// renderDevices 列出当前启用的输出设备 ID。
func renderDevices() (ids []string, err error) {
	err = withCOM(func() error {
		en, err := enumerator()
		if err != nil {
			return err
		}
		defer en.release()
		var collection comObj
		if err = en.call(vEnumAudioEndpoints, eRender, deviceStateActive, ptr(&collection.p)); err != nil {
			return err
		}
		defer collection.release()
		var count uint32
		if err = collection.call(vCollectionGetCount, ptr(&count)); err != nil {
			return err
		}
		for i := uint32(0); i < count; i++ {
			var device comObj
			if collection.call(vCollectionItem, uintptr(i), ptr(&device.p)) != nil {
				continue
			}
			var id *uint16
			if device.call(vGetID, ptr(&id)) == nil && id != nil {
				ids = append(ids, windows.UTF16PtrToString(id))
				ole.CoTaskMemFree(uintptr(unsafe.Pointer(id)))
			}
			device.release()
		}
		return nil
	})
	return
}

// readFormat 读取 WAVEFORMATEX（及 WAVEFORMATEXTENSIBLE 的 SubFormat）。
func readFormat(p unsafe.Pointer) sampleFormat {
	tag := *(*uint16)(p)
	if tag == waveFormatExtensible && *(*uint16)(unsafe.Add(p, 16)) >= 22 {
		tag = uint16(*(*uint32)(unsafe.Add(p, 24))) // SubFormat GUID 的 Data1 即格式标签
	}
	return sampleFormat{
		channels:   int(*(*uint16)(unsafe.Add(p, 2))),
		rate:       *(*uint32)(unsafe.Add(p, 4)),
		blockAlign: int(*(*uint16)(unsafe.Add(p, 12))),
		bits:       int(*(*uint16)(unsafe.Add(p, 14))),
		float:      tag == waveFormatIEEEFloat,
	}
}

// captureDevice 以环回方式录制一个输出设备，直到 ctx 结束或设备失效（拔出、禁用）。
func captureDevice(ctx context.Context, id string, index uint8, out func(Chunk)) error {
	return withCOM(func() error {
		en, err := enumerator()
		if err != nil {
			return err
		}
		defer en.release()
		idPtr, err := windows.UTF16PtrFromString(id)
		if err != nil {
			return err
		}
		var device comObj
		if err = en.call(vGetDevice, ptr(idPtr), ptr(&device.p)); err != nil {
			return err
		}
		defer device.release()
		var client comObj
		if err = device.call(vActivate, ptr(iidIAudioClient), clsctxAll, 0, ptr(&client.p)); err != nil {
			return err
		}
		defer client.release()
		var mix unsafe.Pointer
		if err = client.call(vGetMixFormat, ptr(&mix)); err != nil {
			return err
		}
		format := readFormat(mix)
		err = client.call(vInitialize, shareModeShared, streamFlagsLoopback, bufferDuration, 0, uintptr(mix), 0)
		ole.CoTaskMemFree(uintptr(mix))
		if err != nil {
			return err
		}
		var capture comObj
		if err = client.call(vGetService, ptr(iidIAudioCaptureClient), ptr(&capture.p)); err != nil {
			return err
		}
		defer capture.release()
		if err = client.call(vStart); err != nil {
			return err
		}
		defer client.call(vStop)

		ticker := time.NewTicker(pollInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return nil
			case <-ticker.C:
			}
			var samples []float32
			for {
				var packet uint32
				if err = capture.call(vGetNextPacketSize, ptr(&packet)); err != nil {
					return err
				}
				if packet == 0 {
					break
				}
				var data *byte
				var frames, flags uint32
				if err = capture.call(vGetBuffer, ptr(&data), ptr(&frames), ptr(&flags), 0, 0); err != nil {
					return err
				}
				ok := true
				if flags&bufferFlagsSilent != 0 || data == nil {
					samples = append(samples, make([]float32, frames)...)
				} else {
					samples, ok = appendMono(samples, unsafe.Slice(data, int(frames)*format.blockAlign), int(frames), format)
				}
				_ = capture.call(vReleaseBuffer, uintptr(frames))
				if !ok {
					return errors.New("unsupported output device format")
				}
			}
			if len(samples) > 0 {
				out(Chunk{Device: index, Rate: format.rate, Samples: samples})
			}
		}
	})
}

// Capture 录制每个启用的输出设备，直到 ctx 结束：每 3 秒重新列出设备，新接入的设备（如会议中插上的耳机）随即开始录制。
// 无声时 Windows 不提供数据，此时不会调用 out。
func Capture(ctx context.Context, out func(Chunk)) error {
	if _, err := renderDevices(); err != nil {
		return err
	}
	var mu sync.Mutex
	running := map[string]bool{}
	indexes := map[string]uint8{}
	for {
		ids, _ := renderDevices()
		for _, id := range ids {
			mu.Lock()
			if running[id] {
				mu.Unlock()
				continue
			}
			index, known := indexes[id]
			if !known {
				index = uint8(len(indexes))
				indexes[id] = index
			}
			running[id] = true
			mu.Unlock()
			go func(id string, index uint8) {
				_ = captureDevice(ctx, id, index, out)
				mu.Lock()
				delete(running, id)
				mu.Unlock()
			}(id, index)
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(rescanInterval):
		}
	}
}
