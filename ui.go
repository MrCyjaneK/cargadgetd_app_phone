package main

import (
	"image"
	"image/color"
	"image/draw"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	"github.com/mrcyjanek/cargadgetd_sdk/fynekit"
)

type phoneFace struct {
	shell    *fyne.Container
	number   *canvas.Text
	status   *canvas.Text
	mode     int
	incoming bool
}

func (p *Phone) draw(dst *image.RGBA, context int) {
	if dst == nil {
		return
	}
	p.ensureUI()
	if cv := p.kit.Canvas(); cv != nil {
		cv.SetPadded(context != attnOverlay)
	}
	title, sub, incoming := p.snapshot()
	p.apply(context, title, sub, incoming)
	if context != attnOverlay {
		p.cardOn = false
		p.kit.Draw(dst)
		return
	}
	b := dst.Bounds()
	for i := range dst.Pix {
		dst.Pix[i] = 0
	}
	card := overlayCard(b.Dx(), b.Dy())
	p.card = card
	p.cardOn = true
	face := image.NewRGBA(image.Rect(0, 0, card.Dx(), card.Dy()))
	p.kit.Draw(face)
	draw.Draw(dst, card.Add(b.Min), face, image.Point{}, draw.Src)
}

func overlayCard(frameW, frameH int) image.Rectangle {
	const cardH = 110
	if frameW < 1 {
		frameW = 1
	}
	if frameH < 1 {
		frameH = 1
	}
	w := frameW / 2
	if w < cardH {
		w = frameW
	}
	if w > frameW {
		w = frameW
	}
	h := cardH
	if h > frameH {
		h = frameH
	}
	return image.Rect(0, frameH-h, w, frameH)
}

func (p *Phone) touch(x, y, action int) {
	p.ensureUI()
	if p.cardOn {
		if !image.Pt(x, y).In(p.card) {
			return
		}
		p.kit.Touch(x-p.card.Min.X, y-p.card.Min.Y, action)
		return
	}
	p.kit.Touch(x, y, action)
}

func (p *Phone) statusLocked() (state, number string) {
	for path, c := range p.calls {
		if p.pre[path] && !p.owned[path] && c.State != "incoming" {
			continue
		}
		switch c.State {
		case "dialing", "alerting", "active", "incoming", "waiting":
			return c.State, c.Number
		}
	}
	return "", ""
}

func (p *Phone) incoming() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	_, inc, _ := p.liveLocked()
	return inc
}

func (p *Phone) ensureUI() {
	if p.kit == nil {
		p.kit = fynekit.New()
	}
	p.kit.Ensure(func() fyne.CanvasObject {
		fyne.CurrentApp().Settings().SetTheme(phoneTheme{})
		return p.buildFace()
	})
}

func (p *Phone) buildFace() fyne.CanvasObject {
	number := canvas.NewText("Phone", colNumber)
	number.Alignment = fyne.TextAlignCenter
	number.TextStyle = fyne.TextStyle{Bold: true}
	number.TextSize = 40
	status := canvas.NewText(" ", colStatus)
	status.Alignment = fyne.TextAlignCenter
	status.TextSize = 22
	p.face = &phoneFace{
		shell:    container.NewStack(),
		number:   number,
		status:   status,
		mode:     -2,
		incoming: false,
	}
	return p.face.shell
}

func (p *Phone) snapshot() (title, sub string, incoming bool) {
	p.mu.Lock()
	num := p.number
	state, line := p.statusLocked()
	err := p.err
	p.mu.Unlock()
	title = num
	if line != "" {
		title = line
	}
	if title == "" {
		title = "Phone"
	}
	sub = state
	if timer := p.timer(); timer != "" {
		if sub != "" {
			sub += " "
		}
		sub += timer
	}
	if err != "" {
		sub = err
	}
	if sub == "" {
		sub = " "
	}
	return title, sub, p.incoming()
}

func (p *Phone) apply(ctx int, title, sub string, incoming bool) {
	face := p.face
	if face == nil {
		return
	}
	if face.mode != ctx || face.incoming != incoming {
		p.mount(ctx, incoming)
	}
	size := float32(40)
	align := fyne.TextAlignCenter
	subSize := float32(22)
	if ctx == attnOverlay {
		size = 20
		subSize = 16
		align = fyne.TextAlignLeading
	}
	dirty := false
	if face.number.Text != title || face.number.TextSize != size || face.number.Alignment != align {
		face.number.Text = title
		face.number.TextSize = size
		face.number.Alignment = align
		face.number.Refresh()
		dirty = true
	}
	if face.status.Text != sub || face.status.TextSize != subSize || face.status.Alignment != align {
		face.status.Text = sub
		face.status.TextSize = subSize
		face.status.Alignment = align
		face.status.Refresh()
		dirty = true
	}
	if dirty {
		p.kit.MarkDirty()
	}
}

func (p *Phone) mount(ctx int, incoming bool) {
	face := p.face
	face.mode = ctx
	face.incoming = incoming
	var center fyne.CanvasObject
	var actions *fyne.Container
	if ctx == attnOverlay {
		var buttons []fyne.CanvasObject
		if incoming {
			buttons = append(buttons, p.keyButton("Answer", "answer"))
		}
		buttons = append(buttons, p.keyButton("Hang up", "hang"))
		actions = container.NewGridWithColumns(len(buttons), buttons...)
		header := container.NewVBox(face.number, face.status)
		page := container.NewPadded(container.NewBorder(nil, nil, nil, actions, header))
		face.shell.Objects = []fyne.CanvasObject{page}
		face.shell.Refresh()
		p.kit.MarkDirty()
		return
	}
	var keys []fyne.CanvasObject
	for _, spec := range keypad {
		keys = append(keys, p.keyButton(spec.label, spec.id))
	}
	center = container.NewGridWithColumns(3, keys...)
	left, leftID := "Call", "call"
	if incoming {
		left, leftID = "Answer", "answer"
	}
	actions = container.NewGridWithColumns(2,
		p.keyButton(left, leftID),
		p.keyButton("Hang up", "hang"),
	)
	header := container.NewVBox(face.number, face.status)
	page := container.NewPadded(container.NewBorder(header, actions, nil, nil, center))
	face.shell.Objects = []fyne.CanvasObject{page}
	face.shell.Refresh()
	p.kit.MarkDirty()
}

func (p *Phone) keyButton(label, id string) *widget.Button {
	b := widget.NewButton(label, func() { p.press(id) })
	switch id {
	case "call", "answer":
		b.Importance = widget.SuccessImportance
	case "hang":
		b.Importance = widget.DangerImportance
	}
	return b
}

func (p *Phone) press(id string) {
	switch id {
	case "0", "1", "2", "3", "4", "5", "6", "7", "8", "9", "+":
		p.mu.Lock()
		p.number += id
		p.err = ""
		p.mu.Unlock()
	case "del":
		p.mu.Lock()
		if p.number != "" {
			p.number = p.number[:len(p.number)-1]
		}
		p.mu.Unlock()
	case "call":
		p.dial()
	case "answer":
		p.answer()
	case "hang":
		p.hangup(true)
	}
}

type keySpec struct{ label, id string }

var keypad = []keySpec{
	{"1", "1"}, {"2", "2"}, {"3", "3"},
	{"4", "4"}, {"5", "5"}, {"6", "6"},
	{"7", "7"}, {"8", "8"}, {"9", "9"},
	{"+", "+"}, {"0", "0"}, {"Del", "del"},
}

var (
	colNumber = color.NRGBA{R: 242, G: 244, B: 248, A: 255}
	colStatus = color.NRGBA{R: 176, G: 184, B: 196, A: 255}
	colBG     = color.NRGBA{R: 18, G: 22, B: 28, A: 255}
	colKey    = color.NRGBA{R: 42, G: 51, B: 64, A: 255}
	colGo     = color.NRGBA{R: 31, G: 138, B: 76, A: 255}
	colStop   = color.NRGBA{R: 163, G: 50, B: 50, A: 255}
)

type phoneTheme struct{}

func (phoneTheme) Color(n fyne.ThemeColorName, v fyne.ThemeVariant) color.Color {
	switch n {
	case theme.ColorNameBackground:
		return colBG
	case theme.ColorNameButton:
		return colKey
	case theme.ColorNameForeground:
		return colNumber
	case theme.ColorNameSuccess:
		return colGo
	case theme.ColorNameError:
		return colStop
	case theme.ColorNamePrimary:
		return colGo
	default:
		return theme.DarkTheme().Color(n, v)
	}
}

func (phoneTheme) Font(style fyne.TextStyle) fyne.Resource {
	return theme.DarkTheme().Font(style)
}

func (phoneTheme) Icon(n fyne.ThemeIconName) fyne.Resource {
	return theme.DarkTheme().Icon(n)
}

func (phoneTheme) Size(n fyne.ThemeSizeName) float32 {
	switch n {
	case theme.SizeNameText:
		return 26
	case theme.SizeNameHeadingText:
		return 34
	case theme.SizeNameSubHeadingText:
		return 22
	case theme.SizeNameCaptionText:
		return 18
	case theme.SizeNamePadding:
		return 12
	case theme.SizeNameInnerPadding:
		return 10
	default:
		return theme.DarkTheme().Size(n)
	}
}
