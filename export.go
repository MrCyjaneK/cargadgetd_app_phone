package main

/*
#cgo CFLAGS: -I${SRCDIR}/include
#define CARGADGETD_APP_IMPLEMENT_PLAY
#include "cargadgetd/cg_app.h"
#include <stdint.h>
#include <stdlib.h>
#include <string.h>
*/
import "C"

import (
	"image"
	"unsafe"
)

var (
	gHost   *C.struct_cargadgetd_host
	app     = newPhone()
	nameC   = C.CString("Phone")
	idC     = C.CString("phone")
	retC    *C.char
	iconPtr *C.uint8_t
)

func publish(s string) *C.char {
	if retC != nil {
		C.free(unsafe.Pointer(retC))
		retC = nil
	}
	if s == "" {
		return nil
	}
	retC = C.CString(s)
	return retC
}

func hostAttention(kind int) {
	if gHost == nil {
		return
	}
	C.cargadgetd_host_attention(gHost, idC, C.int(kind))
}

func hostAudio(active, useCar int) {
	if gHost == nil {
		return
	}
	C.cargadgetd_host_call_audio(gHost, C.int(active), C.int(useCar))
}

func hostCarOK() int {
	if gHost == nil {
		return 0
	}
	return int(C.cargadgetd_host_car_audio_ok(gHost))
}

//export cargadgetd_app_phone_init
func cargadgetd_app_phone_init(host *C.struct_cargadgetd_host) {
	gHost = host
	app.attn = hostAttention
	app.audio = hostAudio
	app.carOK = hostCarOK
	app.load = loadMic
	app.save = saveMic
	if bus, err := newOfono(); err != nil {
		app.setErr(err.Error())
	} else {
		app.bus = bus
	}
	app.start()
}

//export cargadgetd_app_phone_draw
func cargadgetd_app_phone_draw(rgba *C.uint32_t, w, h, stride, context C.int) {
	if rgba == nil || w < 1 || h < 1 || stride < w*4 {
		return
	}
	pix := unsafe.Slice((*uint8)(unsafe.Pointer(rgba)), int(h)*int(stride))
	dst := &image.RGBA{Pix: pix, Stride: int(stride), Rect: image.Rect(0, 0, int(w), int(h))}
	app.draw(dst, int(context))
}

//export cargadgetd_app_phone_touch
func cargadgetd_app_phone_touch(x, y, action C.int) {
	app.touch(int(x), int(y), int(action))
}

//export cargadgetd_app_phone_pause
func cargadgetd_app_phone_pause() { app.pause() }

//export cargadgetd_app_phone_resume
func cargadgetd_app_phone_resume() { app.resume() }

//export cargadgetd_app_phone_stop
func cargadgetd_app_phone_stop() { app.stop() }

//export cargadgetd_app_phone_name
func cargadgetd_app_phone_name() *C.char { return nameC }

//export cargadgetd_app_phone_icon
func cargadgetd_app_phone_icon(w, h *C.int) *C.uint8_t {
	if iconPtr == nil {
		loadIcon()
		if len(iconPix) == 0 {
			return nil
		}
		iconPtr = (*C.uint8_t)(C.malloc(C.size_t(len(iconPix))))
		if iconPtr != nil {
			C.memcpy(unsafe.Pointer(iconPtr), unsafe.Pointer(&iconPix[0]), C.size_t(len(iconPix)))
		}
	}
	if w != nil {
		*w = C.int(iconW)
	}
	if h != nil {
		*h = C.int(iconH)
	}
	return iconPtr
}

//export cargadgetd_app_phone_huinput_call
func cargadgetd_app_phone_huinput_call(pressed C.int) { app.hu("call", int(pressed)) }

//export cargadgetd_app_phone_huinput_endcall
func cargadgetd_app_phone_huinput_endcall(pressed C.int) { app.hu("endcall", int(pressed)) }

//export cargadgetd_app_phone_settings_count
func cargadgetd_app_phone_settings_count() C.int { return C.int(app.settingsCount()) }

//export cargadgetd_app_phone_settings_label
func cargadgetd_app_phone_settings_label(i C.int) *C.char {
	return publish(app.settingsLabel(int(i)))
}

//export cargadgetd_app_phone_settings_type
func cargadgetd_app_phone_settings_type(i C.int) C.int { return C.int(app.settingsType(int(i))) }

//export cargadgetd_app_phone_settings_enum_values
func cargadgetd_app_phone_settings_enum_values(i C.int) *C.char {
	return publish(app.settingsEnums(int(i)))
}

//export cargadgetd_app_phone_settings_get_enum
func cargadgetd_app_phone_settings_get_enum(i C.int) *C.char {
	return publish(app.settingsGetEnum(int(i)))
}

//export cargadgetd_app_phone_settings_set_enum
func cargadgetd_app_phone_settings_set_enum(i C.int, v *C.char) C.int {
	return C.int(app.settingsSetEnum(int(i), C.GoString(v)))
}

//export cargadgetd_app_phone_settings_error
func cargadgetd_app_phone_settings_error() *C.char { return publish(app.settingsError()) }

//export cargadgetd_app_phone_settings_get_bool
func cargadgetd_app_phone_settings_get_bool(C.int) C.int { return 0 }

//export cargadgetd_app_phone_settings_get_int
func cargadgetd_app_phone_settings_get_int(C.int) C.int { return 0 }

//export cargadgetd_app_phone_settings_set_bool
func cargadgetd_app_phone_settings_set_bool(C.int, C.int) C.int { return 1 }

//export cargadgetd_app_phone_settings_set_int
func cargadgetd_app_phone_settings_set_int(C.int, C.int) C.int { return 1 }

func main() {}
