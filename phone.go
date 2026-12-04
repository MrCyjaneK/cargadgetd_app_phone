package main

import (
	"image"
	"strings"
	"sync"
	"time"

	"github.com/mrcyjanek/cargadgetd_sdk/fynekit"
)

const (
	attnFullscreen = 0
	attnOverlay    = 1
	attnPermanent  = 2
	attnRelease    = -1
)

type Call struct {
	Path   string
	State  string
	Number string
}

type Event struct {
	Kind string // add, del, state
	Call Call
}

type Bus interface {
	Dial(number, hide string) (string, error)
	Answer(path string) error
	Hangup(path string) error
	List() ([]Call, error)
	Watch(fn func(Event)) error
}

type Phone struct {
	mu         sync.Mutex
	bus        Bus
	mic        string
	err        string
	number     string
	calls      map[string]*Call
	owned      map[string]bool
	pre        map[string]bool
	activeAt   time.Time
	shown      bool
	now        func() time.Time
	attn       func(kind int)
	audio      func(active, useCar int)
	carOK      func() int
	save       func(v string) error
	load       func() (string, bool)
	foreground bool
	kit        *fynekit.Kit
	face       *phoneFace
	cardOn     bool
	card       image.Rectangle
}

func newPhone() *Phone {
	return &Phone{
		mic:   "phone",
		calls: map[string]*Call{},
		owned: map[string]bool{},
		pre:   map[string]bool{},
		now:   time.Now,
	}
}

func (p *Phone) start() {
	if p.load != nil {
		if v, ok := p.load(); ok && (v == "phone" || v == "car") {
			p.mic = v
		}
	}
	if p.bus == nil {
		return
	}
	if list, err := p.bus.List(); err == nil {
		p.mu.Lock()
		for _, c := range list {
			cp := c
			p.calls[c.Path] = &cp
			p.pre[c.Path] = true
		}
		kind, send, active, use := p.followLocked(false)
		p.mu.Unlock()
		p.emit(kind, send, active, use)
	}
	_ = p.bus.Watch(p.onEvent)
}

func (p *Phone) onEvent(ev Event) {
	p.mu.Lock()
	switch ev.Kind {
	case "del":
		delete(p.calls, ev.Call.Path)
		delete(p.owned, ev.Call.Path)
	case "add", "state":
		cur := p.calls[ev.Call.Path]
		if cur == nil {
			cur = &Call{Path: ev.Call.Path}
			p.calls[ev.Call.Path] = cur
		}
		if ev.Call.State != "" {
			cur.State = ev.Call.State
		}
		if ev.Call.Number != "" {
			cur.Number = ev.Call.Number
		}
		if cur.State == "disconnected" {
			delete(p.calls, ev.Call.Path)
			delete(p.owned, ev.Call.Path)
		}
	}
	kind, send, active, use := p.followLocked(ev.Kind == "add" && ev.Call.State == "incoming")
	p.mu.Unlock()
	p.emit(kind, send, active, use)
}

func (p *Phone) followLocked(incoming bool) (kind int, send bool, active, use int) {
	p.noteActiveLocked()
	owned, surfaced, live := p.liveLocked()
	active, use = 0, 0
	if owned {
		active = 1
		if p.mic == "car" {
			use = 1
		}
	}
	switch {
	case incoming && surfaced:
		p.shown = true
		return attnPermanent, true, active, use
	case live && !p.foreground && !p.shown:
		p.shown = true
		return attnPermanent, true, active, use
	case !live && p.shown:
		p.shown = false
		return attnRelease, true, active, use
	default:
		return 0, false, active, use
	}
}

func (p *Phone) noteActiveLocked() {
	var active bool
	for _, c := range p.calls {
		if c.State == "active" {
			active = true
			break
		}
	}
	if active {
		if p.activeAt.IsZero() {
			p.activeAt = p.now()
		}
		return
	}
	p.activeAt = time.Time{}
}

func (p *Phone) liveLocked() (owned, incoming, live bool) {
	for path, c := range p.calls {
		switch c.State {
		case "dialing", "alerting", "active", "incoming", "waiting":
			live = true
			if p.owned[path] {
				owned = true
			}
			if c.State == "incoming" && !p.pre[path] {
				incoming = true
			}
		}
	}
	return owned, incoming, live
}

func (p *Phone) emit(kind int, send bool, active, use int) {
	if send && p.attn != nil {
		p.attn(kind)
	}
	if p.audio != nil {
		p.audio(active, use)
	}
}

func (p *Phone) pause() {
	p.mu.Lock()
	p.foreground = false
	_, _, live := p.liveLocked()
	p.mu.Unlock()
	if live && p.attn != nil {
		p.shown = true
		p.attn(attnPermanent)
	}
}

func (p *Phone) resume() {
	p.mu.Lock()
	p.foreground = true
	p.mu.Unlock()
}

func (p *Phone) stop() {}

func (p *Phone) hu(event string, pressed int) {
	if pressed == 0 {
		return
	}
	switch event {
	case "call":
		p.mu.Lock()
		_, _, live := p.liveLocked()
		fg := p.foreground
		p.shown = true
		p.mu.Unlock()
		if p.attn == nil {
			return
		}
		// A call that is already up stays a panel when the dialer is not open.
		// With no call, the key opens the keypad.
		if live && !fg {
			p.attn(attnPermanent)
			return
		}
		p.attn(attnFullscreen)
	case "endcall":
		p.hangup(false)
	}
}

func canonNumber(s string) (string, error) {
	s = strings.ReplaceAll(s, " ", "")
	if s == "" {
		return "", errString("no number")
	}
	for i, r := range s {
		if r == '+' && i == 0 {
			continue
		}
		if r < '0' || r > '9' {
			return "", errString("bad number")
		}
	}
	return s, nil
}

func (p *Phone) dial() {
	p.mu.Lock()
	raw := p.number
	p.mu.Unlock()
	num, err := canonNumber(raw)
	if err != nil {
		p.setErr(err.Error())
		return
	}
	if p.bus == nil {
		p.setErr("no modem")
		return
	}
	path, err := p.bus.Dial(num, "default")
	if err != nil {
		p.setErr(err.Error())
		return
	}
	p.mu.Lock()
	p.owned[path] = true
	p.shown = true
	if p.calls[path] == nil {
		p.calls[path] = &Call{Path: path, State: "dialing", Number: num}
	}
	p.calls[path].Number = num
	_, _, active, use := p.followLocked(false)
	p.mu.Unlock()
	if p.attn != nil {
		p.attn(attnFullscreen)
	}
	if p.audio != nil {
		p.audio(active, use)
	}
}

func (p *Phone) answer() {
	p.mu.Lock()
	path := ""
	for id, c := range p.calls {
		if c.State == "incoming" && !p.pre[id] {
			path = id
			break
		}
	}
	p.mu.Unlock()
	if path == "" || p.bus == nil {
		return
	}
	if err := p.bus.Answer(path); err != nil {
		p.setErr(err.Error())
		return
	}
	p.mu.Lock()
	p.owned[path] = true
	delete(p.pre, path)
	if c := p.calls[path]; c != nil {
		c.State = "active"
	}
	p.shown = true
	_, _, active, use := p.followLocked(false)
	p.mu.Unlock()
	if p.audio != nil {
		p.audio(active, use)
	}
}

func (p *Phone) hangup(includeIncoming bool) {
	p.mu.Lock()
	var paths []string
	for id, c := range p.calls {
		if p.owned[id] {
			paths = append(paths, id)
			continue
		}
		if includeIncoming && c.State == "incoming" && !p.pre[id] {
			paths = append(paths, id)
		}
	}
	p.mu.Unlock()
	if p.bus == nil {
		return
	}
	for _, path := range paths {
		if err := p.bus.Hangup(path); err != nil {
			p.setErr(err.Error())
			return
		}
		p.mu.Lock()
		delete(p.calls, path)
		delete(p.owned, path)
		p.mu.Unlock()
	}
	p.mu.Lock()
	kind, send, active, use := p.followLocked(false)
	p.mu.Unlock()
	p.emit(kind, send, active, use)
}

func (p *Phone) setErr(s string) {
	p.mu.Lock()
	p.err = s
	p.mu.Unlock()
}

func (p *Phone) timer() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.activeAt.IsZero() {
		return ""
	}
	d := p.now().Sub(p.activeAt)
	if d < 0 {
		d = 0
	}
	sec := int(d.Seconds())
	return sprintfTime(sec/60, sec%60)
}

func sprintfTime(min, sec int) string {
	return strings.TrimSpace(string([]byte{
		byte('0' + min/10), byte('0' + min%10), ':', byte('0' + sec/10), byte('0' + sec%10),
	}))
}
