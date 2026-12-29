//go:build linux && !android && (amd64 || arm64 || loong64)

package main

import (
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
)

func init() {
	playerEmbeddedText = &playerTextBackend{tracks: playerNativeText, selectTrack: playerSelectNativeText}
}

// A borrowed GStreamer playbin is the documented Linux VideoPlayer handle.
// Track selection uses its public properties; playback stays in ui/video.
type playerGValue struct {
	typ  uintptr
	data [2]uint64
}

var playerGst = struct {
	once         sync.Once
	ready        bool
	init         func(*playerGValue, uintptr) uintptr
	unset        func(*playerGValue)
	get          func(uintptr, string, *playerGValue)
	set          func(uintptr, string, *playerGValue)
	getInt       func(*playerGValue) int32
	setInt       func(*playerGValue, int32)
	getFlags     func(*playerGValue) uint32
	setFlags     func(*playerGValue, uint32)
	typeFromName func(string) uintptr
	emitTags     func(uintptr, string, int32, *uintptr)
	getTag       func(uintptr, string, **byte) int32
	unrefTag     func(uintptr)
	freeTag      func(*byte)
}{}

func playerLoadGst() bool {
	playerGst.once.Do(func() {
		gobject, err := purego.Dlopen("libgobject-2.0.so.0", purego.RTLD_LAZY|purego.RTLD_LOCAL)
		if err != nil {
			return
		}
		gst, err := purego.Dlopen("libgstreamer-1.0.so.0", purego.RTLD_LAZY|purego.RTLD_LOCAL)
		if err != nil {
			return
		}
		glib, err := purego.Dlopen("libglib-2.0.so.0", purego.RTLD_LAZY|purego.RTLD_LOCAL)
		if err != nil {
			return
		}
		purego.RegisterLibFunc(&playerGst.init, gobject, "g_value_init")
		purego.RegisterLibFunc(&playerGst.unset, gobject, "g_value_unset")
		purego.RegisterLibFunc(&playerGst.get, gobject, "g_object_get_property")
		purego.RegisterLibFunc(&playerGst.set, gobject, "g_object_set_property")
		purego.RegisterLibFunc(&playerGst.getInt, gobject, "g_value_get_int")
		purego.RegisterLibFunc(&playerGst.setInt, gobject, "g_value_set_int")
		purego.RegisterLibFunc(&playerGst.getFlags, gobject, "g_value_get_flags")
		purego.RegisterLibFunc(&playerGst.setFlags, gobject, "g_value_set_flags")
		purego.RegisterLibFunc(&playerGst.typeFromName, gobject, "g_type_from_name")
		purego.RegisterLibFunc(&playerGst.emitTags, gobject, "g_signal_emit_by_name")
		purego.RegisterLibFunc(&playerGst.getTag, gst, "gst_tag_list_get_string")
		purego.RegisterLibFunc(&playerGst.unrefTag, gst, "gst_tag_list_unref")
		purego.RegisterLibFunc(&playerGst.freeTag, glib, "g_free")
		playerGst.ready = true
	})
	return playerGst.ready
}

const playerGInt = 6 << 2

func playerGstInt(handle uintptr, property string) int {
	var value playerGValue
	playerGst.init(&value, playerGInt)
	playerGst.get(handle, property, &value)
	n := int(playerGst.getInt(&value))
	playerGst.unset(&value)
	return n
}

func playerGstSetInt(handle uintptr, property string, n int) {
	var value playerGValue
	playerGst.init(&value, playerGInt)
	playerGst.setInt(&value, int32(n))
	playerGst.set(handle, property, &value)
	playerGst.unset(&value)
}

func playerGstTracks(handle uintptr, kind string) []playerNativeTrack {
	count := playerGstInt(handle, "n-"+kind)
	tracks := make([]playerNativeTrack, max(0, count))
	getTags := "get-" + kind + "-tags"
	for i := range tracks {
		var tags uintptr
		playerGst.emitTags(handle, getTags, int32(i), &tags)
		track := playerNativeTrack{index: i}
		if tags != 0 {
			track.lang = playerGstStringTag(tags, "language-code")
			track.label = playerGstStringTag(tags, "title")
			if track.label == "" {
				track.label = track.lang
			}
			playerGst.unrefTag(tags)
		}
		tracks[i] = track
	}
	return tracks
}

func playerGstStringTag(tags uintptr, key string) string {
	var str *byte
	if playerGst.getTag(tags, key, &str) == 0 || str == nil {
		return ""
	}
	defer playerGst.freeTag(str)
	count := 0
	for *(*byte)(unsafe.Add(unsafe.Pointer(str), count)) != 0 {
		count++
	}
	return string(unsafe.Slice(str, count))
}

func playerNativeAudio(handle uintptr) ([]playerNativeTrack, int) {
	if handle == 0 || !playerLoadGst() {
		return nil, -1
	}
	return playerGstTracks(handle, "audio"), playerGstInt(handle, "current-audio")
}

func playerSelectNativeAudio(handle uintptr, index int) bool {
	if handle == 0 || !playerLoadGst() || index < 0 || index >= playerGstInt(handle, "n-audio") {
		return false
	}
	playerGstSetInt(handle, "current-audio", index)
	return true
}

func playerNativeText(handle uintptr) []playerNativeTrack {
	if handle == 0 || !playerLoadGst() {
		return nil
	}
	return playerGstTracks(handle, "text")
}

func playerSelectNativeText(handle uintptr, index int) bool {
	if handle == 0 || !playerLoadGst() {
		return false
	}
	if index >= 0 && index >= playerGstInt(handle, "n-text") {
		return false
	}
	t := playerGst.typeFromName("GstPlayFlags")
	if t == 0 {
		return false
	}
	var value playerGValue
	playerGst.init(&value, t)
	defer playerGst.unset(&value)
	playerGst.get(handle, "flags", &value)
	flags := playerGst.getFlags(&value)
	const text = 1 << 2 // GST_PLAY_FLAG_TEXT
	if index >= 0 {
		flags |= text
	} else {
		flags &^= text
	}
	playerGst.setFlags(&value, flags)
	playerGst.set(handle, "flags", &value)
	if index >= 0 {
		playerGstSetInt(handle, "current-text", index)
	}
	return true
}
