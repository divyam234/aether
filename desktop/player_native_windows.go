//go:build windows && (amd64 || arm64)

package main

import (
	"syscall"
	"unsafe"
)

// MyGo exposes IMFMediaEngine. QueryInterface for its public extended
// interface before enumerating or applying Media Foundation stream choices.
type playerMFGuid struct {
	a    uint32
	b, c uint16
	d    [8]byte
}
type playerMFVariant struct {
	kind, _a, _b, _c uint16
	value, extra     uintptr
}

var (
	playerMFEngineEx     = playerMFGuid{0x83015ead, 0xb1e6, 0x40d0, [8]byte{0xa9, 0x8a, 0x37, 0x14, 0x5f, 0xfe, 0x1a, 0xd1}}
	playerMFMajorType    = playerMFGuid{0x48eba18e, 0xf8c9, 0x4687, [8]byte{0xbf, 0x11, 0x0a, 0x74, 0xc9, 0xf9, 0x6a, 0x8f}}
	playerMFAudio        = playerMFGuid{0x73647561, 0, 0x0010, [8]byte{0x80, 0x00, 0x00, 0xaa, 0x00, 0x38, 0x9b, 0x71}}
	playerMFVariantClear = syscall.NewLazyDLL("ole32.dll").NewProc("PropVariantClear")
)

const (
	playerMFGetNumberOfStreams    = 54
	playerMFGetStreamAttribute    = 55
	playerMFGetStreamSelection    = 56
	playerMFSetStreamSelection    = 57
	playerMFApplyStreamSelections = 58
)

//go:uintptrescapes
func playerMFCall(handle uintptr, slot int, args ...uintptr) bool {
	object := *(*unsafe.Pointer)(unsafe.Pointer(&handle))
	vtable := *(**[64]uintptr)(object)
	result, _, _ := syscall.SyscallN(vtable[slot], append([]uintptr{handle}, args...)...)
	return int32(result) >= 0
}

func playerMFExtended(handle uintptr) uintptr {
	if handle == 0 {
		return 0
	}
	var ex uintptr
	if !playerMFCall(handle, 0, uintptr(unsafe.Pointer(&playerMFEngineEx)), uintptr(unsafe.Pointer(&ex))) {
		return 0
	}
	return ex
}

func playerMFTracks(ex uintptr) ([]playerNativeTrack, int) {
	var count uint32
	active := -1
	if !playerMFCall(ex, playerMFGetNumberOfStreams, uintptr(unsafe.Pointer(&count))) {
		return nil, active
	}
	var tracks []playerNativeTrack
	for i := range count {
		var value playerMFVariant
		if !playerMFCall(ex, playerMFGetStreamAttribute, uintptr(i), uintptr(unsafe.Pointer(&playerMFMajorType)), uintptr(unsafe.Pointer(&value))) {
			continue
		}
		var audio bool
		const vtCLSID = 72
		if value.kind == vtCLSID && value.value != 0 {
			audio = **(**playerMFGuid)(unsafe.Pointer(&value.value)) == playerMFAudio
		}
		playerMFVariantClear.Call(uintptr(unsafe.Pointer(&value)))
		if !audio {
			continue
		}
		tracks = append(tracks, playerNativeTrack{index: int(i)})
		var selected int32
		if playerMFCall(ex, playerMFGetStreamSelection, uintptr(i), uintptr(unsafe.Pointer(&selected))) && selected != 0 {
			active = int(i)
		}
	}
	return tracks, active
}

func playerNativeAudio(handle uintptr) ([]playerNativeTrack, int) {
	if ex := playerMFExtended(handle); ex != 0 {
		defer playerMFCall(ex, 2)
		return playerMFTracks(ex)
	}
	return nil, -1
}

func playerSelectNativeAudio(handle uintptr, index int) bool {
	ex := playerMFExtended(handle)
	if ex == 0 {
		return false
	}
	defer playerMFCall(ex, 2)
	tracks, active := playerMFTracks(ex)
	for _, track := range tracks {
		if track.index != index {
			continue
		}
		if active >= 0 && active != index && !playerMFCall(ex, playerMFSetStreamSelection, uintptr(active), 0) {
			return false
		}
		if playerMFCall(ex, playerMFSetStreamSelection, uintptr(index), 1) && playerMFCall(ex, playerMFApplyStreamSelections) {
			return true
		}
		if active >= 0 {
			playerMFCall(ex, playerMFSetStreamSelection, uintptr(active), 1)
			playerMFCall(ex, playerMFApplyStreamSelections)
		}
		return false
	}
	return false
}
