//go:build !linux && !darwin && !windows

package main

func playerNativeAudio(uintptr) ([]playerNativeTrack, int) {
	return nil, -1
}

func playerSelectNativeAudio(uintptr, int) bool {
	return false
}
