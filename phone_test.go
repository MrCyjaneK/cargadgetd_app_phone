package main

import (
	"image"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/widget"
)

type fakeBus struct {
	calls   []Call
	dialed  []string
	answers []string
	hangs   []string
	watch   func(Event)
}

func (f *fakeBus) Dial(number, hide string) (string, error) {
	if hide != "default" {
		return "", errString("hide")
	}
	f.dialed = append(f.dialed, number)
	path := "/ril_0/voicecall01"
	f.calls = append(f.calls, Call{Path: path, State: "dialing", Number: number})
	return path, nil
}

func (f *fakeBus) Answer(path string) error {
	f.answers = append(f.answers, path)
	return nil
}

func (f *fakeBus) Hangup(path string) error {
	f.hangs = append(f.hangs, path)
	return nil
}

func (f *fakeBus) List() ([]Call, error) { return append([]Call(nil), f.calls...), nil }

func (f *fakeBus) Watch(fn func(Event)) error {
	f.watch = fn
	return nil
}

func TestDialAnswerHangupAndAttention(t *testing.T) {
	bus := &fakeBus{calls: []Call{{Path: "/ril_0/voicecall00", State: "active", Number: "+100"}}}
	p := newPhone()
	p.bus = bus
	p.now = func() time.Time { return time.Unix(100, 0) }
	var kinds []int
	var audio [][2]int
	p.attn = func(k int) { kinds = append(kinds, k) }
	p.audio = func(a, u int) { audio = append(audio, [2]int{a, u}) }
	p.carOK = func() int { return 1 }
	p.start()
	p.hu("endcall", 1)
	if len(bus.hangs) != 0 {
		t.Fatal("endcall hung up a call that was already up")
	}

	p.number = "+48 000000000"
	p.dial()
	if len(bus.dialed) != 1 || bus.dialed[0] != "+48000000000" {
		t.Fatalf("dialed %v", bus.dialed)
	}
	if kinds[len(kinds)-1] != attnFullscreen {
		t.Fatalf("dial attention %v", kinds)
	}
	if audio[len(audio)-1] != [2]int{1, 0} {
		t.Fatalf("phone mic audio %v", audio)
	}
	p.settingsSetEnum(0, "car")
	if p.mic != "car" {
		t.Fatal("car not stored")
	}
	p.onEvent(Event{Kind: "state", Call: Call{Path: "/ril_0/voicecall01", State: "alerting"}})
	if audio[len(audio)-1] != [2]int{1, 1} {
		t.Fatalf("car audio %v", audio)
	}
	p.onEvent(Event{Kind: "state", Call: Call{Path: "/ril_0/voicecall01", State: "active"}})
	if p.timer() != "00:00" {
		t.Fatalf("timer %q", p.timer())
	}
	p.now = func() time.Time { return time.Unix(125, 0) }
	if p.timer() != "00:25" {
		t.Fatalf("timer %q", p.timer())
	}
	p.pause()
	if kinds[len(kinds)-1] != attnPermanent {
		t.Fatal("pause did not ask for the overlay")
	}
	p.hu("endcall", 1)
	if len(bus.hangs) != 1 || bus.hangs[0] != "/ril_0/voicecall01" {
		t.Fatalf("hangs %v", bus.hangs)
	}
	if kinds[len(kinds)-1] == attnRelease {
		t.Fatal("released while the call that was already up is still active")
	}
	if audio[len(audio)-1] != [2]int{0, 0} {
		t.Fatalf("audio off %v", audio)
	}
	p.stop()
	if len(bus.hangs) != 1 {
		t.Fatal("stop hung up")
	}
}

func TestHandsetCallStaysOnTheOverlay(t *testing.T) {
	p := newPhone()
	p.bus = &fakeBus{}
	p.now = time.Now
	var kinds []int
	p.attn = func(k int) { kinds = append(kinds, k) }
	p.audio = func(int, int) {}
	p.start()
	p.onEvent(Event{Kind: "add", Call: Call{Path: "/ril_0/voicecall01", State: "dialing", Number: "790200200"}})
	if len(kinds) != 1 || kinds[0] != attnPermanent {
		t.Fatalf("dial from the handset %v", kinds)
	}
	p.onEvent(Event{Kind: "state", Call: Call{Path: "/ril_0/voicecall01", State: "active"}})
	if kinds[len(kinds)-1] != attnPermanent {
		t.Fatalf("active call dropped the strip %v", kinds)
	}
	if p.calls["/ril_0/voicecall01"].Number != "790200200" {
		t.Fatal("number dropped")
	}
	p.onEvent(Event{Kind: "del", Call: Call{Path: "/ril_0/voicecall01"}})
	if kinds[len(kinds)-1] != attnRelease {
		t.Fatalf("release %v", kinds)
	}
}

func TestOverlayCardSitsBottomLeft(t *testing.T) {
	r := overlayCard(800, 480)
	if r != image.Rect(0, 370, 400, 480) {
		t.Fatalf("strip %v", r)
	}
	wide := overlayCard(2000, 1400)
	if wide != image.Rect(0, 1290, 1000, 1400) {
		t.Fatalf("wide %v", wide)
	}
	p := newPhone()
	dst := image.NewRGBA(image.Rect(0, 0, 800, 480))
	p.draw(dst, attnOverlay)
	if dst.RGBAAt(0, 0).A != 0 || dst.RGBAAt(790, 470).A != 0 {
		t.Fatal("overlay covered the rest of the frame")
	}
	if dst.RGBAAt(8, 472).A == 0 {
		t.Fatal("status strip missing from the bottom left")
	}
}

func TestIncomingWhileDialerIsOpenUsesOverlay(t *testing.T) {
	bus := &fakeBus{}
	p := newPhone()
	p.bus = bus
	p.now = time.Now
	var kinds []int
	p.attn = func(k int) { kinds = append(kinds, k) }
	p.audio = func(int, int) {}
	p.start()
	p.resume()
	p.onEvent(Event{Kind: "add", Call: Call{Path: "/ril_0/voicecall02", State: "incoming", Number: "+48111111111"}})
	if len(kinds) != 1 || kinds[0] != attnPermanent {
		t.Fatalf("open dialer attention %v", kinds)
	}
	full := image.NewRGBA(image.Rect(0, 0, 800, 480))
	panel := image.NewRGBA(image.Rect(0, 0, 336, 308))
	p.draw(full, attnFullscreen)
	p.draw(panel, attnOverlay)
}

func TestIncomingAnswerAndOutsideDoesNotHangUp(t *testing.T) {
	bus := &fakeBus{}
	p := newPhone()
	p.bus = bus
	p.now = time.Now
	var kinds []int
	p.attn = func(k int) { kinds = append(kinds, k) }
	p.audio = func(int, int) {}
	p.start()
	p.hu("call", 1)
	if len(kinds) != 1 || kinds[0] != attnFullscreen {
		t.Fatalf("call key opens the dialer %v", kinds)
	}
	p.onEvent(Event{Kind: "add", Call: Call{Path: "/ril_0/voicecall02", State: "incoming", Number: "+48111111111"}})
	if kinds[len(kinds)-1] != attnPermanent {
		t.Fatalf("incoming on the home screen %v", kinds)
	}
	p.hu("call", 1)
	if kinds[len(kinds)-1] != attnPermanent {
		t.Fatal("call key during a call on the home screen")
	}
	dst := image.NewRGBA(image.Rect(0, 0, 400, 300))
	p.draw(dst, attnOverlay)
	p.touch(0, 0, 1)
	if len(bus.hangs) != 0 {
		t.Fatal("touch outside hung up")
	}
	p.answer()
	if bus.answers[0] != "/ril_0/voicecall02" || !p.owned["/ril_0/voicecall02"] {
		t.Fatal("answer")
	}
	p.hangup(true)
	if bus.hangs[0] != "/ril_0/voicecall02" {
		t.Fatalf("hang %v", bus.hangs)
	}
}

func TestKeypadTapAppendsDigit(t *testing.T) {
	p := newPhone()
	dst := image.NewRGBA(image.Rect(0, 0, 800, 480))
	p.draw(dst, attnFullscreen)
	pos, sz, ok := findButton(p.kit.Canvas().Content(), "5", fyne.NewPos(0, 0))
	if !ok || sz.Width < 40 || sz.Height < 40 {
		t.Fatalf("digit button %#v %#v", pos, sz)
	}
	x := int(pos.X + sz.Width/2)
	y := int(pos.Y + sz.Height/2)
	p.touch(x, y, 1)
	p.touch(x, y, 0)
	if p.number != "5" {
		t.Fatalf("number %q", p.number)
	}
	pos, sz, ok = findButton(p.kit.Canvas().Content(), "Del", fyne.NewPos(0, 0))
	if !ok {
		t.Fatal("no delete key")
	}
	x = int(pos.X + sz.Width/2)
	y = int(pos.Y + sz.Height/2)
	p.touch(x, y, 1)
	p.touch(x, y, 0)
	if p.number != "" {
		t.Fatalf("after delete %q", p.number)
	}
}

func findButton(o fyne.CanvasObject, text string, acc fyne.Position) (fyne.Position, fyne.Size, bool) {
	if o == nil || !o.Visible() {
		return fyne.Position{}, fyne.Size{}, false
	}
	pos := acc.Add(o.Position())
	if b, ok := o.(*widget.Button); ok && b.Text == text {
		return pos, o.Size(), true
	}
	if c, ok := o.(*fyne.Container); ok {
		for _, child := range c.Objects {
			if p, s, found := findButton(child, text, pos); found {
				return p, s, found
			}
		}
	}
	return fyne.Position{}, fyne.Size{}, false
}

func TestCarSettingRejectedWithoutAddress(t *testing.T) {
	p := newPhone()
	p.carOK = func() int { return 0 }
	if p.settingsSetEnum(0, "car") == 0 {
		t.Fatal("car accepted")
	}
	if p.settingsGetEnum(0) != "phone" {
		t.Fatal("value changed")
	}
	if p.settingsError() == "" {
		t.Fatal("no error")
	}
	p.carOK = func() int { return 1 }
	if p.settingsSetEnum(0, "car") != 0 || p.settingsGetEnum(0) != "car" {
		t.Fatal("bonded car rejected")
	}
}

func TestSignalDecode(t *testing.T) {
	ev, ok := eventFromSignal(nil)
	if ok || ev.Kind != "" {
		t.Fatal(ev)
	}
}
