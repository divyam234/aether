package main

import (
	"strings"
	"unsafe"

	"github.com/ebitengine/purego/objc"
)

var playerAV = struct {
	item, asset, group, options, count, option, selected, selectOption, language, displayName, utf8, stringFromUTF8 objc.SEL
}{
	objc.RegisterName("currentItem"), objc.RegisterName("asset"), objc.RegisterName("mediaSelectionGroupForMediaCharacteristic:"),
	objc.RegisterName("options"), objc.RegisterName("count"), objc.RegisterName("objectAtIndex:"),
	objc.RegisterName("selectedMediaOptionInMediaSelectionGroup:"), objc.RegisterName("selectMediaOption:inMediaSelectionGroup:"),
	objc.RegisterName("extendedLanguageTag"), objc.RegisterName("displayName"), objc.RegisterName("UTF8String"), objc.RegisterName("stringWithUTF8String:"),
}

func playerAVAudioGroup(handle uintptr) (item, group, options objc.ID) {
	if handle == 0 {
		return
	}
	item = objc.ID(handle).Send(playerAV.item)
	asset := item.Send(playerAV.asset)
	characteristic := objc.ID(objc.GetClass("NSString")).Send(playerAV.stringFromUTF8, "public.audible")
	group = asset.Send(playerAV.group, characteristic)
	options = group.Send(playerAV.options)
	return
}

func playerAVTrackString(str objc.ID) string {
	if str == 0 {
		return ""
	}
	ptr := objc.Send[*byte](str, playerAV.utf8)
	if ptr == nil {
		return ""
	}
	count := 0
	for *(*byte)(unsafe.Add(unsafe.Pointer(ptr), count)) != 0 {
		count++
	}
	return strings.ToValidUTF8(string(unsafe.Slice(ptr, count)), "�")
}

func playerNativeAudio(handle uintptr) ([]playerNativeTrack, int) {
	item, group, options := playerAVAudioGroup(handle)
	if options == 0 {
		return nil, -1
	}
	selected := item.Send(playerAV.selected, group)
	active := -1
	tracks := make([]playerNativeTrack, objc.Send[int](options, playerAV.count))
	for i := range tracks {
		option := options.Send(playerAV.option, i)
		tracks[i] = playerNativeTrack{i, playerAVTrackString(option.Send(playerAV.displayName)), playerAVTrackString(option.Send(playerAV.language))}
		if option == selected {
			active = i
		}
	}
	return tracks, active
}

func playerSelectNativeAudio(handle uintptr, index int) bool {
	item, group, options := playerAVAudioGroup(handle)
	if options == 0 || index < 0 || index >= objc.Send[int](options, playerAV.count) {
		return false
	}
	item.Send(playerAV.selectOption, options.Send(playerAV.option, index), group)
	return true
}
